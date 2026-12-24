package preflight_test

// Pre-run checks of task_messages entries that name their dispatch by agent
// and artifact.

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"mosaic-agent-test/internal/authoring"
	"mosaic-agent-test/internal/domain"
	"mosaic-agent-test/internal/preflight"
)

func validateTaskMessages(t *testing.T, entries string) authoring.Report {
	t.Helper()
	_, report := planTaskMessages(t, entries)
	return report
}

// planTaskMessages validates a suite whose one test has the given entries.
func planTaskMessages(t *testing.T, entries string) (preflight.Plan, authoring.Report) {
	t.Helper()
	root := writeTree(t, map[string]string{
		"s.suite.yaml":          validSuite,
		"happy-path.test.yaml":  validDefinition + "  task_messages:\n" + entries,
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

func TestValidate_SelectorAgentWithoutStub_ReportsUnknownCollaborator(t *testing.T) {
	report := validateTaskMessages(t, `
    - dispatch: { tool: Task, agent: ghost, output_artifact: "Orchestration-{run_id}/Plan.md" }
`)

	for _, d := range report.Diagnostics {
		if d.Code == "unknown-collaborator" {
			if !strings.HasPrefix(d.Pointer, "assertions.task_messages[0].dispatch") {
				t.Errorf("Pointer = %q, want the selector pointed at", d.Pointer)
			}
			return
		}
	}
	t.Errorf("no unknown-collaborator diagnostic, got: %v", report.Diagnostics)
}

func TestValidate_SelectorsMixedWithPositions_PassCleanly(t *testing.T) {
	plan, report := planTaskMessages(t, `
    - at: 1
      identity: { tool: Task, agent: researcher }
    - dispatch: { tool: Task, agent: researcher, output_artifact: "Orchestration-{run_id}/Plan.md" }
      required_output_artifacts: ["Orchestration-{run_id}/Plan.md"]
`)

	if report.HasErrors() {
		t.Fatalf("expected no errors, got: %v", report.Diagnostics)
	}
	if len(plan.Tests) != 1 {
		t.Fatalf("got %d tests, want 1", len(plan.Tests))
	}
	entries := plan.Tests[0].Definition.Assertions.TaskMessages
	if len(entries) != 2 {
		t.Fatalf("got %d task_messages entries, want 2: %+v", len(entries), entries)
	}

	byPosition := entries[0]
	if byPosition.At != 1 || byPosition.Identity == nil || byPosition.Dispatch != nil {
		t.Errorf("entry 0 = %+v, want position 1 with identity and no selector", byPosition)
	}

	found := entries[1]
	if found.At != 0 || found.Identity != nil || found.Dispatch == nil {
		t.Fatalf("entry 1 = %+v, want a selector with no position and no identity", found)
	}
	if got := found.Dispatch.Identity.AgentIdentity; got != "researcher" {
		t.Errorf("selector agent = %q, want %q", got, "researcher")
	}
	artifact := found.Dispatch.Artifact
	wantSpellings := []string{"Orchestration-{run_id}/Plan.md"}
	if artifact.Direction != domain.ArtifactOutput || !slices.Equal(artifact.Spellings, wantSpellings) {
		t.Errorf("selector artifact = %+v, want output spelled %v", artifact, wantSpellings)
	}
}

func TestValidate_EntryWithNeitherWayOfNamingADispatch_ReportsError(t *testing.T) {
	report := validateTaskMessages(t, "    - human_in_the_loop: false\n")

	if !hasDiagnosticCode(report, "missing-dispatch-reference") {
		t.Errorf("no missing-dispatch-reference diagnostic, got: %v", report.Diagnostics)
	}
}

func TestValidate_EntryWithBothWaysOfNamingADispatch_ReportsError(t *testing.T) {
	report := validateTaskMessages(t, `
    - at: 1
      dispatch: { tool: Task, agent: researcher, output_artifact: a.md }
`)

	if !hasDiagnosticCode(report, "conflicting-dispatch-reference") {
		t.Errorf("no conflicting-dispatch-reference diagnostic, got: %v", report.Diagnostics)
	}
}
