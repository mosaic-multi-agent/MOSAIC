package app_test

// workflow_update_accounting_other_flows_test.go guards that the agents, hooks and update flows
// keep their outcome over a workspace that already holds a deployed agent, and that none of them
// records a skip reason (the reason is a workflow-update-only field).
//
// Verified behaviours:
//   - Agents flow: success over a current or stale agent, completed-with-skips when the file of
//     the agent is of unknown origin and the conflict is skipped.
//   - Hooks flow: success over a workspace with a deployed agent.
//   - Update flow: success over a current or stale agent, completed-with-skips when the file of
//     the agent is of unknown origin and the conflict is skipped.
//
// These are regression tests: they pass before the accounting exists and must keep passing.

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"mosaic-deploy/internal/app"
	"mosaic-deploy/internal/domain"
)

// waAssertNoReason checks that the summary carries no skip reason anywhere.
func waAssertNoReason(t *testing.T, sum domain.RunSummary) {
	t.Helper()
	doc, err := json.Marshal(sum)
	if err != nil {
		t.Fatalf("marshal summary: %v", err)
	}
	if strings.Contains(string(doc), `"Reason"`) {
		t.Errorf("JSON document carries a Reason field: %s", doc)
	}
	for _, ar := range sum.Actions {
		if ar.Reason != "" {
			t.Errorf("action %s has Reason %q, want none", ar.Ref, ar.Reason)
		}
	}
}

// waAgentModels answers the model question of every agent of the account catalog.
func waAgentModels() map[string]string {
	models := map[string]string{}
	for _, a := range parityAgents {
		models[a.key] = parityModel
	}
	return models
}

func TestDeployAgents_OutcomeOverDeployedAgent_IsUnchangedAndCarriesNoReason(t *testing.T) {
	cases := []struct {
		name   string
		change func(t *testing.T, ws string)
		want   domain.Outcome
	}{
		{"current", func(t *testing.T, ws string) {}, domain.OutcomeSuccess},
		{"stale", func(t *testing.T, ws string) { waMakeStale(t, ws, hClaude) }, domain.OutcomeSuccess},
		{"foreign-skipped", func(t *testing.T, ws string) { waMakeForeign(t, ws, hClaude) }, domain.OutcomeCompletedWithGaps},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			ws := waWorkspace(t, hClaude)
			c.change(t, ws)

			sum, err := waService(t, t.TempDir(), nil, nil).DeployAgents(context.Background(), app.DeployAgentsRequest{
				HarnessID: hClaude, WorkspacePath: ws, Scope: domain.ScopeProject,
				SubagentIDs: []string{waAgent}, UtilityAgentIDs: []string{},
				InfrastructureAgentIDs: []string{}, StandaloneAgentIDs: []string{},
				AgentModels: waAgentModels(), AutoConfirmPlan: true, ConflictDefault: domain.DecisionSkip})

			if err != nil {
				t.Fatalf("DeployAgents: %v", err)
			}
			if sum.Outcome != c.want {
				t.Errorf("agents outcome = %q, want %q (unchanged by workflow-update accounting)", sum.Outcome, c.want)
			}
			waAssertNoReason(t, sum)
		})
	}
}

func TestDeployHooks_OutcomeOverDeployedAgent_IsSuccessAndCarriesNoReason(t *testing.T) {
	ws := waWorkspace(t, hClaude)

	sum, err := waService(t, t.TempDir(), nil, nil).DeployHooks(context.Background(), app.DeployHooksRequest{
		HarnessID: hClaude, WorkspacePath: ws, Scope: domain.ScopeProject,
		HookIDs: []string{}, AutoConfirmPlan: true, ConflictDefault: domain.DecisionSkip})

	if err != nil {
		t.Fatalf("DeployHooks: %v", err)
	}
	if sum.Outcome != domain.OutcomeSuccess {
		t.Errorf("hooks outcome = %q, want %q (unchanged by workflow-update accounting)", sum.Outcome, domain.OutcomeSuccess)
	}
	waAssertNoReason(t, sum)
}

func TestUpdate_OutcomeOverDeployedAgent_IsUnchangedAndCarriesNoReason(t *testing.T) {
	cases := []struct {
		name   string
		change func(t *testing.T, ws string)
		want   domain.Outcome
	}{
		{"current", func(t *testing.T, ws string) {}, domain.OutcomeSuccess},
		{"stale", func(t *testing.T, ws string) { waMakeStale(t, ws, hClaude) }, domain.OutcomeSuccess},
		{"foreign-skipped", func(t *testing.T, ws string) { waMakeForeign(t, ws, hClaude) }, domain.OutcomeCompletedWithGaps},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			ws := waWorkspace(t, hClaude)
			c.change(t, ws)

			sum, err := waService(t, t.TempDir(), nil, nil).Update(context.Background(), app.UpdateRequest{
				HarnessID: hClaude, WorkspacePath: ws, AgentModels: waAgentModels(),
				AutoConfirmPlan: true, ConflictDefault: domain.DecisionSkip})

			if err != nil {
				t.Fatalf("Update: %v", err)
			}
			if sum.Outcome != c.want {
				t.Errorf("update outcome = %q, want %q (unchanged by workflow-update accounting)", sum.Outcome, c.want)
			}
			waAssertNoReason(t, sum)
		})
	}
}
