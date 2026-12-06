package app_test

// id_match_same_name_flows_test.go verifies, through the public service flows with the real
// planner, executor and manifest store, what happens when a file carrying a catalog agent's id,
// without deploy stamp or manifest record, sits exactly at the agent's own file name.
//
// Verified behaviours (Deploy, Deploy agents and Update, real runs and dry runs):
//   - The conflict prompt is raised for that file; the plan holds a conflict item for it.
//   - Overwrite replaces the file, backup-then-overwrite keeps a copy of the old bytes and
//     replaces it, skip leaves it byte-identical.
//   - A dry run reports the conflict and writes nothing.
//   - Regression: a file at that name with a different id raises no conflict prompt.

import (
	"context"
	"io/fs"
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

// sameNameFlow is one flow that runs the real planner over a workspace and returns its summary.
type sameNameFlow struct {
	name              string
	needsOrchestrator bool
	run               func(svc app.Service, ws string, dry bool) (domain.RunSummary, error)
}

func sameNameFlows() []sameNameFlow {
	return []sameNameFlow{
		{name: "deploy", run: func(svc app.Service, ws string, dry bool) (domain.RunSummary, error) {
			req := newDeployRequest(ws, "stub-harness", []string{"quick-fix"})
			req.DryRun = dry
			return svc.DeployNew(context.Background(), req)
		}},
		{name: "deploy-agents", run: func(svc app.Service, ws string, dry bool) (domain.RunSummary, error) {
			return svc.DeployAgents(context.Background(), app.DeployAgentsRequest{
				HarnessID: "stub-harness", WorkspacePath: ws, Scope: domain.ScopeProject,
				SubagentIDs:     []string{flowAgentKey},
				SkipAll:         map[domain.QuestionID]bool{domain.QTierModel: true, domain.QAgentModel: true},
				AutoConfirmPlan: true, DryRun: dry,
			})
		}},
		{name: "update", needsOrchestrator: true, run: func(svc app.Service, ws string, dry bool) (domain.RunSummary, error) {
			return svc.Update(context.Background(), app.UpdateRequest{
				HarnessID: "stub-harness", WorkspacePath: ws, AutoConfirmPlan: true, DryRun: dry,
			})
		}},
	}
}

// sameNameTarget is the agent's own planned path.
func sameNameTarget() string { return filepath.Join(flowAgentsSubdir, flowAgentKey+".md") }

// newSameNameWorkspace returns a service with the real planner, executor and manifest store, and
// a workspace whose agents folder holds the agent file written by write at the agent's own name.
func newSameNameWorkspace(t *testing.T, f sameNameFlow, stub *interactiontest.Stub, write func(t *testing.T, dir, name string)) (app.Service, string) {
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
	write(t, dir, flowAgentKey+".md")

	deps, _ := newBaseDeps(t, stub)
	store := manifest.NewStore()
	deps.Registry = newIDAwareRegistry(newIDAwareHarnessModule(flowAgentsSubdir))
	deps.Planner, deps.Manifest = plan.New(), store
	deps.Executor = deploy.NewExecutor(store, deps.Logger, deps.Todo)
	return app.New(deps), ws
}

func plainIDFileWriter(t *testing.T, dir, name string) { flowIDFile(t, dir, name, "") }

// answerConflict scripts the decision for the conflict prompt of the agent's own file.
func answerConflict(decision domain.ConflictDecision) *interactiontest.Stub {
	return interactiontest.NewBuilder().
		AnswerSelectOne(domain.QLocalModification, sameNameTarget(), string(decision)).
		AnswerReview(true).Build()
}

func forEachSameNameFlow(t *testing.T, dryRuns []bool, body func(t *testing.T, f sameNameFlow, dry bool)) {
	for _, f := range sameNameFlows() {
		for _, dry := range dryRuns {
			name := f.name
			if dry {
				name += "-dry-run"
			}
			t.Run(name, func(t *testing.T) { body(t, f, dry) })
		}
	}
}

// fileWithContentExists reports whether any file under root other than skip holds exactly want.
func fileWithContentExists(t *testing.T, root, skip, want string) bool {
	t.Helper()
	found := false
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || p == skip {
			return err
		}
		if b, rerr := os.ReadFile(p); rerr == nil && string(b) == want {
			found = true
		}
		return nil
	})
	if err != nil {
		t.Fatalf("WalkDir: %v", err)
	}
	return found
}

func TestFlows_SameNameForeignFile_RaisesConflictPromptAndSkipLeavesItByteIdentical(t *testing.T) {
	forEachSameNameFlow(t, []bool{false}, func(t *testing.T, f sameNameFlow, dry bool) {
		stub := answerConflict(domain.DecisionSkip)
		svc, ws := newSameNameWorkspace(t, f, stub, plainIDFileWriter)
		target := filepath.Join(ws, sameNameTarget())
		before := mustReadFlowFile(t, target)

		_, err := f.run(svc, ws, dry)

		if err != nil {
			t.Fatalf("flow failed: %v", err)
		}
		if !stub.WasAsked(domain.QLocalModification, sameNameTarget()) {
			t.Errorf("no conflict prompt for %s: a file of unknown origin at the target path needs consent", sameNameTarget())
		}
		if after := mustReadFlowFile(t, target); after != before {
			t.Errorf("file changed although the user chose skip:\nbefore %q\nafter  %q", before, after)
		}
	})
}

func TestFlows_SameNameForeignFile_OverwriteReplacesIt(t *testing.T) {
	forEachSameNameFlow(t, []bool{false}, func(t *testing.T, f sameNameFlow, dry bool) {
		stub := answerConflict(domain.DecisionOverwrite)
		svc, ws := newSameNameWorkspace(t, f, stub, plainIDFileWriter)
		target := filepath.Join(ws, sameNameTarget())
		before := mustReadFlowFile(t, target)

		_, err := f.run(svc, ws, dry)

		if err != nil {
			t.Fatalf("flow failed: %v", err)
		}
		if !stub.WasAsked(domain.QLocalModification, sameNameTarget()) {
			t.Error("no conflict prompt for the file of unknown origin")
		}
		if after := mustReadFlowFile(t, target); after == before {
			t.Error("file unchanged although the user chose overwrite")
		}
	})
}

func TestFlows_SameNameForeignFile_BackupThenOverwriteKeepsOldBytesAndReplacesIt(t *testing.T) {
	forEachSameNameFlow(t, []bool{false}, func(t *testing.T, f sameNameFlow, dry bool) {
		stub := answerConflict(domain.DecisionBackupThenOverwrite)
		svc, ws := newSameNameWorkspace(t, f, stub, plainIDFileWriter)
		target := filepath.Join(ws, sameNameTarget())
		before := mustReadFlowFile(t, target)

		_, err := f.run(svc, ws, dry)

		if err != nil {
			t.Fatalf("flow failed: %v", err)
		}
		if !stub.WasAsked(domain.QLocalModification, sameNameTarget()) {
			t.Error("no conflict prompt for the file of unknown origin")
		}
		if after := mustReadFlowFile(t, target); after == before {
			t.Error("file unchanged although the user chose backup then overwrite")
		}
		if !fileWithContentExists(t, ws, target, before) {
			t.Error("no backup copy holds the old bytes of the replaced file")
		}
	})
}

func TestFlows_SameNameForeignFile_DryRunReportsConflictAndWritesNothing(t *testing.T) {
	forEachSameNameFlow(t, []bool{true}, func(t *testing.T, f sameNameFlow, dry bool) {
		stub := answerConflict(domain.DecisionOverwrite)
		svc, ws := newSameNameWorkspace(t, f, stub, plainIDFileWriter)
		target := filepath.Join(ws, sameNameTarget())
		before := mustReadFlowFile(t, target)

		summary, err := f.run(svc, ws, dry)

		if err != nil {
			t.Fatalf("flow failed: %v", err)
		}
		if summary.DryRunPlan == nil {
			t.Fatal("dry run returned no plan")
		}
		item, ok := findPlanItem(summary.DryRunPlan.Items, flowAgentKey)
		if !ok || item.Action != domain.ActionConflict {
			t.Fatalf("dry-run item = %+v (found %v), want a conflict item", item, ok)
		}
		if item.TargetPath != sameNameTarget() {
			t.Errorf("TargetPath = %q, want %q", item.TargetPath, sameNameTarget())
		}
		if after := mustReadFlowFile(t, target); after != before {
			t.Errorf("dry run changed the file:\nbefore %q\nafter  %q", before, after)
		}
	})
}

func TestFlows_SameNameFileWithDifferentID_RaisesNoConflictPrompt(t *testing.T) {
	forEachSameNameFlow(t, []bool{false, true}, func(t *testing.T, f sameNameFlow, dry bool) {
		stub := answerConflict(domain.DecisionSkip)
		svc, ws := newSameNameWorkspace(t, f, stub, func(t *testing.T, dir, name string) {
			writeAgentFileWithID(t, dir, name, "999")
		})

		_, err := f.run(svc, ws, dry)

		if err != nil {
			t.Fatalf("flow failed: %v", err)
		}
		if stub.WasAsked(domain.QLocalModification, sameNameTarget()) {
			t.Error("conflict prompt raised for a file carrying another id: that case keeps today's behaviour")
		}
	})
}
