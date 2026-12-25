package fingerprint_test

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"mosaic-agent-test/internal/authoring"
	"mosaic-agent-test/internal/domain"
	"mosaic-agent-test/internal/fingerprint"
	"mosaic-agent-test/internal/fixtures"
	"mosaic-agent-test/internal/preflight"
)

// world is a small catalogue and suite in a temporary folder.
//
// Test "alpha" uses workflow flow-a, infrastructure agent infra-a, a seed
// fixture that refers to a second fixture, and a stub side effect fixture.
// Test "beta" uses workflow flow-b and its own files. Test "gamma" declares a
// stub agent file.
type world struct {
	root    string
	catalog string
	shared  string
	suite   string
}

const injectionsDir = "catalog/HarnessInjections/Claude Code/"

func newTestWorld(t *testing.T) world {
	t.Helper()
	root := t.TempDir()
	w := world{
		root:    root,
		catalog: filepath.Join(root, "catalog"),
		shared:  filepath.Join(root, "shared"),
		suite:   filepath.Join(root, "suite", "main.suite.yaml"),
	}
	for path, content := range catalogFiles() {
		w.put(t, path, content)
	}
	for path, content := range suiteFiles() {
		w.put(t, path, content)
	}
	return w
}

func agentFile(key string) string {
	tier := domain.TierTestStub
	if key == "orchestrator" {
		tier = domain.TierTestSubject
	}
	return fmt.Sprintf("---\nname: %s\nversion: 1.0.0\nrecommended_tier: %s\n---\nDefinition of %s.\n", key, tier, key)
}

func workflowFile(id, agent string) string {
	return fmt.Sprintf("---\nid: %s\nversion: \"1.0\"\nreferenced_agents:\n  - %s\n---\n"+
		"<Workflow type=\"core\" name=\"%s\" version=\"1.0\">\nRoute to %s.\n</Workflow>\n", id, agent, id, agent)
}

func catalogFiles() map[string]string {
	files := map[string]string{
		"catalog/catalog-identity.yaml":                                          "id: fp\nname: FP\nversion: \"1.0.0\"\n",
		"catalog/CommunicationProtocol.md":                                       "Protocol text.\n",
		"catalog/DeployedSections.md":                                            "Shared sections.\n",
		"catalog/Orchestrator/orchestrator.md":                                   agentFile("orchestrator"),
		injectionsDir + "HarnessInjections.md":                                   "Claude content.\n",
		injectionsDir + "HarnessInjectionsOrchestrator.md":                       "Claude orchestrator content.\n",
		"catalog/HarnessInjections/OpenCode V2/HarnessInjections.md":             "OpenCode content.\n",
		"catalog/HarnessInjections/OpenCode V2/HarnessInjectionsOrchestrator.md": "OpenCode orchestrator content.\n",
		"catalog/Workflows/Index.md":                                             "# Index\n",
		"catalog/Workflows/T/flow-a.md":                                          workflowFile("flow-a", "worker-a"),
		"catalog/Workflows/T/flow-b.md":                                          workflowFile("flow-b", "worker-b"),
		"catalog/Workflows/T/flow-unused.md":                                     workflowFile("flow-unused", "worker-unused"),
	}
	for _, key := range []string{"worker-a", "worker-b", "worker-unused", "infra-a", "planner"} {
		files["catalog/Subagents/T/"+key+".md"] = agentFile(key)
	}
	return files
}

func definitionYAML(name string, id int, subjectExtra, rest string) string {
	return fmt.Sprintf(`schema_version: 1
name: %s
id: %d
version: 1
changelog:
  - version: 1
    date: "2026-01-01"
    changes: "Initial."
layer: orchestrator
subject:
  identity: orchestrator
  agent: orchestrator
%s
stub_registry: %s.stubs.json
%s`, name, id, subjectExtra, name, rest)
}

func registryJSON(name, reply, effects string) string {
	return fmt.Sprintf(`{"schema_version": 1, "test_id": %q, "on_unmatched": "halt", "stubs": [
  {"match": {"tool": "dispatch", "agent": "worker-a", "invocation": 1},
   "response": {"status_message": %q}%s}
]}`, name, reply, effects)
}

func suiteFiles() map[string]string {
	alpha := definitionYAML("alpha", 1,
		"  workflows: [flow-a]\n  infrastructure_agents: [infra-a]",
		"seed_files:\n  - path: seed.md\n    ref: alpha-seed.md\n")
	beta := definitionYAML("beta", 2,
		"  workflows: [flow-b]\n  infrastructure_agents: []",
		"seed_files:\n  - path: seed.md\n    ref: beta-seed.md\n")
	gamma := definitionYAML("gamma", 3,
		"  workflows: []\n  infrastructure_agents: []",
		"stub_agents:\n  - identity: { tool: dispatch, agent: worker-a }\n    source: stub-worker.md\n")

	return map[string]string{
		"suite/main.suite.yaml": "schema_version: 1\nid: main\ntests:\n" +
			"  - path: alpha/alpha.test.yaml\n  - path: beta/beta.test.yaml\n  - path: gamma/gamma.test.yaml\n",

		"suite/alpha/alpha.test.yaml": alpha,
		"suite/alpha/alpha.stubs.json": registryJSON("alpha", "done",
			`, "side_effects": {"create_files": [{"path": "out.md", "ref": "alpha-effect.md"}]}`),
		"suite/alpha/fixtures/alpha-seed.md": `{"$ref": "alpha-inner.md"}`,
		"shared/alpha-inner.md":              "inner seed content\n",
		"suite/alpha/alpha-effect.md":        "effect content\n",

		"suite/beta/beta.test.yaml":    beta,
		"suite/beta/beta.stubs.json":   registryJSON("beta", "done", ""),
		"suite/beta/beta-seed.md":      "beta seed\n",
		"suite/gamma/gamma.test.yaml":  gamma,
		"suite/gamma/gamma.stubs.json": registryJSON("gamma", "done", ""),
		"suite/gamma/stub-worker.md":   agentFile("stub-worker"),
	}
}

func (w world) path(rel string) string {
	return filepath.Join(w.root, filepath.FromSlash(rel))
}

func (w world) put(t *testing.T, rel, content string) {
	t.Helper()
	full := w.path(rel)
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		t.Fatalf("creating folder for %s: %v", rel, err)
	}
	if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
		t.Fatalf("writing %s: %v", rel, err)
	}
}

// add appends text to an existing file.
func (w world) add(t *testing.T, rel, text string) {
	t.Helper()
	data, err := os.ReadFile(w.path(rel))
	if err != nil {
		t.Fatalf("reading %s: %v", rel, err)
	}
	w.put(t, rel, string(data)+text)
}

func (w world) remove(t *testing.T, rel string) {
	t.Helper()
	if err := os.Remove(w.path(rel)); err != nil {
		t.Fatalf("removing %s: %v", rel, err)
	}
}

func (w world) resolver(t *testing.T) fixtures.ResolverFactory {
	t.Helper()
	factory, err := fixtures.NewResolverFactory(w.shared)
	if err != nil {
		t.Fatalf("resolver factory: %v", err)
	}
	return factory
}

// resolve runs pre-flight over the suite and returns the resolved tests by
// name. No deployer is supplied, so catalogue tests report their stubbed
// collaborators as undeclared; that is the only error tolerated.
func (w world) resolve(t *testing.T, model string) map[string]preflight.ResolvedTest {
	t.Helper()
	plan, report := preflight.Validate(preflight.Input{
		SuitePath:       w.suite,
		FixtureRoot:     w.shared,
		CatalogFolder:   w.catalog,
		HarnessID:       "claude-code",
		ResolverFactory: w.resolver(t),
		Overrides:       preflight.Overrides{SubjectModel: model},
	})
	for _, d := range report.Diagnostics {
		if d.Severity == authoring.SeverityError && d.Code != "undeclared-stub-agent" {
			t.Fatalf("world suite is invalid: %+v", d)
		}
	}
	tests := map[string]preflight.ResolvedTest{}
	for _, test := range plan.Tests {
		tests[test.Definition.Name] = test
	}
	if len(tests) != 3 {
		t.Fatalf("world suite resolved %d tests, want 3", len(tests))
	}
	return tests
}

// newTestFingerprinter returns a fingerprinter over the world and the folder
// it may write temporary files to.
func newTestFingerprinter(t *testing.T, w world) (*fingerprint.Fingerprinter, string) {
	t.Helper()
	scratch := t.TempDir()
	return fingerprint.New(fingerprint.Options{
		Deployer:    newMockDeployer,
		ScratchRoot: scratch,
	}), scratch
}

// testPrints returns the current fingerprint of every test of the world.
func testPrints(t *testing.T, w world) map[string]string {
	t.Helper()
	f, _ := newTestFingerprinter(t, w)
	prints := map[string]string{}
	for name, test := range w.resolve(t, "model-x") {
		got, err := f.Test(test, w.catalog, w.shared)
		if err != nil {
			t.Fatalf("fingerprint of %s: %v", name, err)
		}
		if got == "" {
			t.Fatalf("fingerprint of %s is empty", name)
		}
		prints[name] = got
	}
	return prints
}

// orchestratorPrint returns the current fingerprint of the orchestrator.
func orchestratorPrint(t *testing.T, w world, harnessID string) string {
	t.Helper()
	f, _ := newTestFingerprinter(t, w)
	tests := w.resolve(t, "model-x")
	prints, err := f.Agents(context.Background(), harnessID, w.catalog,
		[]preflight.ResolvedTest{tests["alpha"], tests["beta"]})
	if err != nil {
		t.Fatalf("agent fingerprints: %v", err)
	}
	if prints["orchestrator"] == "" {
		t.Fatalf("agent fingerprints %v have none for the orchestrator", prints)
	}
	return prints["orchestrator"]
}
