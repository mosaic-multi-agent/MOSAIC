package screens_test

// review_workflow_accounting_test.go verifies that the plan review of a workflow update shows
// every required agent with its per-agent result: created, kept (unchanged with its reason) and
// not deployed (conflict whose last reason says so).
//
// This is regression coverage of the review's generic rendering of actions and reasons; the
// content of the plan itself is specified by the workflow-update service tests.

import (
	"strings"
	"testing"

	"mosaic-deploy/internal/domain"
	"mosaic-deploy/internal/tui/screens"
)

func TestReviewScreen_WorkflowUpdateAccounting_ShowsCreatedKeptAndNotDeployedAgents(t *testing.T) {
	const keptReason = "already deployed; workflow update leaves it as it is"
	const notDeployedReason = "not deployed: the file at the target path carries this agent's id but was not written by MOSAIC, and the user chose to skip it"
	p := planWithItems(domain.ModeUpdateWorkflows, []domain.PlanItem{
		{Ref: agentRef("fresh"), TargetPath: "Agents/fresh.md", Action: domain.ActionCreate},
		{Ref: agentRef("kept"), TargetPath: "Agents/kept.md", Action: domain.ActionUnchanged, Reasons: []string{keptReason}},
		{Ref: agentRef("foreign"), TargetPath: "Agents/foreign.md", Action: domain.ActionConflict,
			Reasons: []string{"no manifest record", notDeployedReason}},
	})

	view := screens.NewReviewScreen(p, 200, 80, plainStyles()).View()

	for key, badge := range map[string]string{"fresh": "[CREATE]", "kept": "[UNCHANGED]", "foreign": "[CONFLICT]"} {
		line := itemLine(view, key)
		if line == "" || !strings.Contains(line, badge) {
			t.Errorf("review line of %s = %q, want one with %s", key, line, badge)
		}
	}
	for _, reason := range []string{keptReason, notDeployedReason} {
		if !strings.Contains(view, reason) {
			t.Errorf("review lacks the reason %q:\n%s", reason, view)
		}
	}
}
