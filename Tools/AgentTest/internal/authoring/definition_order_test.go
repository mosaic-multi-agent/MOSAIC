package authoring_test

// Tests for reading dispatch_order assertions from a test definition.

import (
	"reflect"
	"strings"
	"testing"

	"mosaic-agent-test/internal/authoring"
	"mosaic-agent-test/internal/domain"
)

// parseDispatchOrder parses a definition whose only assertion key is
// dispatch_order with the given entries.
func parseDispatchOrder(entries string) (domain.TestDefinition, authoring.Report) {
	head := strings.Replace(dispatchDefinitionHead, "  task_messages:\n", "  dispatch_order:\n", 1)
	return authoring.ParseTestDefinition(authoring.Source{
		Path: "found.test.yaml",
		Data: []byte(head + entries),
	})
}

func TestParseTestDefinition_DispatchOrder_IsParsed(t *testing.T) {
	def, report := parseDispatchOrder(`
    - dispatch: { agent: designer, input_artifact: "Orchestration-{run_id}/Catalog/Plan.md" }
      after:
        tool: Task
        agent: reviewer
        output_artifact: ["Orchestration-{run_id}/Catalog/Review.md", "Catalog/Review.md"]
        match: 2
`)

	if report.HasErrors() {
		t.Fatalf("unexpected errors: %v", report.Diagnostics)
	}
	want := []domain.DispatchOrderAssertion{{
		Dispatch: domain.DispatchSelector{
			Identity: domain.CollaboratorIdentity{ToolName: "dispatch", AgentIdentity: "designer"},
			Artifact: domain.ArtifactRef{
				Direction: domain.ArtifactInput,
				Spellings: []string{"Orchestration-{run_id}/Catalog/Plan.md"},
			},
		},
		After: domain.DispatchSelector{
			Identity: domain.CollaboratorIdentity{ToolName: "Task", AgentIdentity: "reviewer"},
			Artifact: domain.ArtifactRef{
				Direction: domain.ArtifactOutput,
				Spellings: []string{"Orchestration-{run_id}/Catalog/Review.md", "Catalog/Review.md"},
			},
			Match: 2,
		},
	}}
	if got := def.Assertions.DispatchOrder; !reflect.DeepEqual(got, want) {
		t.Errorf("DispatchOrder = %+v, want %+v", got, want)
	}
}

func TestParseTestDefinition_DispatchOrder_AbsentIsNotDeclared(t *testing.T) {
	def, report := parseTaskMessages("    - at: 1\n")

	if report.HasErrors() {
		t.Fatalf("unexpected errors: %v", report.Diagnostics)
	}
	if def.Assertions.DispatchOrder != nil {
		t.Errorf("DispatchOrder = %#v, want nil", def.Assertions.DispatchOrder)
	}
}

func TestParseTestDefinition_DispatchOrder_Rejections(t *testing.T) {
	const good = `{ agent: planner, output_artifact: a.md }`
	entry := func(dispatch, after string) string {
		return "    - dispatch: " + dispatch + "\n      after: " + after
	}
	cases := []struct {
		name, entry, code, pointer string
	}{
		{"no dispatch", "    - after: " + good, "missing-required-field", ""},
		{"no after", "    - dispatch: " + good, "missing-required-field", ""},
		{"unknown entry key", entry(good, good) + "\n      before: " + good, "unknown-field", ""},
		{"A without agent", entry(`{ output_artifact: a.md }`, good), "missing-required-field", ".dispatch"},
		{"B without artifact", entry(good, `{ agent: planner }`), "missing-required-field", ".after"},
		{"B with both artifact keys",
			entry(good, `{ agent: planner, input_artifact: a.md, output_artifact: b.md }`),
			"malformed-field", ".after"},
		{"A with match below 1", entry(`{ agent: planner, output_artifact: a.md, match: 0 }`, good),
			"malformed-field", ".dispatch"},
		{"B with unknown key", entry(good, `{ agent: planner, output_artifact: a.md, nth: 2 }`),
			"unknown-field", ".after"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, report := parseDispatchOrder(c.entry + "\n")

			for _, d := range report.Diagnostics {
				if d.Code == c.code && strings.HasPrefix(d.Pointer, "assertions.dispatch_order[0]"+c.pointer) {
					return
				}
			}
			t.Errorf("no %q diagnostic at assertions.dispatch_order[0]%s, got: %v",
				c.code, c.pointer, report.Diagnostics)
		})
	}
}
