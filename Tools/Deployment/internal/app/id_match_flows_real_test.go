package app_test

// id_match_flows_real_test.go verifies, with the real executor and manifest store, what the
// flows do to the workspace when a foreign file carries a catalog agent's id.
//
// Verified behaviours:
//   - A real run leaves the foreign file byte-identical, writes the agent under its own name
//     and a second run over the same workspace does not fail with the ambiguous-id error and
//     again leaves the foreign file untouched (Deploy, Deploy agents, Update, workflow update).
//   - Deploy hooks with a foreign id-carrying agent file in the workspace completes and leaves
//     the file untouched: hooks resolve no agents, so the rule is harmless there.

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"mosaic-deploy/internal/app"
	"mosaic-deploy/internal/app/interactiontest"
	"mosaic-deploy/internal/deploy"
	"mosaic-deploy/internal/domain"
	"mosaic-deploy/internal/manifest"
	"mosaic-deploy/internal/plan"
)

// newRealFlowService returns a service wired with the real planner, executor and manifest
// store over a workspace that holds the foreign id file (and the orchestrator when the flow
// needs one).
func newRealFlowService(t *testing.T, f flowRun) (app.Service, string) {
	t.Helper()
	ws := t.TempDir()
	dir := filepath.Join(ws, flowAgentsSubdir)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}
	if f.needsOrchestrator {
		if err := os.WriteFile(filepath.Join(dir, "orchestrator.md"), []byte(flowOrchestrator), 0o644); err != nil {
			t.Fatalf("write orchestrator: %v", err)
		}
	}
	flowIDFile(t, dir, "foreign.md", "")

	deps, _ := newBaseDeps(t, interactiontest.NewBuilder().AnswerReview(true).Build())
	store := manifest.NewStore()
	deps.Registry = newIDAwareRegistry(newIDAwareHarnessModule(flowAgentsSubdir))
	deps.Planner, deps.Manifest = plan.New(), store
	deps.Executor = deploy.NewExecutor(store, deps.Logger, deps.Todo)
	return app.New(deps), ws
}

func TestFlows_RealRunsTwiceWithForeignFile_ForeignUntouchedAgentCreatedSecondRunSucceeds(t *testing.T) {
	for _, f := range flowRuns() {
		t.Run(f.name, func(t *testing.T) {
			svc, ws := newRealFlowService(t, f)
			foreign := filepath.Join(ws, flowAgentsSubdir, "foreign.md")
			own := filepath.Join(ws, flowAgentsSubdir, flowAgentKey+".md")
			want := flowIDContent("")

			firstErr := f.run(svc, ws, false)

			if firstErr != nil {
				t.Fatalf("first run failed: %v", firstErr)
			}
			if got := mustReadFlowFile(t, foreign); got != want {
				t.Errorf("foreign file changed by the first run:\nbefore %q\nafter  %q", want, got)
			}
			if _, err := os.Stat(own); err != nil {
				t.Fatalf("agent file not written under its own name: %v", err)
			}

			secondErr := f.run(svc, ws, false)

			if errors.Is(secondErr, app.ErrAmbiguousDeployedID) {
				t.Errorf("second run failed with the ambiguous-id error: %v", secondErr)
			} else if secondErr != nil {
				t.Errorf("second run failed: %v", secondErr)
			}
			if got := mustReadFlowFile(t, foreign); got != want {
				t.Errorf("foreign file changed by the second run:\nbefore %q\nafter  %q", want, got)
			}
		})
	}
}

func TestDeployHooks_ForeignIDAgentFile_RunSucceedsAndFileUntouched(t *testing.T) {
	deps, ws := newBaseDeps(t, interactiontest.NewBuilder().AnswerReview(true).Build())
	deps.Catalog = catalogWithHookBundles()
	deps.Registry = newIDAwareRegistry(newIDAwareHarnessModule(flowAgentsSubdir))
	deps.Planner = &stubPlanner{plan: hooksPlan(ws)}
	dir := filepath.Join(ws, flowAgentsSubdir)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}
	flowIDFile(t, dir, "foreign.md", "")

	_, err := app.New(deps).DeployHooks(context.Background(), app.DeployHooksRequest{
		HarnessID: "stub-harness", WorkspacePath: ws, Scope: domain.ScopeProject,
		HookIDs: []string{"git-hooks"}, AutoConfirmPlan: true,
	})

	if err != nil {
		t.Fatalf("DeployHooks: %v", err)
	}
	if got := mustReadFlowFile(t, filepath.Join(dir, "foreign.md")); got != flowIDContent("") {
		t.Errorf("foreign file changed by deploy hooks: %q", got)
	}
}
