package evaluate_test

// Tests that every existing message check works on a dispatch found by agent
// and artifact, that paths are compared exactly once it is found, and how
// such results are labelled.

import (
	"testing"

	"mosaic-agent-test/internal/dispatches"
	"mosaic-agent-test/internal/domain"
)

func TestEvaluate_FoundDispatch_EachMessageCheckPassesAndFails(t *testing.T) {
	yes, no := true, false
	sel := byOutput(billingPlan)
	cases := []struct {
		name, field string
		want        domain.TaskMessageAssertion
		outcome     domain.AssertionOutcome
	}{
		{"input present", "input_artifacts",
			domain.TaskMessageAssertion{RequiredInputArtifacts: []string{billingSpecs}}, domain.AssertionPass},
		{"input missing", "input_artifacts",
			domain.TaskMessageAssertion{RequiredInputArtifacts: []string{catalogSpecs}}, domain.AssertionFail},
		{"output present", "output_artifacts",
			domain.TaskMessageAssertion{RequiredOutputArtifacts: []string{billingPlan}}, domain.AssertionPass},
		{"output unexpected", "output_artifacts",
			domain.TaskMessageAssertion{OptionalOutputArtifacts: []string{catalogPlan}}, domain.AssertionFail},
		{"flag equal", "human_in_the_loop",
			domain.TaskMessageAssertion{HumanInTheLoop: &no}, domain.AssertionPass},
		{"flag differs", "human_in_the_loop",
			domain.TaskMessageAssertion{HumanInTheLoop: &yes}, domain.AssertionFail},
		{"description contains", "task_description",
			domain.TaskMessageAssertion{TaskDescriptionContains: []string{"Research the topic"}}, domain.AssertionPass},
		{"description lacks", "task_description",
			domain.TaskMessageAssertion{TaskDescriptionContains: []string{"never said"}}, domain.AssertionFail},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			want := c.want
			want.Dispatch = sel
			ev := evidenceWithDispatches(catalogMessage(), billingMessage())

			got := onlyResult(t, ev, want)

			if got.Outcome != c.outcome {
				t.Fatalf("Outcome = %q, want %q (%s %s)", got.Outcome, c.outcome, got.Target, got.Detail)
			}
			if wantTarget := dispatches.Describe(*sel) + "." + c.field; got.Target != wantTarget {
				t.Errorf("Target = %q, want %q", got.Target, wantTarget)
			}
		})
	}
}

// A dispatch that leaves out the run prefix is found, but its message checks
// still compare paths exactly.
func TestEvaluate_FoundDispatch_ChecksComparePathsExactly(t *testing.T) {
	ev := evidenceWithDispatches(domainMessage("Billing/Specs.md", "Billing/Plan.md"))
	sel := byOutput("Orchestration-{run_id}/Billing/Plan.md")

	got := taskMessageResults(t, ev,
		domain.TaskMessageAssertion{Dispatch: sel, RequiredOutputArtifacts: []string{"Billing/Plan.md"}},
		domain.TaskMessageAssertion{Dispatch: sel, RequiredOutputArtifacts: []string{billingPlan}},
	)

	if len(got) != 2 {
		t.Fatalf("got %d results, want 2: %+v", len(got), got)
	}
	if got[0].Outcome != domain.AssertionPass {
		t.Errorf("exact path: Outcome = %q, want pass (%s)", got[0].Outcome, got[0].Detail)
	}
	if got[1].Outcome != domain.AssertionFail {
		t.Errorf("prefixed path: Outcome = %q, want fail: the dispatch left the prefix out", got[1].Outcome)
	}
}

func TestEvaluate_FoundDispatch_MixedWithPositionAssertions(t *testing.T) {
	ev := evidenceWithDispatches(catalogMessage(), billingMessage())
	id := researcher()

	got := taskMessageResults(t, ev,
		domain.TaskMessageAssertion{At: 1, Identity: &id, RequiredInputArtifacts: []string{catalogSpecs}},
		expectsInput(byOutput(billingPlan), billingSpecs),
	)

	if len(got) != 3 {
		t.Fatalf("got %d results, want 2 for the position entry and 1 for the found one: %+v", len(got), got)
	}
	for _, r := range got {
		if r.Outcome != domain.AssertionPass {
			t.Errorf("%q = %q, want pass (%s)", r.Target, r.Outcome, r.Detail)
		}
	}
	if got[0].Target != "1.identity" || got[1].Target != "1.input_artifacts" {
		t.Errorf("position targets = %q, %q, want them unchanged", got[0].Target, got[1].Target)
	}
}
