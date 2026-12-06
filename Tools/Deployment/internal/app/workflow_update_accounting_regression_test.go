package app_test

// workflow_update_accounting_regression_test.go guards what the per-agent accounting of the
// workflow-only update must not change, and holds the shared assertion of the revised
// workflow-update tests.
//
// Verified behaviours:
//   - Deploy over a workspace that already holds the agent keeps its outcome: success when the
//     agent is current, stale or locally modified (backed up and replaced), completed-with-skips
//     when a file of unknown origin is skipped. The
//     JSON document of the run carries no Reason on any action record.
//   - Deploy never records a skip reason: a skipped conflict has no Reason.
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

// assertAgentKeptNotWritten checks that the agent key is in items exactly once, as an
// unchanged (kept) item that asks for no write: no backup, no rename, no skip reason.
func assertAgentKeptNotWritten(t *testing.T, items []domain.PlanItem, key string) {
	t.Helper()
	n := 0
	for _, item := range items {
		if item.Ref.Kind != domain.ArtifactAgent || item.Ref.Key != key {
			continue
		}
		n++
		if item.Action != domain.ActionUnchanged {
			t.Errorf("executor received agent %q with action %s, want %s: an already-deployed agent is kept, never written",
				key, item.Action, domain.ActionUnchanged)
		}
		if item.BackupBeforeWrite || item.RenamedFrom != "" || item.SkipReason != "" {
			t.Errorf("kept agent %q carries write instructions: %+v", key, item)
		}
	}
	if n != 1 {
		t.Errorf("agent %q appears %d times in the executed plan, want once: every required agent is accounted for", key, n)
	}
}

// waRedeploy runs Deploy again over a workspace that already holds the agent.
func waRedeploy(t *testing.T, ws string, conflict domain.ConflictDecision) (domain.RunSummary, error) {
	t.Helper()
	models := map[string]string{}
	for _, a := range parityAgents {
		models[a.key] = parityModel
	}
	return waService(t, t.TempDir(), nil, nil).DeployNew(context.Background(), app.DeployRequest{
		HarnessID: hClaude, WorkspacePath: ws, Scope: domain.ScopeProject,
		WorkflowIDs: []string{waFlow}, AgentModels: models, AutoConfirmPlan: true,
		ConflictDefault: conflict})
}

func TestDeploy_OutcomeOverDeployedAgent_IsUnchangedAndCarriesNoReason(t *testing.T) {
	cases := []struct {
		name   string
		change func(t *testing.T, ws string)
		want   domain.Outcome
	}{
		{"current", func(t *testing.T, ws string) {}, domain.OutcomeSuccess},
		{"stale", func(t *testing.T, ws string) { waMakeStale(t, ws, hClaude) }, domain.OutcomeSuccess},
		{"locally-modified", func(t *testing.T, ws string) { waMakeModified(t, ws, hClaude) }, domain.OutcomeSuccess},
		{"foreign-skipped", func(t *testing.T, ws string) { waMakeForeign(t, ws, hClaude) }, domain.OutcomeCompletedWithGaps},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			ws := waWorkspace(t, hClaude)
			c.change(t, ws)

			sum, err := waRedeploy(t, ws, domain.DecisionSkip)

			if err != nil {
				t.Fatalf("DeployNew: %v", err)
			}
			if sum.Outcome != c.want {
				t.Errorf("deploy outcome = %q, want %q (unchanged by workflow-update accounting)", sum.Outcome, c.want)
			}
			doc, merr := json.Marshal(sum)
			if merr != nil {
				t.Fatalf("marshal summary: %v", merr)
			}
			if strings.Contains(string(doc), `"Reason"`) {
				t.Errorf("deploy JSON document carries a Reason field: %s", doc)
			}
			for _, ar := range sum.Actions {
				if ar.Reason != "" {
					t.Errorf("deploy action %s has Reason %q, want none", ar.Ref, ar.Reason)
				}
			}
		})
	}
}
