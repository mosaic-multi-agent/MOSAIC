package app_test

// skip_reason_cause_flows_test.go specifies, through the deploy, deploy agents, update and
// workflow update flows, that the reason of a skipped conflict file names who or what decided
// the skip. Each flow runs over a deployed workspace whose subagent file was replaced by a file
// of unknown origin, so the subagent's file is a conflict.
//
// Verified behaviours (the skipped record's Reason, the single "Skipped files" TODO entry and
// the latest.log skipped line all carry the cause):
//   - Answered "Skip": the reason says the user chose Skip.
//   - --conflict skip: the conflict prompt is not raised; the reason names the option, in real
//     runs and dry runs, and claims no user choice.
//   - Unanswered in a real run (SkippedOne or SkippedAll): the reason says the run could not
//     ask and points to --conflict; it claims no user choice.
//   - Unanswered in a dry run: the reason names the dry run, not a run that could not ask.
//   - Prompt closed without an answer (Cancelled): the reason says so and never claims an
//     explicit Skip choice.
//   - No reason carries the old fixed "the user chose to skip it" text.
//   - A dry run's plan item carries its skip reason among its reasons (dry-run report, review).

import (
	"strings"
	"testing"

	"mosaic-deploy/internal/domain"
)

func TestSkipReason_AnsweredSkip_NamesTheUsersChoice(t *testing.T) {
	forEachSkipReasonFlow(t, srFlows(), []bool{false}, func(t *testing.T, f srFlow, dry bool) {
		ws := srForeignWorkspace(t)
		stub := srAnswer(t, string(domain.DecisionSkip))

		r := srRun(t, f, ws, stub, srOpts{dry: dry})

		if !srPrompted(t, stub) {
			t.Fatalf("the conflict prompt for %s was not raised", waAgent)
		}
		srAssertReason(t, r, []string{srCauseSkip}, []string{srCauseSkipAll, srOldText})
	})
}

func TestSkipReason_ConflictOptionSkip_NamesTheOptionAndClaimsNoChoice(t *testing.T) {
	forEachSkipReasonFlow(t, srFlows(), []bool{false, true}, func(t *testing.T, f srFlow, dry bool) {
		ws := srForeignWorkspace(t)
		stub := srUnanswered()

		r := srRun(t, f, ws, stub, srOpts{dry: dry, conflict: domain.DecisionSkip})

		if srPrompted(t, stub) {
			t.Errorf("the conflict prompt for %s was raised although --conflict skip was given", waAgent)
		}
		srAssertReason(t, r, []string{srCauseOption}, []string{srChoiceClaim, srCauseCouldNotAsk, srOldText})
	})
}

func TestSkipReason_UnansweredRealRun_SaysTheRunCouldNotAskAndPointsToConflict(t *testing.T) {
	forEachSkipReasonFlow(t, srFlows(), []bool{false}, func(t *testing.T, f srFlow, dry bool) {
		ws := srForeignWorkspace(t)
		stub := srUnanswered()

		r := srRun(t, f, ws, stub, srOpts{dry: dry})

		if !srPrompted(t, stub) {
			t.Fatalf("the conflict prompt for %s was not raised", waAgent)
		}
		srAssertReason(t, r, []string{srCauseCouldNotAsk, srCausePointer},
			[]string{srChoiceClaim, srCauseDryRun, srOldText})
	})
}

func TestSkipReason_SkippedAllRealRun_SaysTheRunCouldNotAsk(t *testing.T) {
	forEachSkipReasonFlow(t, srFlows(), []bool{false}, func(t *testing.T, f srFlow, dry bool) {
		ws := srForeignWorkspace(t)

		r := srRun(t, f, ws, srSkippedAll(t), srOpts{dry: dry})

		srAssertReason(t, r, []string{srCauseCouldNotAsk, srCausePointer}, []string{srChoiceClaim, srOldText})
	})
}

func TestSkipReason_UnansweredDryRun_NamesTheDryRunNotARunThatCouldNotAsk(t *testing.T) {
	forEachSkipReasonFlow(t, srFlows(), []bool{true}, func(t *testing.T, f srFlow, dry bool) {
		ws := srForeignWorkspace(t)

		r := srRun(t, f, ws, srUnanswered(), srOpts{dry: dry})

		srAssertReason(t, r, []string{srCauseDryRun, srCauseUndecided},
			[]string{srChoiceClaim, srCauseCouldNotAsk, srOldText})
	})
}

func TestSkipReason_PromptClosedWithoutAnswer_NeverClaimsAnExplicitSkip(t *testing.T) {
	forEachSkipReasonFlow(t, srFlows(), []bool{false}, func(t *testing.T, f srFlow, dry bool) {
		ws := srForeignWorkspace(t)
		stub := srCancelled(t)

		r := srRun(t, f, ws, stub, srOpts{dry: dry})

		if !srPrompted(t, stub) {
			t.Fatalf("the conflict prompt for %s was not raised", waAgent)
		}
		srAssertReason(t, r, []string{srCauseClosed}, []string{srChoiceClaim, srCauseCouldNotAsk, srOldText})
	})
}

func TestSkipReason_DryRunPlanItem_CarriesTheSkipReasonAmongItsReasons(t *testing.T) {
	forEachSkipReasonFlow(t, srFlows(), []bool{true}, func(t *testing.T, f srFlow, dry bool) {
		ws := srForeignWorkspace(t)

		r := srRun(t, f, ws, srUnanswered(), srOpts{dry: dry, conflict: domain.DecisionSkip})

		ar := srSkippedRecord(t, r)
		if r.sum.DryRunPlan == nil {
			t.Fatal("dry run returned no plan")
		}
		item, ok := findPlanItem(r.sum.DryRunPlan.Items, waAgent)
		if !ok {
			t.Fatalf("dry-run plan has no item for %s", waAgent)
		}
		if ar.Reason == "" || !srContainsLine(item.Reasons, ar.Reason) {
			t.Errorf("dry-run plan reasons of %s = %q, want them to include the skip reason %q", waAgent, item.Reasons, ar.Reason)
		}
	})
}

// srContainsLine reports whether lines holds want exactly once or more.
func srContainsLine(lines []string, want string) bool {
	for _, l := range lines {
		if strings.TrimSpace(l) == strings.TrimSpace(want) {
			return true
		}
	}
	return false
}
