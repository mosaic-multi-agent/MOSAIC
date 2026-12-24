package preflight_test

// Pre-run checks of dispatch_order assertions.

import (
	"path/filepath"
	"strings"
	"testing"

	"mosaic-agent-test/internal/authoring"
	"mosaic-agent-test/internal/preflight"
)

// planAssertions validates a suite whose one test has the given text appended
// to its assertions.
func planAssertions(t *testing.T, assertions string) (preflight.Plan, authoring.Report) {
	t.Helper()
	root := writeTree(t, map[string]string{
		"s.suite.yaml":          validSuite,
		"happy-path.test.yaml":  validDefinition + assertions,
		"happy-path.stubs.json": validRegistry,
		"agents/researcher.md":  "# stub researcher placeholder",
	})
	return preflight.Validate(preflight.Input{
		SuitePath:   filepath.Join(root, "s.suite.yaml"),
		FixtureRoot: filepath.Join(root, "fixtures"),
		HarnessID:   "claude-code",
		Overrides:   selectedModels(),
	})
}

const knownOrder = `  dispatch_order:
    - dispatch: { tool: Task, agent: researcher, input_artifact: "Orchestration-{run_id}/Plan.md" }
      after: { tool: Task, agent: researcher, output_artifact: "Orchestration-{run_id}/Plan.md" }
`

func TestValidate_DispatchOrder_PassesWithAndWithoutInvocationSequence(t *testing.T) {
	cases := map[string]string{
		"without invocation_sequence": knownOrder,
		"with invocation_sequence": knownOrder + `  invocation_sequence:
    exact: false
    steps:
      - { tool: Task, agent: researcher }
`,
	}
	for name, assertions := range cases {
		t.Run(name, func(t *testing.T) {
			plan, report := planAssertions(t, assertions)

			if report.HasErrors() {
				t.Fatalf("expected no errors, got: %v", report.Diagnostics)
			}
			if len(plan.Tests) != 1 || len(plan.Tests[0].Definition.Assertions.DispatchOrder) != 1 {
				t.Fatalf("Tests = %+v, want one test with one order entry", plan.Tests)
			}
		})
	}
}

func TestValidate_DispatchOrderAgentWithoutStub_ReportsUnknownCollaborator(t *testing.T) {
	const known = `{ tool: Task, agent: researcher, output_artifact: a.md }`
	const ghost = `{ tool: Task, agent: ghost, output_artifact: a.md }`
	cases := []struct {
		side, dispatch, after string
	}{
		{"dispatch", ghost, known},
		{"after", known, ghost},
	}
	for _, c := range cases {
		t.Run(c.side, func(t *testing.T) {
			_, report := planAssertions(t,
				"  dispatch_order:\n    - dispatch: "+c.dispatch+"\n      after: "+c.after+"\n")

			for _, d := range report.Diagnostics {
				if d.Code == "unknown-collaborator" &&
					strings.HasPrefix(d.Pointer, "assertions.dispatch_order[0]."+c.side) {
					return
				}
			}
			t.Errorf("no unknown-collaborator diagnostic for %q, got: %v", c.side, report.Diagnostics)
		})
	}
}

func TestValidate_IncompleteDispatchOrder_ReportsError(t *testing.T) {
	_, report := planAssertions(t,
		"  dispatch_order:\n    - dispatch: { tool: Task, agent: researcher, output_artifact: a.md }\n")

	if !hasDiagnosticCode(report, "missing-required-field") {
		t.Errorf("no missing-required-field diagnostic, got: %v", report.Diagnostics)
	}
}
