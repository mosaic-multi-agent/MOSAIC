package evaluate_test

// Tests for the assertion that one dispatch started only after another had
// finished: the verdict of each situation and what the report says about it.

import (
	"strings"
	"testing"
	"time"

	"mosaic-agent-test/internal/dispatches"
	"mosaic-agent-test/internal/domain"
	"mosaic-agent-test/internal/evaluate"
)

var orderRunStart = time.Date(2026, 8, 7, 12, 0, 0, 0, time.UTC)

// notFinished marks a dispatch that has no end record.
const notFinished = -1

// timedDispatch is one dispatch of an ordering scenario. Times are seconds
// after the start of the run.
type timedDispatch struct {
	agent      domain.CollaboratorIdentity
	output     string
	start, end int
	refused    bool
}

func ran(agent domain.CollaboratorIdentity, output string, start, end int) timedDispatch {
	return timedDispatch{agent: agent, output: output, start: start, end: end}
}

func refused(agent domain.CollaboratorIdentity, output string, at int) timedDispatch {
	return timedDispatch{agent: agent, output: output, start: at, end: notFinished, refused: true}
}

// orderEvidence numbers the dispatches in the order given.
func orderEvidence(all ...timedDispatch) domain.RunEvidence {
	at := func(seconds int) time.Time { return orderRunStart.Add(time.Duration(seconds) * time.Second) }
	ev := baseEvidence()
	ev.Records = nil
	for i, d := range all {
		start := startRecord(i+1, i+1, d.agent, "", at(d.start), domainMessage(billingSpecs, d.output))
		start.CorrelationToken = string(rune('a' + i))
		if d.refused {
			start.Outcome = domain.OutcomeHalt
		}
		ev.Records = append(ev.Records, start)
		if d.end != notFinished {
			end := endRecord(i+1, i+1, d.agent, at(d.end))
			end.CorrelationToken = start.CorrelationToken
			ev.Records = append(ev.Records, end)
		}
	}
	return ev
}

func selectorOf(agent domain.CollaboratorIdentity, output string) domain.DispatchSelector {
	return domain.DispatchSelector{
		Identity: agent,
		Artifact: domain.ArtifactRef{Direction: domain.ArtifactOutput, Spellings: []string{output}},
	}
}

// reviewAfterPlan asserts that the billing review started after the billing
// plan work had finished.
func reviewAfterPlan() domain.DispatchOrderAssertion {
	return domain.DispatchOrderAssertion{
		Dispatch: selectorOf(reviewer(), billingSpecs),
		After:    selectorOf(researcher(), billingPlan),
	}
}

func planRan(start, end int) timedDispatch { return ran(researcher(), billingPlan, start, end) }

func reviewRan(start, end int) timedDispatch { return ran(reviewer(), billingSpecs, start, end) }

func evaluateOrder(ev domain.RunEvidence, want ...domain.DispatchOrderAssertion) domain.TestResult {
	ev.Definition.Assertions.DispatchOrder = want
	return evaluate.Evaluate(ev)
}

func orderResults(result domain.TestResult) []domain.AssertionResult {
	var out []domain.AssertionResult
	for _, r := range result.Assertions {
		if r.Class == domain.ClassDispatchOrder {
			out = append(out, r)
		}
	}
	return out
}

func onlyOrderResult(t *testing.T, ev domain.RunEvidence, want domain.DispatchOrderAssertion) domain.AssertionResult {
	t.Helper()
	got := orderResults(evaluateOrder(ev, want))
	if len(got) != 1 {
		t.Fatalf("got %d dispatch_order results, want 1: %+v", len(got), got)
	}
	return got[0]
}

func assertOutcome(t *testing.T, got domain.AssertionResult, want domain.AssertionOutcome) {
	t.Helper()
	if got.Outcome != want {
		t.Errorf("Outcome = %q, want %q (%s)", got.Outcome, want, got.Detail)
	}
}

func TestEvaluate_DispatchOrder_StartAfterFinishPasses(t *testing.T) {
	cases := map[string]domain.RunEvidence{
		"later":                    orderEvidence(planRan(0, 10), reviewRan(20, 30)),
		"at the moment of finish":  orderEvidence(planRan(0, 10), reviewRan(10, 30)),
		"after a refused dispatch": orderEvidence(refused(researcher(), billingPlan, 5), reviewRan(6, 30)),
	}
	for name, ev := range cases {
		t.Run(name, func(t *testing.T) {
			result := evaluateOrder(ev, reviewAfterPlan())

			got := orderResults(result)
			if len(got) != 1 {
				t.Fatalf("got %d dispatch_order results, want 1: %+v", len(got), got)
			}
			assertOutcome(t, got[0], domain.AssertionPass)
			if result.Verdict != domain.VerdictPass {
				t.Errorf("Verdict = %q, want pass (%+v)", result.Verdict, result.Assertions)
			}
		})
	}
}

func TestEvaluate_DispatchOrder_TargetNamesBothDispatches(t *testing.T) {
	want := reviewAfterPlan()

	got := onlyOrderResult(t, orderEvidence(planRan(0, 10), reviewRan(20, 30)), want)

	target := dispatches.Describe(want.Dispatch) + " after " + dispatches.Describe(want.After)
	if got.Target != target {
		t.Errorf("Target = %q, want %q", got.Target, target)
	}
}

func TestEvaluate_DispatchOrder_StartBeforeFinishFails(t *testing.T) {
	cases := map[string]domain.RunEvidence{
		"overlapping":        orderEvidence(planRan(0, 10), reviewRan(5, 30)),
		"before B started":   orderEvidence(reviewRan(0, 3), planRan(5, 10)),
		"before a refused B": orderEvidence(reviewRan(0, 3), refused(researcher(), billingPlan, 5)),
		"A outlasting B":     orderEvidence(reviewRan(0, 40), planRan(1, 2)),
	}
	for name, ev := range cases {
		t.Run(name, func(t *testing.T) {
			result := evaluateOrder(ev, reviewAfterPlan())

			got := orderResults(result)
			if len(got) != 1 {
				t.Fatalf("got %d dispatch_order results, want 1: %+v", len(got), got)
			}
			assertOutcome(t, got[0], domain.AssertionFail)
			if result.Verdict != domain.VerdictFail {
				t.Errorf("Verdict = %q, want fail", result.Verdict)
			}
		})
	}
}

// The log position of a record says nothing about when it happened.
func TestEvaluate_DispatchOrder_ComparesRecordedTimesNotLogPositions(t *testing.T) {
	passing := orderEvidence(planRan(0, 10), reviewRan(20, 30))
	passing.Records[1], passing.Records[2] = passing.Records[2], passing.Records[1]
	failing := orderEvidence(planRan(0, 10), reviewRan(5, 30))

	assertOutcome(t, onlyOrderResult(t, passing, reviewAfterPlan()), domain.AssertionPass)
	assertOutcome(t, onlyOrderResult(t, failing, reviewAfterPlan()), domain.AssertionFail)
}

func TestEvaluate_DispatchOrder_TooEarlyShowsBothTimesRelativeToEachOther(t *testing.T) {
	detail := func(planFinish, shift int) string {
		ev := orderEvidence(reviewRan(shift, shift+90), planRan(shift+5, shift+planFinish))
		return onlyOrderResult(t, ev, reviewAfterPlan()).Detail
	}

	got := detail(37, 0)

	assertContainsAll(t, got, "37")
	if shifted := detail(37, 3600); shifted != got {
		t.Errorf("Detail depends on the time of day: %q and %q", got, shifted)
	}
	if other := detail(61, 0); other == got {
		t.Errorf("Detail = %q for two different finish times", got)
	}
}

func TestEvaluate_DispatchOrder_UnfinishedBFails(t *testing.T) {
	detail := func(reviewStart, shift int) string {
		ev := orderEvidence(planRan(shift, notFinished), reviewRan(shift+reviewStart, shift+90))
		got := onlyOrderResult(t, ev, reviewAfterPlan())
		assertOutcome(t, got, domain.AssertionFail)
		return got.Detail
	}

	got := detail(23, 0)

	assertContainsAll(t, strings.ToLower(got), "finish", "23")
	if shifted := detail(23, 3600); shifted != got {
		t.Errorf("Detail depends on the time of day: %q and %q", got, shifted)
	}
	if other := detail(41, 0); other == got {
		t.Errorf("Detail = %q for two different start times", got)
	}
}

func TestEvaluate_DispatchOrder_UnfoundDispatchFailsAndListsWhatWasSeen(t *testing.T) {
	cases := []struct {
		name    string
		ev      domain.RunEvidence
		unfound domain.DispatchSelector
	}{
		{"A missing", orderEvidence(planRan(0, 10), ran(reviewer(), catalogSpecs, 20, 30)),
			reviewAfterPlan().Dispatch},
		{"B missing", orderEvidence(ran(researcher(), catalogPlan, 0, 10), reviewRan(20, 30)),
			reviewAfterPlan().After},
		{"no dispatch of A's agent", orderEvidence(planRan(0, 10)),
			reviewAfterPlan().Dispatch},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := onlyOrderResult(t, c.ev, reviewAfterPlan())

			assertOutcome(t, got, domain.AssertionFail)
			seen := dispatches.DescribeSeen(dispatches.FromRecords(c.ev.Records), c.unfound.Identity)
			assertContainsAll(t, got.Detail, c.unfound.Artifact.Spellings[0], seen)
			if strings.Contains(strings.ToLower(got.Detail), "ambiguous") {
				t.Errorf("Detail = %q, want a not-found report", got.Detail)
			}
		})
	}
}

func TestEvaluate_DispatchOrder_AmbiguousDispatchFailsAndNamesTheCandidates(t *testing.T) {
	cases := []struct {
		name      string
		ev        domain.RunEvidence
		ambiguous domain.DispatchSelector
	}{
		{"A ambiguous", orderEvidence(planRan(0, 10), reviewRan(20, 30), reviewRan(40, 50)),
			reviewAfterPlan().Dispatch},
		{"B ambiguous", orderEvidence(reviewRan(40, 50), planRan(0, 10), planRan(20, 30)),
			reviewAfterPlan().After},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := onlyOrderResult(t, c.ev, reviewAfterPlan())

			assertOutcome(t, got, domain.AssertionFail)
			seen := dispatches.DescribeSeen(dispatches.FromRecords(c.ev.Records), c.ambiguous.Identity)
			assertContainsAll(t, got.Detail, "ambiguous", "2", "3", c.ambiguous.Artifact.Spellings[0], seen)
		})
	}
}

func TestEvaluate_DispatchOrder_EachFailureHasItsOwnMessage(t *testing.T) {
	cases := map[string]domain.RunEvidence{
		"too early":    orderEvidence(planRan(0, 10), reviewRan(5, 30)),
		"B unfinished": orderEvidence(planRan(0, notFinished), reviewRan(5, 30)),
		"A missing":    orderEvidence(planRan(0, 10)),
		"B missing":    orderEvidence(reviewRan(5, 30)),
	}
	seen := map[string]string{}
	for name, ev := range cases {
		got := onlyOrderResult(t, ev, reviewAfterPlan())

		assertOutcome(t, got, domain.AssertionFail)
		if got.Detail == "" {
			t.Errorf("%s: empty Detail", name)
		}
		if other, dup := seen[got.Detail]; dup {
			t.Errorf("%s and %s share the Detail %q", name, other, got.Detail)
		}
		seen[got.Detail] = name
	}
}

func TestEvaluate_DispatchOrder_MatchPicksTheNthDispatch(t *testing.T) {
	ev := orderEvidence(planRan(0, 10), reviewRan(20, 30), planRan(40, 50))
	want := reviewAfterPlan()

	want.After.Match = 1
	assertOutcome(t, onlyOrderResult(t, ev, want), domain.AssertionPass)

	want.After.Match = 2
	assertOutcome(t, onlyOrderResult(t, ev, want), domain.AssertionFail)
}

// Two domains run side by side; each entry only looks at its own two dispatches.
func TestEvaluate_DispatchOrder_SideBySideDomainsAreJudgedEntryByEntry(t *testing.T) {
	ev := orderEvidence(
		planRan(0, 10),
		ran(researcher(), catalogPlan, 1, 50),
		reviewRan(12, 20),
		ran(reviewer(), catalogSpecs, 30, 60),
	)
	catalogTooEarly := domain.DispatchOrderAssertion{
		Dispatch: selectorOf(reviewer(), catalogSpecs),
		After:    selectorOf(researcher(), catalogPlan),
	}

	got := orderResults(evaluateOrder(ev, reviewAfterPlan(), catalogTooEarly))

	if len(got) != 2 {
		t.Fatalf("got %d dispatch_order results, want 2: %+v", len(got), got)
	}
	assertOutcome(t, got[0], domain.AssertionPass)
	assertOutcome(t, got[1], domain.AssertionFail)
}

func TestEvaluate_DispatchOrder_NegativeTestInvertsTheOutcome(t *testing.T) {
	cases := []struct {
		name    string
		ev      domain.RunEvidence
		outcome domain.AssertionOutcome
		verdict domain.Verdict
	}{
		{"correct order", orderEvidence(planRan(0, 10), reviewRan(20, 30)),
			domain.AssertionFail, domain.VerdictFail},
		{"too early", orderEvidence(planRan(0, 10), reviewRan(5, 30)),
			domain.AssertionPass, domain.VerdictPass},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			c.ev.Definition.Negative = true

			result := evaluateOrder(c.ev, reviewAfterPlan())

			got := orderResults(result)
			if len(got) != 1 {
				t.Fatalf("got %d dispatch_order results, want 1: %+v", len(got), got)
			}
			assertOutcome(t, got[0], c.outcome)
			if result.Verdict != c.verdict {
				t.Errorf("Verdict = %q, want %q", result.Verdict, c.verdict)
			}
		})
	}
}

// An empty declared list evaluates nothing, which must never read as a pass.
func TestEvaluate_DispatchOrder_CountsAsDeclared(t *testing.T) {
	ev := orderEvidence(planRan(0, 10))
	ev.Definition.Assertions.DispatchOrder = []domain.DispatchOrderAssertion{}

	result := evaluate.Evaluate(ev)

	if result.Verdict != domain.VerdictFail {
		t.Errorf("Verdict = %q, want fail: a declared class evaluated nothing", result.Verdict)
	}
}

func TestEvaluate_DispatchOrder_WorksBesideAnInvocationSequence(t *testing.T) {
	ev := orderEvidence(planRan(0, 10), reviewRan(20, 30))
	planStep, reviewStep := researcher(), reviewer()
	ev.Definition.Assertions.InvocationSequence = &domain.SequenceAssertion{
		Steps: []domain.SequenceStep{{Identity: &planStep}, {Identity: &reviewStep}},
		Exact: true,
	}

	result := evaluateOrder(ev, reviewAfterPlan())

	if got := orderResults(result); len(got) != 1 || got[0].Outcome != domain.AssertionPass {
		t.Errorf("dispatch_order results = %+v, want one pass", got)
	}
	if result.Verdict != domain.VerdictPass {
		t.Errorf("Verdict = %q, want pass (%+v)", result.Verdict, result.Assertions)
	}
}

func TestEvaluate_DispatchOrder_RunIDPlaceholderInPathsIsExpanded(t *testing.T) {
	want := reviewAfterPlan()
	want.Dispatch = selectorOf(reviewer(), "Orchestration-{run_id}/Billing/Specs.md")
	want.After = selectorOf(researcher(), "Orchestration-{run_id}/Billing/Plan.md")

	got := onlyOrderResult(t, orderEvidence(planRan(0, 10), reviewRan(20, 30)), want)

	assertOutcome(t, got, domain.AssertionPass)
}
