package app_test

// skip_reason_decision_edges_test.go specifies skip reasons at the edges of the conflict
// decision in the deploy, deploy agents, update and workflow update flows.
//
// Verified behaviours:
//   - The conflict question fails with an interaction error: the file is skipped, not the run
//     failed; in a real run the reason says the run could not ask and points to --conflict, in a
//     dry run it names the dry run. It never claims a user choice.
//   - A conflict decided overwrite or backup by --conflict adds no skip reason: the record has no
//     Reason, there is no "Skipped files" entry, and a dry run's plan item carries no skip reason
//     among its reasons (deploy, deploy agents, update).

import (
	"context"
	"errors"
	"strings"
	"testing"

	"mosaic-deploy/internal/app/interactiontest"
	"mosaic-deploy/internal/domain"
)

// mockConflictErrorInteraction answers every question like its Stub, except the conflict
// question, which fails with an interaction error.
type mockConflictErrorInteraction struct {
	*interactiontest.Stub
}

func (m mockConflictErrorInteraction) SelectOne(ctx context.Context, q domain.ChoiceQuestion) (domain.ChoiceAnswer, error) {
	if q.ID == domain.QLocalModification {
		return domain.ChoiceAnswer{}, errors.New("interaction failed")
	}
	return m.Stub.SelectOne(ctx, q)
}

func TestSkipReason_ConflictQuestionError_RealRunSaysTheRunCouldNotAsk(t *testing.T) {
	forEachSkipReasonFlow(t, srFlows(), []bool{false}, func(t *testing.T, f srFlow, dry bool) {
		ws := srForeignWorkspace(t)
		in := mockConflictErrorInteraction{Stub: srUnanswered()}

		r := srRun(t, f, ws, in, srOpts{dry: dry})

		srAssertReason(t, r, []string{srCauseCouldNotAsk, srCausePointer},
			[]string{srChoiceClaim, srCauseDryRun, srOldText})
	})
}

func TestSkipReason_ConflictQuestionError_DryRunNamesTheDryRun(t *testing.T) {
	forEachSkipReasonFlow(t, srFlows(), []bool{true}, func(t *testing.T, f srFlow, dry bool) {
		ws := srForeignWorkspace(t)
		in := mockConflictErrorInteraction{Stub: srUnanswered()}

		r := srRun(t, f, ws, in, srOpts{dry: dry})

		srAssertReason(t, r, []string{srCauseDryRun, srCauseUndecided},
			[]string{srChoiceClaim, srCauseCouldNotAsk, srOldText})
	})
}

// srSkipCausePhrases are the cause phrases only a skip reason carries.
var srSkipCausePhrases = []string{srChoiceClaim, srCauseOption, srCauseClosed, srCauseCouldNotAsk, srCauseUndecided, srCauseDeploy, srOldText}

// srAssertNotSkipped checks that the subagent was not skipped and that the run carries no skip
// reason for it: no record Reason, no "Skipped files" entry, no skip cause among the dry-run
// plan item's reasons.
func srAssertNotSkipped(t *testing.T, r srResult) {
	t.Helper()
	if r.err != nil {
		t.Fatalf("flow failed: %v", r.err)
	}
	ar, ok := waAction(r.sum)
	if !ok {
		t.Fatalf("no action record for %s", waAgent)
	}
	if ar.Taken == domain.TakenSkipped || ar.Reason != "" {
		t.Errorf("record of %s = taken %q, Reason %q; want a replaced file without a skip reason", waAgent, ar.Taken, ar.Reason)
	}
	if todos := waSkippedTodos(r.sum); len(todos) != 0 {
		t.Errorf("Skipped files entries for %s = %+v, want none", waAgent, todos)
	}
	if r.sum.DryRunPlan == nil {
		return
	}
	item, ok := findPlanItem(r.sum.DryRunPlan.Items, waAgent)
	if !ok {
		t.Fatalf("dry-run plan has no item for %s", waAgent)
	}
	for _, reason := range item.Reasons {
		for _, p := range srSkipCausePhrases {
			if strings.Contains(reason, p) {
				t.Errorf("dry-run plan reason %q of %s carries the skip phrase %q", reason, waAgent, p)
			}
		}
	}
}

func TestSkipReason_ConflictDecidedOverwriteOrBackup_AddsNoSkipReason(t *testing.T) {
	flows := srFlowsNamed("deploy", "deploy-agents", "update")
	for _, decision := range []domain.ConflictDecision{domain.DecisionOverwrite, domain.DecisionBackupThenOverwrite} {
		t.Run(string(decision), func(t *testing.T) {
			forEachSkipReasonFlow(t, flows, []bool{false, true}, func(t *testing.T, f srFlow, dry bool) {
				ws := srForeignWorkspace(t)

				r := srRun(t, f, ws, srUnanswered(), srOpts{dry: dry, conflict: decision})

				srAssertNotSkipped(t, r)
			})
		})
	}
}
