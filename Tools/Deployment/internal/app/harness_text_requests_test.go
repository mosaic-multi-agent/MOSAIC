package app_test

// harness_text_requests_test.go specifies that a run on an external harness asks its module for
// the harness text exactly once, before planning, and uses that one answer for region text,
// region tags and manifest versions; and that the next run of the session asks again.

import (
	"context"
	"testing"

	"mosaic-common/docformat"
	"mosaic-deploy/internal/app"
	"mosaic-deploy/internal/domain"
	"mosaic-deploy/internal/manifest"
)

// textFlow is one run on the external harness over an already deployed workspace.
type textFlow struct {
	name  string
	plans bool // the flow uses the planner
	// workspace creates the workspace the flow runs on; nil means a deployment to the external harness.
	workspace func(t *testing.T, e *textEnv) string
	run       func(ctx context.Context, e *textEnv, ws string, dryRun, confirmed bool) error
}

func textDeployFlow() textFlow {
	return textFlow{name: "deploy", plans: true, run: func(ctx context.Context, e *textEnv, ws string, dryRun, confirmed bool) error {
		req := textDeployRequest(ws, textHarnessID)
		req.DryRun, req.AutoConfirmPlan = dryRun, confirmed
		req.ConflictDefault = domain.DecisionSkip
		_, err := e.svc.DeployNew(ctx, req)
		return err
	}}
}

func textDeployAgentsFlow() textFlow {
	return textFlow{name: "deploy agents", plans: true, run: func(ctx context.Context, e *textEnv, ws string, dryRun, confirmed bool) error {
		_, err := e.svc.DeployAgents(ctx, app.DeployAgentsRequest{
			HarnessID: textHarnessID, WorkspacePath: ws, Scope: domain.ScopeProject,
			SubagentIDs: []string{"parity-runner"}, UtilityAgentIDs: []string{},
			InfrastructureAgentIDs: []string{}, StandaloneAgentIDs: []string{},
			AgentModels: textModels(), DryRun: dryRun, AutoConfirmPlan: confirmed,
			ConflictDefault: domain.DecisionSkip,
		})
		return err
	}}
}

func textUpdateFlow() textFlow {
	return textFlow{name: "update", plans: true, run: func(ctx context.Context, e *textEnv, ws string, dryRun, confirmed bool) error {
		req := textUpdateRequest(ws)
		req.DryRun, req.AutoConfirmPlan = dryRun, confirmed
		_, err := e.svc.Update(ctx, req)
		return err
	}}
}

func textWorkflowUpdateFlow() textFlow {
	return textFlow{name: "workflow update", plans: true, run: func(ctx context.Context, e *textEnv, ws string, dryRun, confirmed bool) error {
		_, err := e.svc.UpdateWorkflows(ctx, app.WorkflowUpdateRequest{
			HarnessID: textHarnessID, WorkspacePath: ws, WorkflowIDs: []string{},
			ConflictDefault: domain.DecisionSkip, DryRun: dryRun, AutoConfirmPlan: confirmed,
		})
		return err
	}}
}

// textRenderRequest renders a subagent into a folder of ws that does not exist yet.
func textRenderRequest(ws string) app.RenderAgentRequest {
	return app.RenderAgentRequest{
		SourceAgentKey: "parity-runner", TargetHarnessID: textHarnessID,
		WorkspaceRoot: ws + "/rendered", TargetModel: parityModel,
	}
}

func textRenderFlow() textFlow {
	return textFlow{name: "render", workspace: emptyTextWorkspace, run: func(ctx context.Context, e *textEnv, ws string, _, _ bool) error {
		_, err := e.svc.RenderAgent(ctx, textRenderRequest(ws))
		return err
	}}
}

func emptyTextWorkspace(t *testing.T, _ *textEnv) string { return t.TempDir() }

// claudeTextWorkspace is a Claude Code deployment to transform from.
func claudeTextWorkspace(t *testing.T, e *textEnv) string {
	t.Helper()
	ws := t.TempDir()
	if _, err := e.svc.DeployNew(context.Background(), textDeployRequest(ws, hClaude)); err != nil {
		t.Fatalf("deploy the transform source: %v", err)
	}
	return ws
}

// textTransformTargetFlow transforms a Claude Code deployment made by the test into the external harness.
func textTransformTargetFlow() textFlow {
	return textFlow{name: "transform to the external harness", workspace: claudeTextWorkspace, run: func(ctx context.Context, e *textEnv, ws string, dryRun, confirmed bool) error {
		_, err := e.svc.TransformHarness(ctx, app.TransformHarnessRequest{
			SourceHarnessID: hClaude, TargetHarnessID: textHarnessID, Workspace: ws,
			TargetModel: parityModel, DryRun: dryRun, AutoConfirmPlan: confirmed, Overwrite: true,
		})
		return err
	}}
}

func allTextFlows() []textFlow {
	return []textFlow{textDeployFlow(), textDeployAgentsFlow(), textUpdateFlow(), textWorkflowUpdateFlow(), textRenderFlow(), textTransformTargetFlow()}
}

// prepare returns the workspace the flow runs on.
func (f textFlow) prepare(t *testing.T, e *textEnv) string {
	t.Helper()
	if f.workspace == nil {
		return e.deploy(t)
	}
	return f.workspace(t, e)
}

func TestHarnessText_EveryFlowAsksExactlyOncePerRun(t *testing.T) {
	for _, flow := range allTextFlows() {
		t.Run(flow.name, func(t *testing.T) {
			env := newTestTextEnv(t, bothRegions("1.0.0", "2.0.0"))
			ws := flow.prepare(t, env)
			before := env.module.injectionRequests(t)
			env.planner.atPlanner = nil

			err := flow.run(context.Background(), env, ws, false, true)

			if err != nil {
				t.Fatalf("run: %v", err)
			}
			if got := env.module.injectionRequests(t) - before; got != 1 {
				t.Errorf("%d injections requests in the run, want exactly 1 (%v)", got, env.module.methods(t))
			}
			for _, atPlanner := range env.planner.atPlanner {
				if atPlanner != before+1 {
					t.Errorf("planning began after %d injections requests of this run, want 1", atPlanner-before)
				}
			}
			if flow.plans && len(env.planner.atPlanner) == 0 {
				t.Error("the planner was not reached; the ordering was not checked")
			}
		})
	}
}

func TestHarnessText_RenderAsksBeforeBuildingContent(t *testing.T) {
	env := newTestTextEnv(t, bothRegions("1.0.0", "2.0.0"))

	err := textRenderFlow().run(context.Background(), env, t.TempDir(), false, true)

	if err != nil {
		t.Fatalf("RenderAgent: %v", err)
	}
	for _, method := range env.module.methods(t) {
		if method == "injections" {
			return
		}
		if method == "frontmatter" || method == "tools" {
			t.Fatalf("content was requested before the harness text: %v", env.module.methods(t))
		}
	}
	t.Fatalf("no injections request: %v", env.module.methods(t))
}

func TestHarnessText_RenderWritesTheTextAndVersionOfThisRun(t *testing.T) {
	reply := bothRegions("1.0.0", "2.0.0")
	env := newTestTextEnv(t, reply)

	result, err := env.svc.RenderAgent(context.Background(), textRenderRequest(t.TempDir()))

	if err != nil {
		t.Fatalf("RenderAgent: %v", err)
	}
	assertTextRegion(t, result.DestinationPath, docformat.HarnessRegionName,
		reply.Regions[docformat.HarnessRegionName])
}

func TestHarnessText_TransformWritesTheTextAndVersionsOfThisRun(t *testing.T) {
	reply := bothRegions("1.0.0", "2.0.0")
	env := newTestTextEnv(t, reply)
	flow := textTransformTargetFlow()
	ws := flow.prepare(t, env)

	err := flow.run(context.Background(), env, ws, false, true)

	if err != nil {
		t.Fatalf("TransformHarness: %v", err)
	}
	assertDeployedText(t, ws, reply)
}

func TestHarnessText_WorkflowUpdateUsesTheNewAnswer(t *testing.T) {
	env := newTestTextEnv(t, bothRegions("1.0.0", "2.0.0"))
	ws := env.deploy(t)
	next := bothRegions("1.1.0", "2.1.0")
	env.module.answer(t, next)

	err := textWorkflowUpdateFlow().run(context.Background(), env, ws, false, true)

	if err != nil {
		t.Fatalf("UpdateWorkflows: %v", err)
	}
	for _, name := range []string{docformat.HarnessRegionName, docformat.OrchestratorHarnessRegionName} {
		assertTextRegion(t, textAgentPath(ws, "orchestrator"), name, next.Regions[name])
	}
	assertManifestOrchestratorVersions(t, ws, "orchestrator", "1.1.0", "2.1.0")
}

func TestHarnessText_TransformFromExternalHarnessAsksNothing(t *testing.T) {
	env := newTestTextEnv(t, bothRegions("1.0.0", "2.0.0"))
	ws := env.deploy(t)
	before := env.module.injectionRequests(t)

	_, err := env.svc.TransformHarness(context.Background(), app.TransformHarnessRequest{
		SourceHarnessID: textHarnessID, TargetHarnessID: hClaude, Workspace: ws,
		TargetModel: parityModel, AutoConfirmPlan: true,
	})

	if err != nil {
		t.Fatalf("TransformHarness: %v", err)
	}
	if got := env.module.injectionRequests(t) - before; got != 0 {
		t.Errorf("%d injections requests for a transform source, want none", got)
	}
}

func TestHarnessText_SecondRunOfASessionAsksAgainAndUsesTheNewAnswer(t *testing.T) {
	first, second := bothRegions("1.0.0", "2.0.0"), bothRegions("1.1.0", "2.1.0")
	env := newTestTextEnv(t, first)
	firstWS := env.deploy(t)
	env.module.answer(t, second)

	secondWS := env.deploy(t)

	if got := env.module.injectionRequests(t); got != 2 {
		t.Errorf("%d injections requests for two runs, want 2", got)
	}
	assertDeployedText(t, firstWS, first)
	assertDeployedText(t, secondWS, second)
}

func TestHarnessText_DeployRecordsTheVersionsOfTheDeployedText(t *testing.T) {
	reply := bothRegions("1.0.0", "2.0.0")
	env := newTestTextEnv(t, reply)

	ws := env.deploy(t)

	assertDeployedText(t, ws, reply)
	assertManifestInjectionsVersion(t, ws, "parity-runner", "1.0.0")
	for _, key := range textOrchestrators {
		assertManifestOrchestratorVersions(t, ws, key, "1.0.0", "2.0.0")
	}
}

// assertManifestInjectionsVersion checks the injections version recorded for one agent.
func assertManifestInjectionsVersion(t *testing.T, ws, key, want string) {
	t.Helper()
	if got := textManifestEntry(t, ws, key).InjectionsVersion; got != want {
		t.Errorf("%s: manifest injections version = %q, want %q", key, got, want)
	}
}

// assertManifestOrchestratorVersions checks both versions recorded for an orchestrator.
func assertManifestOrchestratorVersions(t *testing.T, ws, key, shared, orchestrator string) {
	t.Helper()
	assertManifestInjectionsVersion(t, ws, key, shared)
	if got := textManifestEntry(t, ws, key).OrchestratorInjectionsVersion; got != orchestrator {
		t.Errorf("%s: manifest orchestrator injections version = %q, want %q", key, got, orchestrator)
	}
}

func textManifestEntry(t *testing.T, ws, key string) domain.ManifestEntry {
	t.Helper()
	snap, err := manifest.NewStore().Load(ws)
	if err != nil {
		t.Fatalf("load manifest: %v", err)
	}
	for _, entry := range snap.Manifest.Entries {
		if entry.Ref.Kind == domain.ArtifactAgent && entry.Ref.Key == key {
			return entry
		}
	}
	t.Fatalf("no manifest entry for %s: %+v", key, snap.Manifest.Entries)
	return domain.ManifestEntry{}
}
