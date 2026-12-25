package fingerprint_test

import (
	"context"
	"io/fs"
	"path/filepath"
	"testing"

	"mosaic-agent-test/internal/preflight"
)

func TestAgents_UnchangedCatalogueGivesTheSameFingerprint(t *testing.T) {
	w := newTestWorld(t)

	first := orchestratorPrint(t, w, "claude-code")
	second := orchestratorPrint(t, w, "claude-code")
	// A second world has the same content in other folders.
	elsewhere := orchestratorPrint(t, newTestWorld(t), "claude-code")

	if first != second {
		t.Errorf("two unchanged calls differ: %q, %q", first, second)
	}
	if first != elsewhere {
		t.Errorf("file location changes the fingerprint: %q, %q", first, elsewhere)
	}
}

func TestAgents_ChangeToWhatIsDeployedIntoTheOrchestratorChangesTheFingerprint(t *testing.T) {
	cases := []struct{ name, file string }{
		{"orchestrator definition", "catalog/Orchestrator/orchestrator.md"},
		{"harness content", injectionsDir + "HarnessInjections.md"},
		{"harness orchestrator content", injectionsDir + "HarnessInjectionsOrchestrator.md"},
		{"communication protocol", "catalog/CommunicationProtocol.md"},
		{"shared sections", "catalog/DeployedSections.md"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			w := newTestWorld(t)
			before := orchestratorPrint(t, w, "claude-code")

			w.add(t, tc.file, "Added line.\n")

			if after := orchestratorPrint(t, w, "claude-code"); after == before {
				t.Errorf("fingerprint %q did not change", after)
			}
		})
	}
}

func TestAgents_ChangeElsewhereKeepsTheFingerprint(t *testing.T) {
	cases := []struct{ name, file, addition string }{
		{"used workflow", "catalog/Workflows/T/flow-a.md", "Added line.\n"},
		{"unused workflow", "catalog/Workflows/T/flow-unused.md", "Added line.\n"},
		{"agent of a used workflow", "catalog/Subagents/T/worker-a.md", "Added line.\n"},
		{"infrastructure agent", "catalog/Subagents/T/infra-a.md", "Added line.\n"},
		{"content of another harness", "catalog/HarnessInjections/OpenCode V2/HarnessInjectionsOrchestrator.md", "Added line.\n"},
		{"test definition", "suite/alpha/alpha.test.yaml", "description: Reworded.\n"},
		{"stub registry", "suite/alpha/alpha.stubs.json", "\n"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			w := newTestWorld(t)
			before := orchestratorPrint(t, w, "claude-code")

			w.add(t, tc.file, tc.addition)

			if after := orchestratorPrint(t, w, "claude-code"); after != before {
				t.Errorf("fingerprint changed from %q to %q", before, after)
			}
		})
	}
}

// orchestratorPrintOf returns the orchestrator fingerprint for one test of the
// world, resolved with the given subject model.
func orchestratorPrintOf(t *testing.T, w world, model, test string) string {
	t.Helper()
	f, _ := newTestFingerprinter(t, w)
	prints, err := f.Agents(context.Background(), "claude-code", w.catalog,
		[]preflight.ResolvedTest{w.resolve(t, model)[test]})
	if err != nil {
		t.Fatalf("agent fingerprints for %s: %v", test, err)
	}
	if prints["orchestrator"] == "" {
		t.Fatalf("agent fingerprints %v have none for the orchestrator", prints)
	}
	return prints["orchestrator"]
}

// The tests of the world differ in the workflows and infrastructure agents
// they select.
func TestAgents_SelectedWorkflowsAndInfrastructureAgentsKeepTheFingerprint(t *testing.T) {
	w := newTestWorld(t)

	alpha := orchestratorPrintOf(t, w, "model-x", "alpha")

	for _, name := range []string{"beta", "gamma"} {
		if got := orchestratorPrintOf(t, w, "model-x", name); got != alpha {
			t.Errorf("fingerprint with the selection of %s = %q, want %q as with alpha", name, got, alpha)
		}
	}
}

func TestAgents_SelectedModelDoesNotChangeTheFingerprint(t *testing.T) {
	w := newTestWorld(t)

	first := orchestratorPrintOf(t, w, "model-x", "alpha")
	second := orchestratorPrintOf(t, w, "model-y", "alpha")

	if first != second {
		t.Errorf("fingerprint depends on the selected model: %q, %q", first, second)
	}
}

func TestAgents_ChangeToContentOfTheGivenHarnessChangesTheFingerprint(t *testing.T) {
	w := newTestWorld(t)
	before := orchestratorPrint(t, w, "opencode-v2")

	w.add(t, "catalog/HarnessInjections/OpenCode V2/HarnessInjectionsOrchestrator.md", "Added line.\n")

	if after := orchestratorPrint(t, w, "opencode-v2"); after == before {
		t.Errorf("fingerprint %q did not change", after)
	}
}

func TestAgents_ReturnsOneFingerprintPerSubjectAgent(t *testing.T) {
	w := newTestWorld(t)
	f, _ := newTestFingerprinter(t, w)
	tests := w.resolve(t, "model-x")
	other := tests["beta"]
	other.Definition.Subject.CatalogAgentKey = "planner"

	prints, err := f.Agents(context.Background(), "claude-code", w.catalog,
		[]preflight.ResolvedTest{tests["alpha"], tests["beta"], other})

	if err != nil {
		t.Fatalf("agent fingerprints: %v", err)
	}
	if len(prints) != 2 || prints["orchestrator"] == "" || prints["planner"] == "" {
		t.Fatalf("fingerprints = %v, want one each for orchestrator and planner", prints)
	}
	if prints["orchestrator"] == prints["planner"] {
		t.Errorf("different agents share the fingerprint %q", prints["planner"])
	}
}

func TestAgents_LeavesNoFilesBehind(t *testing.T) {
	w := newTestWorld(t)
	f, scratch := newTestFingerprinter(t, w)
	tests := w.resolve(t, "model-x")

	_, err := f.Agents(context.Background(), "claude-code", w.catalog, []preflight.ResolvedTest{tests["alpha"]})

	if err != nil {
		t.Fatalf("agent fingerprints: %v", err)
	}
	walkErr := filepath.WalkDir(scratch, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.IsDir() {
			t.Errorf("file left behind: %s", path)
		}
		return nil
	})
	if walkErr != nil {
		t.Fatalf("reading scratch folder: %v", walkErr)
	}
}

func TestAgents_SubjectThatCannotBeReadIsAnError(t *testing.T) {
	w := newTestWorld(t)
	f, _ := newTestFingerprinter(t, w)
	tests := w.resolve(t, "model-x")
	w.remove(t, "catalog/Orchestrator/orchestrator.md")

	prints, err := f.Agents(context.Background(), "claude-code", w.catalog, []preflight.ResolvedTest{tests["alpha"]})

	if err == nil {
		t.Fatalf("got fingerprints %v, want an error", prints)
	}
}
