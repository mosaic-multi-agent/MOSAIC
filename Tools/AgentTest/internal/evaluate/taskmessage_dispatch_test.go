package evaluate_test

// Tests for task-message assertions that find their dispatch by agent and
// artifact instead of by position: which dispatch is found, and what is
// reported when none or several are.

import (
	"strings"
	"testing"
	"time"

	"mosaic-agent-test/internal/dispatches"
	"mosaic-agent-test/internal/domain"
	"mosaic-agent-test/internal/evaluate"
)

const (
	billingPlan  = "Orchestration-run-1/Billing/Plan.md"
	catalogPlan  = "Orchestration-run-1/Catalog/Plan.md"
	billingSpecs = "Orchestration-run-1/Billing/Specs.md"
	catalogSpecs = "Orchestration-run-1/Catalog/Specs.md"
)

func domainMessage(input, output string) domain.TaskMessage {
	msg := plainMessage("researcher#1")
	msg.InputArtifacts = []string{input}
	msg.OutputArtifacts = []string{output}
	return msg
}

func billingMessage() domain.TaskMessage { return domainMessage(billingSpecs, billingPlan) }
func catalogMessage() domain.TaskMessage { return domainMessage(catalogSpecs, catalogPlan) }

// evidenceWithDispatches is a run in which every message was one dispatch of
// the researcher, all started before any of them finished.
func evidenceWithDispatches(msgs ...domain.TaskMessage) domain.RunEvidence {
	start := time.Date(2026, 8, 7, 12, 0, 0, 0, time.UTC)
	ev := baseEvidence()
	ev.Records = nil
	for i, msg := range msgs {
		rec := startRecord(i+1, i+1, researcher(), "", start.Add(time.Duration(i)*time.Second), msg)
		rec.CorrelationToken = string(rune('a' + i))
		ev.Records = append(ev.Records, rec)
	}
	for i := range msgs {
		rec := endRecord(i+1, i+1, researcher(), start.Add(time.Duration(10+i)*time.Second))
		rec.CorrelationToken = string(rune('a' + i))
		ev.Records = append(ev.Records, rec)
	}
	return ev
}

func byOutput(spellings ...string) *domain.DispatchSelector {
	return &domain.DispatchSelector{
		Identity: researcher(),
		Artifact: domain.ArtifactRef{Direction: domain.ArtifactOutput, Spellings: spellings},
	}
}

func nthByOutput(match int, spelling string) *domain.DispatchSelector {
	sel := byOutput(spelling)
	sel.Match = match
	return sel
}

// expectsInput finds the dispatch by its output and requires its input.
func expectsInput(sel *domain.DispatchSelector, input string) domain.TaskMessageAssertion {
	return domain.TaskMessageAssertion{Dispatch: sel, RequiredInputArtifacts: []string{input}}
}

func taskMessageResults(t *testing.T, ev domain.RunEvidence, want ...domain.TaskMessageAssertion) []domain.AssertionResult {
	t.Helper()
	ev.Definition.Assertions.TaskMessages = want
	var out []domain.AssertionResult
	for _, r := range evaluate.Evaluate(ev).Assertions {
		if r.Class == domain.ClassTaskMessage {
			out = append(out, r)
		}
	}
	return out
}

// onlyResult returns the single result of a one-entry assertion.
func onlyResult(t *testing.T, ev domain.RunEvidence, want domain.TaskMessageAssertion) domain.AssertionResult {
	t.Helper()
	got := taskMessageResults(t, ev, want)
	if len(got) != 1 {
		t.Fatalf("got %d task_message results, want 1: %+v", len(got), got)
	}
	return got[0]
}

func assertContainsAll(t *testing.T, text string, parts ...string) {
	t.Helper()
	for _, part := range parts {
		if !strings.Contains(text, part) {
			t.Errorf("text %q does not contain %q", text, part)
		}
	}
}

func TestEvaluate_FoundDispatch_CorrectBurstPassesInBothStartOrders(t *testing.T) {
	orders := map[string][]domain.TaskMessage{
		"billing first": {billingMessage(), catalogMessage()},
		"catalog first": {catalogMessage(), billingMessage()},
	}
	for name, msgs := range orders {
		got := taskMessageResults(t, evidenceWithDispatches(msgs...),
			expectsInput(byOutput(billingPlan), billingSpecs),
			expectsInput(byOutput(catalogPlan), catalogSpecs),
		)

		if len(got) != 2 {
			t.Fatalf("%s: got %d results, want 2: %+v", name, len(got), got)
		}
		for _, r := range got {
			if r.Outcome != domain.AssertionPass {
				t.Errorf("%s: %q = %q, want pass (%s)", name, r.Target, r.Outcome, r.Detail)
			}
			if !strings.HasSuffix(r.Target, ".input_artifacts") {
				t.Errorf("%s: Target = %q, want a field result of the found dispatch", name, r.Target)
			}
		}
		if got[0].Target == got[1].Target {
			t.Errorf("%s: both results share the target %q", name, got[0].Target)
		}
	}
}

func TestEvaluate_FoundDispatch_DuplicatedDomainIsAmbiguous(t *testing.T) {
	ev := evidenceWithDispatches(billingMessage(), billingMessage())
	// Numbers that occur nowhere else in the report, so that finding them
	// shows the fitting dispatches were named.
	for i, seq := range []int{41, 57, 41, 57} {
		ev.Records[i].Seq = seq
	}

	got := onlyResult(t, ev, expectsInput(byOutput(billingPlan), billingSpecs))

	if got.Outcome != domain.AssertionFail {
		t.Errorf("Outcome = %q, want fail: two dispatches carry the artifact", got.Outcome)
	}
	assertContainsAll(t, strings.ToLower(got.Detail), "ambiguous", "41", "57", strings.ToLower(billingPlan))
}

func TestEvaluate_FoundDispatch_MissingDomainListsTheDispatchesSeen(t *testing.T) {
	ev := evidenceWithDispatches(billingMessage())

	got := onlyResult(t, ev, expectsInput(byOutput(catalogPlan), catalogSpecs))

	if got.Outcome != domain.AssertionFail {
		t.Errorf("Outcome = %q, want fail", got.Outcome)
	}
	assertContainsAll(t, got.Detail, billingSpecs, billingPlan)
	if strings.Contains(strings.ToLower(got.Detail), "ambiguous") {
		t.Errorf("Detail = %q, want a not-found report, not an ambiguous one", got.Detail)
	}
}

func TestEvaluate_FoundDispatch_SwappedDomainsFailTheMessageCheck(t *testing.T) {
	ev := evidenceWithDispatches(
		domainMessage(catalogSpecs, billingPlan),
		domainMessage(billingSpecs, catalogPlan),
	)

	got := taskMessageResults(t, ev,
		expectsInput(byOutput(billingPlan), billingSpecs),
		expectsInput(byOutput(catalogPlan), catalogSpecs),
	)

	if len(got) != 2 {
		t.Fatalf("got %d results, want 2: %+v", len(got), got)
	}
	for _, r := range got {
		if r.Outcome != domain.AssertionFail || !strings.HasSuffix(r.Target, ".input_artifacts") {
			t.Errorf("%q = %q, want the input artifact check of the found dispatch to fail", r.Target, r.Outcome)
		}
	}
}

func TestEvaluate_FoundDispatch_FirstAndSecondMatchOfRepeatedWork(t *testing.T) {
	first := billingMessage()
	first.HumanInTheLoop = true
	ev := evidenceWithDispatches(first, billingMessage())
	yes, no := true, false

	got := taskMessageResults(t, ev,
		domain.TaskMessageAssertion{Dispatch: nthByOutput(1, billingPlan), HumanInTheLoop: &yes},
		domain.TaskMessageAssertion{Dispatch: nthByOutput(2, billingPlan), HumanInTheLoop: &no},
	)

	if len(got) != 2 {
		t.Fatalf("got %d results, want 2: %+v", len(got), got)
	}
	for _, r := range got {
		if r.Outcome != domain.AssertionPass {
			t.Errorf("%q = %q, want pass (%s)", r.Target, r.Outcome, r.Detail)
		}
	}
}

func TestEvaluate_FoundDispatch_MatchBeyondTheLastFails(t *testing.T) {
	ev := evidenceWithDispatches(billingMessage(), billingMessage())

	got := onlyResult(t, ev, expectsInput(nthByOutput(3, billingPlan), billingSpecs))

	if got.Outcome != domain.AssertionFail {
		t.Errorf("Outcome = %q, want fail", got.Outcome)
	}
	assertContainsAll(t, got.Detail, billingPlan)
	if strings.Contains(strings.ToLower(got.Detail), "ambiguous") {
		t.Errorf("Detail = %q, want a not-found report, not an ambiguous one", got.Detail)
	}
}

func TestEvaluate_FoundDispatch_UnreadableDispatchIsListedAndNotMatched(t *testing.T) {
	ev := evidenceWithDispatches(billingMessage())
	ev.Records[0].Message.Extraction = domain.ExtractionDegraded

	got := onlyResult(t, ev, expectsInput(byOutput(billingPlan), billingSpecs))

	if got.Outcome != domain.AssertionFail {
		t.Errorf("Outcome = %q, want fail", got.Outcome)
	}
	assertContainsAll(t, got.Detail, "message could not be read")
}

func TestEvaluate_FoundDispatch_NoDispatchOfThatAgentFails(t *testing.T) {
	sel := byOutput(billingPlan)
	sel.Identity = reviewer()

	got := onlyResult(t, evidenceWithDispatches(billingMessage()), expectsInput(sel, billingSpecs))

	if got.Outcome != domain.AssertionFail {
		t.Errorf("Outcome = %q, want fail", got.Outcome)
	}
	assertContainsAll(t, got.Target, "reviewer", billingPlan)
	if want := dispatches.Describe(*sel); got.Target != want {
		t.Errorf("Target = %q, want the description of what was looked for %q", got.Target, want)
	}
}
