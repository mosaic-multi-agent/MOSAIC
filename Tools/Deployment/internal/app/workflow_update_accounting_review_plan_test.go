package app_test

// workflow_update_accounting_review_plan_test.go feeds the plan that the workflow update really
// sends to the review into the TUI review screen, so the screen is checked against the actual
// per-agent plan content and not a hand-built one.
//
// Verified behaviours:
//   - The review screen shows the not-deployed agent of the real plan as a conflict and carries
//     the skip reason of that plan, which says the file was not written by MOSAIC.
//   - The review screen shows the kept agent of the real plan as unchanged.

import (
	"strings"
	"testing"

	"mosaic-deploy/internal/domain"
	"mosaic-deploy/internal/tui/screens"
)

// waReviewView renders the first reviewed plan of the run through the TUI review screen.
func waReviewView(t *testing.T, r waResult) (string, domain.Plan) {
	t.Helper()
	if len(r.plans) == 0 {
		t.Fatalf("the run sent no plan to the review")
	}
	p := r.plans[0]
	return screens.NewReviewScreen(p, 240, 80, screens.Styles{}).View(), p
}

func TestReviewScreen_RealWorkflowUpdatePlan_ShowsNotDeployedAgentAsConflictWithReason(t *testing.T) {
	ws := waWorkspace(t, hClaude)
	waMakeForeign(t, ws, hClaude)

	r := waRun(t, ws, hClaude, waOpts{dry: true, conflict: domain.DecisionSkip})

	view, p := waReviewView(t, r)
	var reasons []string
	for _, item := range p.Items {
		if item.Ref.Key == waAgent {
			if item.Action != domain.ActionConflict {
				t.Fatalf("plan action of %s = %s, want %s", waAgent, item.Action, domain.ActionConflict)
			}
			reasons = item.Reasons
		}
	}
	if len(reasons) == 0 {
		t.Fatalf("the real plan carries no reasons for %s", waAgent)
	}
	if !strings.Contains(view, "[CONFLICT]") {
		t.Errorf("review lacks a [CONFLICT] badge:\n%s", view)
	}
	for _, reason := range reasons {
		if !strings.Contains(view, reason) {
			t.Errorf("review lacks the plan reason %q:\n%s", reason, view)
		}
	}
	if !strings.Contains(strings.Join(reasons, " "), "not written by MOSAIC") {
		t.Errorf("plan reasons %q do not say the file was not written by MOSAIC", reasons)
	}
}

func TestReviewScreen_RealWorkflowUpdatePlan_ShowsKeptAgentAsUnchanged(t *testing.T) {
	ws := waWorkspace(t, hClaude)

	r := waRun(t, ws, hClaude, waOpts{dry: true})

	view, p := waReviewView(t, r)
	found := false
	for _, item := range p.Items {
		if item.Ref.Key == waAgent {
			found = true
			if item.Action != domain.ActionUnchanged {
				t.Errorf("plan action of %s = %s, want %s", waAgent, item.Action, domain.ActionUnchanged)
			}
		}
	}
	if !found {
		t.Fatalf("the real plan lacks the kept agent %s", waAgent)
	}
	if !strings.Contains(view, "[UNCHANGED]") {
		t.Errorf("review lacks an [UNCHANGED] badge:\n%s", view)
	}
}
