package main

// The TUI's suite defaults cover every test of a suite, so that no single
// number is shown where the tests differ.

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"mosaic-agent-test/internal/tui"
)

// resolverOfTheTUI returns the resolver the composition root gives the TUI.
func resolverOfTheTUI(t *testing.T) func(string) (tui.SuiteDefaults, error) {
	t.Helper()
	opts, err := tuiOptions(Deps{
		WorkspaceRoot:  "placeholder",
		HarnessFactory: fakeHarnessFactory{},
		HarnessID:      "claude-code",
	}, nil)
	if err != nil {
		t.Fatalf("tuiOptions: %v", err)
	}
	if opts.ResolveSuiteDefaults == nil {
		t.Fatal("tuiOptions wires no ResolveSuiteDefaults")
	}
	return opts.ResolveSuiteDefaults
}

// writeSuiteFile writes a suite file into its own folder. Its test definitions
// do not exist, so only counts the suite file states can be known.
func writeSuiteFile(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "s.suite.yaml")
	if err := os.WriteFile(path, []byte("schema_version: 1\nid: s\n"+content), 0o600); err != nil {
		t.Fatalf("write suite file: %v", err)
	}
	return path
}

func TestTUISuiteDefaults_CoverEveryTestOfTheSuite(t *testing.T) {
	cases := []struct {
		name     string
		suite    string
		min, max int
	}{
		{"one count for all tests", "defaults:\n  repetitions: 5\ntests:\n  - path: a.test.yaml\n  - path: b.test.yaml\n", 5, 5},
		{"a test line states less", "defaults:\n  repetitions: 5\ntests:\n  - path: a.test.yaml\n  - path: b.test.yaml\n    repetitions: 3\n", 3, 5},
		{"counts on the test lines only", "tests:\n  - path: a.test.yaml\n    repetitions: 2\n  - path: b.test.yaml\n    repetitions: 8\n", 2, 8},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			path := writeSuiteFile(t, c.suite)

			got, err := resolverOfTheTUI(t)(path)

			if err != nil {
				t.Fatalf("ResolveSuiteDefaults: %v", err)
			}
			if got.Repetitions == nil {
				t.Fatalf("Repetitions = nil, want %d to %d", c.min, c.max)
			}
			if got.Repetitions.Min != c.min || got.Repetitions.Max != c.max {
				t.Errorf("Repetitions = %d to %d, want %d to %d", got.Repetitions.Min, got.Repetitions.Max, c.min, c.max)
			}
		})
	}
}

// definitionStating renders a valid test definition with further setting lines.
func definitionStating(id int, settings string) string {
	return fmt.Sprintf(`schema_version: 1
name: t%d
id: %d
version: 1
changelog:
  - version: 1
    date: "2026-01-01"
    changes: "Initial version."
layer: orchestrator
subject:
  identity: orchestrator
  agent: orchestrator
  workflows: []
  infrastructure_agents: []
stub_registry: t.stubs.json
stub_agents:
  - identity:
      tool: Task
      agent: researcher
    source: agents/researcher.md
assertions:
  final_state:
    phase: COMPLETED
    last_status: SUCCESS
`, id, id) + settings
}

func TestTUISuiteDefaults_CountsOfReadableDefinitions(t *testing.T) {
	path := writeSuiteFile(t, "tests:\n  - path: a.test.yaml\n  - path: b.test.yaml\n")
	definitions := map[string]string{
		"a.test.yaml": definitionStating(1, "repetitions: 4\n"),
		"b.test.yaml": definitionStating(2, ""),
	}
	for name, content := range definitions {
		if err := os.WriteFile(filepath.Join(filepath.Dir(path), name), []byte(content), 0o600); err != nil {
			t.Fatalf("write definition: %v", err)
		}
	}

	got, err := resolverOfTheTUI(t)(path)

	if err != nil {
		t.Fatalf("ResolveSuiteDefaults: %v", err)
	}
	if got.Repetitions == nil {
		t.Fatal("Repetitions = nil, want 1 to 4")
	}
	if got.Repetitions.Min != 1 || got.Repetitions.Max != 4 {
		t.Errorf("Repetitions = %d to %d, want 1 to 4", got.Repetitions.Min, got.Repetitions.Max)
	}
}

func TestTUISuiteDefaults_SuiteWithoutTestsIsUnknown(t *testing.T) {
	path := writeSuiteFile(t, "tests: []\n")

	got, err := resolverOfTheTUI(t)(path)

	if err != nil {
		t.Fatalf("ResolveSuiteDefaults: %v", err)
	}
	if got.Repetitions != nil {
		t.Errorf("Repetitions = %+v, want nil", *got.Repetitions)
	}
}

func TestTUISuiteDefaults_OneUnknownCountMakesTheSuiteUnknown(t *testing.T) {
	path := writeSuiteFile(t, "tests:\n  - path: a.test.yaml\n    repetitions: 2\n  - path: b.test.yaml\n")

	got, err := resolverOfTheTUI(t)(path)

	if err != nil {
		t.Fatalf("ResolveSuiteDefaults: %v", err)
	}
	if got.Repetitions != nil {
		t.Errorf("Repetitions = %+v, want nil", *got.Repetitions)
	}
}

func TestTUISuiteDefaults_UnreadableSuiteFileIsAnErrorNamingIt(t *testing.T) {
	cases := map[string]string{
		"missing file": filepath.Join(t.TempDir(), "absent.suite.yaml"),
		"broken file":  writeSuiteFile(t, "tests: [unclosed\n"),
	}
	for name, path := range cases {
		t.Run(name, func(t *testing.T) {
			_, err := resolverOfTheTUI(t)(path)

			if err == nil {
				t.Fatal("ResolveSuiteDefaults returned no error")
			}
			if !strings.Contains(err.Error(), filepath.Base(path)) {
				t.Errorf("error %q does not name the file", err)
			}
		})
	}
}
