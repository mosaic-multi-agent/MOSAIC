package main

// The wired saved-suite service can run a suite, not only read saved ones. No
// harness is launched: the harness executable cannot be found, so every launch
// fails and the suite ends blocked.

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"mosaic-agent-test/internal/agentdeploy"
	"mosaic-agent-test/internal/domain"
	"mosaic-agent-test/internal/preflight"
	"mosaic-agent-test/internal/savedsuite"
	"mosaic-agent-test/internal/suite"
	"mosaic-agent-test/internal/suitesession"
)

// MockDeployTool stands in for the deployment tool: every call writes the
// subject agent into the requested workspace. Its answer can be read as the
// result of a render and of a deployment.
func MockDeployTool(_ context.Context, _ string, args []string) ([]byte, []byte, int, error) {
	at := slices.Index(args, "--workspace")
	if at < 0 || at+1 >= len(args) {
		return nil, []byte("no workspace"), 1, nil
	}
	path := filepath.Join(args[at+1], ".claude", "agents", "standin-subject.md")
	if !slices.Contains(args, "--dry-run") {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return nil, nil, 1, err
		}
		if err := os.WriteFile(path, []byte("---\nname: standin-subject\nmodel: test-model\n---\n# agent\n"), 0o644); err != nil {
			return nil, nil, 1, err
		}
	}
	stdout, err := json.Marshal(map[string]any{
		"destinationPath": path, "sourceVersion": "1.0", "agentKey": "standin-subject",
		"Actions": []map[string]any{{
			"Ref":        map[string]string{"Kind": "agent", "Key": "standin-subject"},
			"TargetPath": path, "SourceVersion": "1.0",
		}},
	})
	return stdout, nil, 0, err
}

// writeRunnableSuite writes a suite with one subagent test and returns its path.
func writeRunnableSuite(t *testing.T) string {
	t.Helper()
	files := map[string]string{
		"main.suite.yaml": `schema_version: 1
id: main
description: One test.
defaults:
  timeout: 30s
  turn_limit: 5
  repetitions: 1
  pass_rate: 1.0
tests:
  - path: greet.test.yaml
`,
		"greet.test.yaml": `schema_version: 1
name: greet
id: 1
version: 1
changelog:
  - version: 1
    date: "2026-01-01"
    changes: "Initial."
description: The subject dispatches one collaborator.
layer: subagent
subject:
  identity: standin-subject
  agent: standin-subject
  workflows: []
  infrastructure_agents: []
  opening_message: Greet the collaborator and finish.
  allowed_tools: [Task]
stub_registry: greet.stubs.json
assertions:
  invocation_sequence:
    exact: true
    steps:
      - { tool: dispatch, agent: greeter }
`,
		"greet.stubs.json": `{
  "schema_version": 1,
  "test_id": "greet",
  "on_unmatched": "halt",
  "stubs": [
    { "match": { "tool": "dispatch", "agent": "greeter", "invocation": 1 },
      "response": { "agent_instance_id": "greeter#1", "status_code": "SUCCESS", "status_message": "Greeted." } }
  ]
}`,
		"greeter.md": "# greeter\n",
	}
	dir := t.TempDir()
	for name, content := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return filepath.Join(dir, "main.suite.yaml")
}

// writeSubjectCatalogue writes a catalogue holding only the subject agent.
func writeSubjectCatalogue(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "Subagents", "T", "standin-subject.md")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	const agent = "---\nname: standin-subject\nversion: 1.0.0\nrecommended_tier: " + domain.TierTestSubject + "\n---\nStand-in.\n"
	if err := os.WriteFile(path, []byte(agent), 0o644); err != nil {
		t.Fatal(err)
	}
	return dir
}

// newTestRunnableDeps builds the real wiring with a stand-in deployment tool,
// whose calls are answered by deploy, and the cost tool at costToolPath.
func newTestRunnableDeps(t *testing.T, savedFolder, costToolPath string, deploy agentdeploy.CommandRunner) Deps {
	t.Helper()
	// The tool's own stand-in logger bundle.
	loggerBundle, err := filepath.Abs("../../testdata/claudecode/fixture-bundle")
	if err != nil {
		t.Fatal(err)
	}
	d, err := buildDeps(WiringConfig{
		HarnessID:         "claude-code",
		FixtureRoot:       t.TempDir(),
		WorkspaceRoot:     t.TempDir(),
		SelfPath:          "C:/bin/mosaic-agent-test.exe",
		LoggerBundleDir:   loggerBundle,
		CostToolPath:      costToolPath,
		CostTimeout:       30 * time.Second,
		DeployToolPath:    writeStandinDeployTool(t),
		DeployInvoke:      deploy,
		Diag:              new(discardWriter),
		CatalogFolder:     writeSubjectCatalogue(t),
		DeployScratchRoot: t.TempDir(),
		SavedSuitesFolder: savedFolder,
	})
	if err != nil {
		t.Fatalf("buildDeps: %v", err)
	}
	if d.Sessions == nil {
		t.Fatal("buildDeps returned no saved-suite service")
	}
	return d
}

// newTestRunnableInput is the preflight input of a valid suite.
func newTestRunnableInput(t *testing.T, d Deps) preflight.Input {
	t.Helper()
	return preflight.Input{SuitePath: writeRunnableSuite(t), HarnessID: d.HarnessID, FixtureRoot: d.FixtureRoot,
		Overrides: preflight.Overrides{SubjectModel: "test-model"}}
}

// A missing prerequisite is reported before anything runs.
func TestSessionsPreflight_ReportsAMissingCostToolForAValidSuite(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "does-not-exist", "mosaic-log-analyzer.exe")
	d := newTestRunnableDeps(t, t.TempDir(), missing, MockDeployTool)

	_, diagnostics, err := d.Sessions.Preflight(newTestRunnableInput(t, d))

	if err != nil {
		t.Fatalf("Preflight: %v", err)
	}
	for _, diag := range diagnostics.Diagnostics {
		if diag.Severity == "error" && strings.Contains(diag.Message, missing) {
			return
		}
	}
	t.Errorf("no error diagnostic names the missing cost tool %q; diagnostics = %+v", missing, diagnostics.Diagnostics)
}

func TestBuildDeps_SessionsSaveAndRunASuite(t *testing.T) {
	folder := t.TempDir()
	d := newTestRunnableDeps(t, folder, writeStandinCostTool(t), MockDeployTool)
	// No harness executable can be found from here on.
	t.Setenv("PATH", t.TempDir())
	in := newTestRunnableInput(t, d)
	plan, diagnostics, err := d.Sessions.Preflight(in)
	if err != nil || diagnostics.HasErrors() {
		t.Fatalf("Preflight: %v, %+v", err, diagnostics.Diagnostics)
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()

	queue, err := d.Sessions.Start(ctx, []suitesession.NewSuite{{
		Input:         in,
		Plan:          plan,
		WorkspaceRoot: d.WorkspaceRoot,
		Retention:     domain.RetainNever,
		Block:         domain.BlockSettings{FailedLaunches: 1, Tries: 1, LongestWait: time.Millisecond},
	}})
	if err != nil {
		t.Fatalf("Start: %v", err)
	}
	defer queue.Close()

	list, err := savedsuite.NewStore(folder).List()
	if err != nil || len(list) != 1 {
		t.Fatalf("saved suites in the configured folder = %+v, %v; want one", list, err)
	}

	outcome, ok := queue.Next(ctx, suitesession.RunOptions{Progress: fakeProgressSink{}})

	if !ok {
		t.Fatal("Next ran no suite")
	}
	if outcome.End.Reason != suite.EndBlocked {
		t.Errorf("end = %q (%q, %v), want %q", outcome.End.Reason, outcome.End.Message, outcome.End.Err, suite.EndBlocked)
	}
}
