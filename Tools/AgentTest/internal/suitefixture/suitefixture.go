// Package suitefixture writes small test suites into a temporary directory, for
// tests that need a suite whose definitions differ only in their workflow
// selection. Faulty definitions are generated here rather than checked in,
// because every checked-in definition must be a valid one.
package suitefixture

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Declared and Missing are the two states of subject.workflows a generated
// definition is usually written with.
const (
	Declared = "  workflows: []\n"
	Missing  = ""
)

// Definition describes one generated test definition. WorkflowsLine is the
// YAML line placed in the subject block; Missing leaves the field out.
type Definition struct {
	Name          string
	WorkflowsLine string
}

// Write creates a suite listing the given definitions, in order, and returns
// the suite file's path. Apart from WorkflowsLine every definition is valid.
// The file of a definition is DefinitionFile(Name).
func Write(t *testing.T, suiteID string, definitions ...Definition) string {
	t.Helper()
	root := t.TempDir()

	var suite strings.Builder
	fmt.Fprintf(&suite, "schema_version: 1\nid: %s\ntests:\n", suiteID)
	for i, d := range definitions {
		fmt.Fprintf(&suite, "  - path: %s\n", DefinitionFile(d.Name))
		writeFile(t, root, DefinitionFile(d.Name), DefinitionYAML(d, i+1))
		writeFile(t, root, d.Name+".stubs.json", EmptyRegistry(d.Name))
	}
	suitePath := filepath.Join(root, suiteID+".suite.yaml")
	writeFile(t, root, suiteID+".suite.yaml", suite.String())
	return suitePath
}

// DefinitionFile returns the file name of the definition with the given name.
func DefinitionFile(name string) string {
	return name + ".test.yaml"
}

// DefinitionYAML returns the content of a definition on the catalogue path
// (no stub_agents), whose stub registry is named after it.
func DefinitionYAML(d Definition, id int) string {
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
%s  infrastructure_agents: []
stub_registry: %s.stubs.json
`, d.Name, id, d.WorkflowsLine, d.Name)
}

// EmptyRegistry returns a stub registry with no stubs for the given test.
func EmptyRegistry(testID string) string {
	return fmt.Sprintf(`{"schema_version": 1, "test_id": %q, "on_unmatched": "halt", "stubs": []}`, testID)
}

func writeFile(t *testing.T, root, rel, content string) {
	t.Helper()
	full := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		t.Fatalf("creating directory for %q: %v", rel, err)
	}
	if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
		t.Fatalf("writing %q: %v", rel, err)
	}
}
