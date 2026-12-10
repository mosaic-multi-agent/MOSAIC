package app_test

// skip_reason_codex_test.go specifies, through the deploy, deploy agents and update flows on
// Codex, the neutral file problem of a skipped conflict file: a hand-made file at the agent's
// file name in a non-Markdown format (cleanly decodable, without the agent's id, without any
// MOSAIC version stamp, without a manifest record) is described with the "Deploy has no record
// of writing" phrase, never as locally modified, as not written by MOSAIC or as unreadable.
//
// Codex is used because its agent format keeps the provenance stamps outside the TOML data, so
// such a file is neither unreadable nor foreign; on a Markdown harness the same file is
// unreadable (see TestSkipReason_HandMadeFileWithoutId_IsDescribedAsUnreadable).

import (
	"context"
	"path/filepath"
	"testing"

	"mosaic-deploy/internal/app"
	"mosaic-deploy/internal/domain"
)

// srCodexHandMadeBody is a cleanly decodable Codex agent written by hand: no id key and no
// MOSAIC version comments.
const srCodexHandMadeBody = "name = \"my-own-runner\"\n" +
	"description = \"Written by hand.\"\n" +
	"developer_instructions = \"\"\"\nHand-made instructions.\n\"\"\"\n"

// srCodexModels selects the Codex test model for every sample agent.
func srCodexModels() map[string]string {
	models := map[string]string{}
	for _, a := range parityAgents {
		models[a.key] = codexAppModel.ModelID
	}
	return models
}

// srCodexService is waService on a registry that also holds the real Codex module.
func srCodexService(t *testing.T, logDir string, in domain.Interaction) app.Service {
	t.Helper()
	return parityServiceWith(t, withCodexTarget(t), waDeps(t, logDir, in, nil))
}

// srCodexFlows are the deploy, deploy agents and update flows on Codex.
func srCodexFlows() []srFlow {
	return []srFlow{
		{name: "deploy", run: func(svc app.Service, ws string, o srOpts) (domain.RunSummary, error) {
			return svc.DeployNew(context.Background(), app.DeployRequest{
				HarnessID: hCodex, WorkspacePath: ws, Scope: domain.ScopeProject,
				WorkflowIDs: []string{waFlow}, AgentModels: srCodexModels(),
				AutoConfirmPlan: true, DryRun: o.dry, ConflictDefault: o.conflict})
		}},
		{name: "deploy-agents", run: func(svc app.Service, ws string, o srOpts) (domain.RunSummary, error) {
			return svc.DeployAgents(context.Background(), app.DeployAgentsRequest{
				HarnessID: hCodex, WorkspacePath: ws, Scope: domain.ScopeProject,
				SubagentIDs: []string{waAgent}, UtilityAgentIDs: []string{},
				InfrastructureAgentIDs: []string{}, StandaloneAgentIDs: []string{},
				AgentModels: srCodexModels(), AutoConfirmPlan: true, DryRun: o.dry, ConflictDefault: o.conflict})
		}},
		{name: "update", run: func(svc app.Service, ws string, o srOpts) (domain.RunSummary, error) {
			return svc.Update(context.Background(), app.UpdateRequest{
				HarnessID: hCodex, WorkspacePath: ws, AgentModels: srCodexModels(),
				AutoConfirmPlan: true, DryRun: o.dry, ConflictDefault: o.conflict})
		}},
	}
}

// srCodexHandMadeWorkspace deploys the account catalog to Codex, then replaces the subagent's
// file with the hand-made Codex file and drops its manifest record.
func srCodexHandMadeWorkspace(t *testing.T) string {
	t.Helper()
	ws := t.TempDir()
	_, err := srCodexService(t, t.TempDir(), nil).DeployNew(context.Background(), app.DeployRequest{
		HarnessID: hCodex, WorkspacePath: ws, Scope: domain.ScopeProject,
		WorkflowIDs: []string{waFlow}, AgentModels: srCodexModels(), AutoConfirmPlan: true})
	if err != nil {
		t.Fatalf("deploy to %s: %v", hCodex, err)
	}
	entries := waAgentEntries(t, ws)
	if len(entries) != 1 {
		t.Fatalf("manifest records of %s after the Codex deploy = %+v, want one", waAgent, entries)
	}
	rel := entries[0].TargetPath
	gamWrite(t, ws, rel, srCodexHandMadeBody)
	gamDropEntry(t, ws, waAgent, rel)
	return ws
}

// srCodexRun runs f over ws on Codex with the interaction in, the real executor, logger and
// TODO collector.
func srCodexRun(t *testing.T, f srFlow, ws string, in domain.Interaction, o srOpts) srResult {
	t.Helper()
	logDir := t.TempDir()
	sum, err := f.run(srCodexService(t, logDir, in), ws, o)
	return srResult{sum: sum, err: err, latest: waReadLog(t, filepath.Join(logDir, "latest.log"))}
}

func TestSkipReason_HandMadeCodexFileWithoutRecord_UsesTheNeutralProblem(t *testing.T) {
	forEachSkipReasonFlow(t, srCodexFlows(), []bool{false, true}, func(t *testing.T, f srFlow, dry bool) {
		ws := srCodexHandMadeWorkspace(t)

		r := srCodexRun(t, f, ws, srUnanswered(), srOpts{dry: dry, conflict: domain.DecisionSkip})

		srAssertReason(t, r, []string{srProblemNoRecord, srCauseOption},
			[]string{srProblemModified, srProblemForeign, srProblemUnreadable, srOldText})
	})
}
