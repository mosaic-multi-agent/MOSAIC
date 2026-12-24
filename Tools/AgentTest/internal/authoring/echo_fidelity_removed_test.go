package authoring_test

// Tests for the removal of the echo_fidelity setting. Every harness delivers
// stub replies directly, so there is no echo to check. A file that still sets
// the key is rejected with its own diagnostic, which tells the author that the
// line can be deleted.

import (
	"strings"
	"testing"

	"mosaic-agent-test/internal/authoring"
)

const removedEchoCode = "removed-key-echo-fidelity"

func assertEchoFidelityRejected(t *testing.T, report authoring.Report, pointer string) {
	t.Helper()

	if !report.HasErrors() {
		t.Fatal("expected a document setting echo_fidelity to be rejected")
	}
	d, ok := diagnosticWithCode(report, removedEchoCode)
	if !ok {
		t.Fatalf("expected a diagnostic with code %q, got: %v", removedEchoCode, report.Diagnostics)
	}
	if d.Pointer != pointer {
		t.Errorf("Pointer = %q, want %q", d.Pointer, pointer)
	}
	if !strings.Contains(strings.ToLower(d.Message), "delete") {
		t.Errorf("Message = %q; want it to say that the setting can be deleted", d.Message)
	}
	if hasDiagnosticCode(report, "unknown-field") {
		t.Errorf("the removed key must not also be reported as unknown-field: %v", report.Diagnostics)
	}
}

// A key with no value still sets the key, so the null spellings are rejected.
func TestParseSuite_EchoFidelityInDefaults_RejectedAsRemoved(t *testing.T) {
	for _, value := range []string{"advisory", "required", "typo-value", "", "~"} {
		t.Run("value="+value, func(t *testing.T) {
			src := authoring.Source{Path: "s.suite.yaml", Data: []byte(`
schema_version: 1
id: s
defaults:
  echo_fidelity: ` + value + `
tests:
  - path: tests/a.test.yaml
`)}

			_, report := authoring.ParseSuite(src)

			assertEchoFidelityRejected(t, report, "defaults.echo_fidelity")
		})
	}
}

func TestParseSuite_EchoFidelityOnEntry_RejectedAsRemoved(t *testing.T) {
	for _, value := range []string{"required", "", "~"} {
		t.Run("value="+value, func(t *testing.T) {
			src := authoring.Source{Path: "s.suite.yaml", Data: []byte(`
schema_version: 1
id: s
tests:
  - path: tests/a.test.yaml
  - path: tests/b.test.yaml
    echo_fidelity: ` + value + `
`)}

			_, report := authoring.ParseSuite(src)

			assertEchoFidelityRejected(t, report, "tests[1].echo_fidelity")
		})
	}
}

func TestParseTestDefinition_EchoFidelity_RejectedAsRemoved(t *testing.T) {
	for _, value := range []string{"advisory", "required", "", "~"} {
		t.Run("value="+value, func(t *testing.T) {
			src := authoring.Source{Path: "d.test.yaml", Data: []byte(`
schema_version: 1
name: d
id: 1
version: 1
changelog:
  - version: 1
    date: "2026-01-01"
    changes: "Initial."
layer: subagent
echo_fidelity: ` + value + `
subject:
  identity: researcher
  agent: researcher
  workflows: []
  infrastructure_agents: []
`)}

			_, report := authoring.ParseTestDefinition(src)

			assertEchoFidelityRejected(t, report, "echo_fidelity")
		})
	}
}
