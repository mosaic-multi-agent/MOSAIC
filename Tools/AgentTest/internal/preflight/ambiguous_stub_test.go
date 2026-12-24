package preflight_test

// Stubs that cannot be told apart from the file alone are reported before the
// run.

import (
	"path/filepath"
	"strings"
	"testing"

	"mosaic-agent-test/internal/authoring"
	"mosaic-agent-test/internal/preflight"
	"mosaic-agent-test/internal/stubmatch"
)

// validateStubMatches validates a suite whose registry has one stub per match.
func validateStubMatches(t *testing.T, matches ...string) (preflight.Plan, authoring.Report) {
	t.Helper()
	var stubs []string
	for _, match := range matches {
		stubs = append(stubs, `{"match":{"tool":"Task",`+match+`},"response":{"status_code":"SUCCESS"}}`)
	}
	root := writeTree(t, map[string]string{
		"s.suite.yaml":         validSuite,
		"happy-path.test.yaml": validDefinition,
		"happy-path.stubs.json": `{"schema_version":1,"test_id":"happy-path","on_unmatched":"halt","stubs":[` +
			strings.Join(stubs, ",") + `]}`,
		"agents/researcher.md": "# stub researcher placeholder",
	})
	return preflight.Validate(preflight.Input{
		SuitePath:   filepath.Join(root, "s.suite.yaml"),
		FixtureRoot: filepath.Join(root, "fixtures"),
		HarnessID:   "claude-code",
		Overrides:   selectedModels(),
	})
}

func TestValidate_IndistinguishableArtifactStubs_ReportAmbiguousStubNamingBoth(t *testing.T) {
	plan, report := validateStubMatches(t,
		`"agent":"researcher","invocation":1,"output_artifact":["a.md","shared.md"]`,
		`"agent":"researcher","invocation":1,"output_artifact":["shared.md","b.md"]`,
	)

	found, ok := findDiagnosticByCode(report, "ambiguous-stub")
	if !ok {
		t.Fatalf("no ambiguous-stub diagnostic, got: %v", report.Diagnostics)
	}
	if found.Severity != authoring.SeverityError {
		t.Errorf("severity = %v, want error", found.Severity)
	}
	if len(plan.Tests) != 1 || len(plan.Tests[0].Registry.Stubs) != 2 {
		t.Fatalf("plan = %+v, want the two stubs", plan)
	}
	for _, stub := range plan.Tests[0].Registry.Stubs {
		if label := stubmatch.Label(stub); !strings.Contains(found.Message, label) {
			t.Errorf("message %q does not name %q", found.Message, label)
		}
	}
}

// These are regression guards: nothing here can be told apart only at run time.
func TestValidate_DistinguishableStubs_ReportNoAmbiguity(t *testing.T) {
	const first = `"agent":"researcher","invocation":1,"output_artifact":"a.md"`
	cases := map[string]string{
		"another call number": `"agent":"researcher","invocation":2,"output_artifact":"a.md"`,
		"another direction":   `"agent":"researcher","invocation":1,"input_artifact":"a.md"`,
		"another artifact":    `"agent":"researcher","invocation":1,"output_artifact":"b.md"`,
		"another agent":       `"agent":"writer","invocation":1,"output_artifact":"a.md"`,
		"a general stub":      `"agent":"researcher","invocation":1`,
	}

	for name, second := range cases {
		t.Run(name, func(t *testing.T) {
			_, report := validateStubMatches(t, first, second)

			if d, ok := findDiagnosticByCode(report, "ambiguous-stub"); ok {
				t.Errorf("unexpected diagnostic: %+v", d)
			}
		})
	}
}

func TestValidate_MisspelledArtifactKeyInAStub_IsAnError(t *testing.T) {
	_, report := validateStubMatches(t, `"agent":"researcher","invocation":1,"output_artefact":"a.md"`)

	if _, ok := findDiagnosticByCode(report, "unknown-field"); !ok || !report.HasErrors() {
		t.Errorf("want an unknown-field error, got: %v", report.Diagnostics)
	}
}
