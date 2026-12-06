package app_test

// id_match_flows_test.go verifies, through the public service flows, that a file whose numeric
// id equals a catalog agent's id counts as that agent's deployed copy only when corroborated by
// a deploy stamp or a manifest record. It runs the real planner with a plan-capturing executor
// for Deploy, Deploy agents, Update and workflow update, each as a real run and as a dry run.
//
// Verified behaviours:
//   - A foreign file (plain id, no stamp, no record) under another name does not make the
//     agent deployed: the agent is planned as a create under its own name, the foreign file has
//     no plan item and is byte-identical afterwards.
//   - A foreign file next to a stamped renamed copy of the same id raises no ambiguous-id error
//     and the agent is found at the renamed copy (not a create).
//   - A renamed agent whose manifest record points at a vanished path is still found by id.
//   - A stamped file without a manifest is still found by id.
//
// Deploy hooks resolve no agents (their artifact set holds hooks only), so the rule has no
// observable effect there beyond what these flows show.

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"mosaic-common/agentfields"
	"mosaic-deploy/internal/app"
	"mosaic-deploy/internal/app/interactiontest"
	"mosaic-deploy/internal/domain"
	"mosaic-deploy/internal/manifest"
	"mosaic-deploy/internal/plan"
)

const (
	flowAgentsSubdir = ".mosaic"
	flowAgentKey     = "test-runner"
	flowAgentID      = "1"
)

// flowOrchestrator is a deployed orchestrator in managed form with the quick-fix workflow.
const flowOrchestrator = "---\nversion: \"1.0.0\"\n---\n" +
	"<Identity type=\"core\">\n" +
	"<AvailableWorkflows type=\"managed\">\n" +
	"<Workflow type=\"managed\" name=\"quick-fix\" version=\"1.0\">\n" +
	"Quick fix content.\n" +
	"</Workflow>\n" +
	"</AvailableWorkflows>\n" +
	"</Identity>\n"

// flowRun is one flow invocation on a prepared workspace.
type flowRun struct {
	name string
	// needsOrchestrator is true for the flows that start from a deployed orchestrator.
	needsOrchestrator bool
	run               func(svc app.Service, ws string, dry bool) error
}

func flowRuns() []flowRun {
	return []flowRun{
		{name: "deploy", run: func(svc app.Service, ws string, dry bool) error {
			req := newDeployRequest(ws, "stub-harness", []string{"quick-fix"})
			req.DryRun = dry
			_, err := svc.DeployNew(context.Background(), req)
			return err
		}},
		{name: "deploy-agents", run: func(svc app.Service, ws string, dry bool) error {
			_, err := svc.DeployAgents(context.Background(), app.DeployAgentsRequest{
				HarnessID: "stub-harness", WorkspacePath: ws, Scope: domain.ScopeProject,
				SubagentIDs:     []string{flowAgentKey},
				SkipAll:         map[domain.QuestionID]bool{domain.QTierModel: true, domain.QAgentModel: true},
				AutoConfirmPlan: true, DryRun: dry,
			})
			return err
		}},
		{name: "update", needsOrchestrator: true, run: func(svc app.Service, ws string, dry bool) error {
			_, err := svc.Update(context.Background(), app.UpdateRequest{
				HarnessID: "stub-harness", WorkspacePath: ws, AutoConfirmPlan: true, DryRun: dry,
			})
			return err
		}},
		{name: "workflow-update", needsOrchestrator: true, run: func(svc app.Service, ws string, dry bool) error {
			_, err := svc.UpdateWorkflows(context.Background(), app.WorkflowUpdateRequest{
				HarnessID: "stub-harness", WorkspacePath: ws, WorkflowIDs: []string{"quick-fix"},
				AutoConfirmPlan: true, DryRun: dry,
			})
			return err
		}},
	}
}

// flowSetup is the workspace state of one scenario.
type flowSetup struct {
	// files writes the agent files into the agents directory.
	files func(t *testing.T, dir string)
	// records are the manifest agent records of the run's harness.
	records []domain.ManifestEntry
}

// runFlow prepares the workspace, runs f and returns the captured plan, the workspace and the
// flow error.
func runFlow(t *testing.T, f flowRun, dry bool, s flowSetup) (*domain.Plan, string, error) {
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
	s.files(t, dir)

	exec := &planCapturingExecutor{result: newMinimalExecResult(ws)}
	deps, _ := newBaseDeps(t, interactiontest.NewBuilder().AnswerReview(true).Build())
	deps.Registry = newIDAwareRegistry(newIDAwareHarnessModule(flowAgentsSubdir))
	deps.Planner, deps.Executor = plan.New(), exec
	if len(s.records) > 0 {
		deps.Manifest = &stubManifestStore{snap: manifest.Snapshot{State: manifest.StatePresent, Manifest: domain.Manifest{
			SchemaVersion: manifest.SchemaVersion,
			Harnesses:     []domain.HarnessSection{{HarnessID: "stub-harness"}},
			Entries:       s.records,
		}}}
	}

	err := f.run(app.New(deps), ws, dry)
	return exec.capturedPlan, ws, err
}

// flowStampLine is the frontmatter line that marks a fixture as written by a MOSAIC deploy.
// Fixtures that stand for MOSAIC-deployed agent files carry it; one without it is foreign.
func flowStampLine() string { return agentfields.VersionStampKeys()[0] + ": \"1.0.0\"\n" }

// flowIDContent is the content of an agent file with the flow agent's id and, when stampKey
// is not empty, that deploy stamp key.
func flowIDContent(stampKey string) string {
	content := "---\nid: \"" + flowAgentID + "\"\nversion: \"1.0.0\"\n"
	if stampKey != "" {
		content += stampKey + ": \"1.0.0\"\n"
	}
	return content + "---\nDeployed agent content.\n"
}

// flowIDFile writes an agent file with the flow agent's id; stampKey "" writes a plain id.
func flowIDFile(t *testing.T, dir, name, stampKey string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(flowIDContent(stampKey)), 0o644); err != nil {
		t.Fatalf("WriteFile(%q): %v", name, err)
	}
}

func flowAgentRecord(path string) domain.ManifestEntry {
	return domain.ManifestEntry{
		Harness:    "stub-harness",
		Ref:        domain.ArtifactRef{Kind: domain.ArtifactAgent, Key: flowAgentKey},
		TargetPath: filepath.ToSlash(path),
	}
}

// forEachFlow runs body for every flow, as a real run and as a dry run.
func forEachFlow(t *testing.T, body func(t *testing.T, f flowRun, dry bool)) {
	for _, f := range flowRuns() {
		for _, dry := range []bool{false, true} {
			name := f.name
			if dry {
				name += "-dry-run"
			}
			t.Run(name, func(t *testing.T) { body(t, f, dry) })
		}
	}
}

func TestFlows_ForeignIDFileUnderOtherName_AgentIsCreatedAndFileLeftAlone(t *testing.T) {
	forEachFlow(t, func(t *testing.T, f flowRun, dry bool) {
		foreignPath := filepath.Join(flowAgentsSubdir, "foreign.md")
		p, ws, err := runFlow(t, f, dry, flowSetup{files: func(t *testing.T, dir string) {
			flowIDFile(t, dir, "foreign.md", "")
		}})
		before := flowIDContent("")
		if err != nil {
			t.Fatalf("flow failed: %v", err)
		}
		if p == nil {
			t.Fatal("executor was not reached")
		}

		item, ok := findPlanItem(p.Items, flowAgentKey)
		if !ok {
			t.Fatalf("plan has no item for %s", flowAgentKey)
		}
		if item.Action != domain.ActionCreate {
			t.Errorf("action = %s, want create: the foreign file does not make the agent deployed", item.Action)
		}
		if want := filepath.Join(flowAgentsSubdir, flowAgentKey+".md"); item.TargetPath != want {
			t.Errorf("target = %q, want the agent's own name %q", item.TargetPath, want)
		}
		for _, it := range p.Items {
			if it.TargetPath == foreignPath {
				t.Errorf("plan item %+v targets the foreign file, want none", it)
			}
		}
		if after := mustReadFlowFile(t, filepath.Join(ws, foreignPath)); after != before {
			t.Errorf("foreign file changed:\nbefore %q\nafter  %q", before, after)
		}
	})
}

func TestFlows_ForeignFileNextToStampedRenamedCopy_IsNotAmbiguous(t *testing.T) {
	forEachFlow(t, func(t *testing.T, f flowRun, dry bool) {
		p, _, err := runFlow(t, f, dry, flowSetup{files: func(t *testing.T, dir string) {
			flowIDFile(t, dir, "foreign.md", "")
			flowIDFile(t, dir, "renamed.md", agentfields.VersionStampKeys()[0])
		}})

		if errors.Is(err, app.ErrAmbiguousDeployedID) {
			t.Fatalf("flow failed with the ambiguous-id error: %v; a foreign file must not count", err)
		}
		if err != nil {
			t.Fatalf("flow failed: %v", err)
		}
		assertAgentNotCreated(t, p, "found at the stamped renamed copy")
	})
}

func TestFlows_TwoStampedCopiesOfOneID_StillFailAsAmbiguous(t *testing.T) {
	forEachFlow(t, func(t *testing.T, f flowRun, dry bool) {
		_, _, err := runFlow(t, f, dry, flowSetup{files: func(t *testing.T, dir string) {
			flowIDFile(t, dir, "one.md", agentfields.VersionStampKeys()[0])
			flowIDFile(t, dir, "two.md", agentfields.VersionStampKeys()[0])
		}})

		if !errors.Is(err, app.ErrAmbiguousDeployedID) {
			t.Errorf("err = %v, want ErrAmbiguousDeployedID for two corroborated files", err)
		}
	})
}

func TestFlows_RenamedAgentWithManifestRecordAtVanishedPath_IsFoundByID(t *testing.T) {
	forEachFlow(t, func(t *testing.T, f flowRun, dry bool) {
		p, _, err := runFlow(t, f, dry, flowSetup{
			files: func(t *testing.T, dir string) { flowIDFile(t, dir, "renamed.md", "") },
			records: []domain.ManifestEntry{
				flowAgentRecord(filepath.Join(flowAgentsSubdir, flowAgentKey+".md")),
			},
		})

		if err != nil {
			t.Fatalf("flow failed: %v", err)
		}
		assertAgentNotCreated(t, p, "found by id at the renamed file")
	})
}

func TestFlows_StampedFileWithoutManifest_IsFoundByID(t *testing.T) {
	forEachFlow(t, func(t *testing.T, f flowRun, dry bool) {
		p, _, err := runFlow(t, f, dry, flowSetup{files: func(t *testing.T, dir string) {
			flowIDFile(t, dir, "renamed.md", agentfields.VersionStampKeys()[0])
		}})

		if err != nil {
			t.Fatalf("flow failed: %v", err)
		}
		assertAgentNotCreated(t, p, "found by id at the stamped file")
	})
}

// assertAgentNotCreated fails when the plan creates the flow agent. An agent that is found as
// deployed is either planned with another action or, in workflow update, not planned at all
// (only newly required agents enter that plan).
func assertAgentNotCreated(t *testing.T, p *domain.Plan, found string) {
	t.Helper()
	if item, ok := findPlanItem(p.Items, flowAgentKey); ok && item.Action == domain.ActionCreate {
		t.Errorf("agent planned as %s, want it %s", item.Action, found)
	}
}

func mustReadFlowFile(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("ReadFile(%q): %v", path, err)
	}
	return string(b)
}
