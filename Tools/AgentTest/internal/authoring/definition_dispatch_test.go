package authoring_test

// Tests for task_messages entries that name their dispatch by agent and
// artifact instead of by position.

import (
	"reflect"
	"strings"
	"testing"

	"mosaic-agent-test/internal/authoring"
	"mosaic-agent-test/internal/domain"
)

const dispatchDefinitionHead = `
schema_version: 1
name: found-dispatch
id: 1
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
stub_registry: found.stubs.json
assertions:
  task_messages:
`

func parseTaskMessages(entries string) (domain.TestDefinition, authoring.Report) {
	return authoring.ParseTestDefinition(authoring.Source{
		Path: "found.test.yaml",
		Data: []byte(dispatchDefinitionHead + entries),
	})
}

func TestParseTestDefinition_DispatchSelector_IsParsed(t *testing.T) {
	def, report := parseTaskMessages(`
    - dispatch:
        agent: planner
        output_artifact:
          - "Orchestration-{run_id}/Billing/Plan.md"
          - "Billing/Plan.md"
        match: 2
      human_in_the_loop: false
    - dispatch: { tool: Task, agent: reviewer, input_artifact: "Plan.md" }
      required_input_artifacts: ["Plan.md"]
`)

	if report.HasErrors() {
		t.Fatalf("unexpected errors: %v", report.Diagnostics)
	}
	got := def.Assertions.TaskMessages
	if len(got) != 2 || got[0].Dispatch == nil || got[1].Dispatch == nil {
		t.Fatalf("TaskMessages = %+v, want two entries with a selector", got)
	}
	want := []domain.DispatchSelector{
		{
			Identity: domain.CollaboratorIdentity{ToolName: "dispatch", AgentIdentity: "planner"},
			Artifact: domain.ArtifactRef{
				Direction: domain.ArtifactOutput,
				Spellings: []string{"Orchestration-{run_id}/Billing/Plan.md", "Billing/Plan.md"},
			},
			Match: 2,
		},
		{
			Identity: domain.CollaboratorIdentity{ToolName: "Task", AgentIdentity: "reviewer"},
			Artifact: domain.ArtifactRef{Direction: domain.ArtifactInput, Spellings: []string{"Plan.md"}},
		},
	}
	for i := range want {
		if !reflect.DeepEqual(*got[i].Dispatch, want[i]) {
			t.Errorf("entry %d: Dispatch = %+v, want %+v", i, *got[i].Dispatch, want[i])
		}
		if got[i].At != 0 || got[i].Identity != nil {
			t.Errorf("entry %d: At = %d, Identity = %v, want 0 and nil", i, got[i].At, got[i].Identity)
		}
	}
	if got[0].HumanInTheLoop == nil || *got[0].HumanInTheLoop {
		t.Errorf("HumanInTheLoop = %v, want false", got[0].HumanInTheLoop)
	}
}

func TestParseTestDefinition_DispatchReference_Rejections(t *testing.T) {
	cases := []struct {
		name, entry, code string
	}{
		{"neither position nor selector",
			`    - human_in_the_loop: false`, "missing-dispatch-reference"},
		{"selector and position",
			"    - at: 1\n      dispatch: { agent: planner, output_artifact: a.md }", "conflicting-dispatch-reference"},
		{"selector and identity",
			"    - identity: { tool: dispatch, agent: planner }\n      dispatch: { agent: planner, output_artifact: a.md }",
			"conflicting-dispatch-reference"},
		{"selector without agent",
			`    - dispatch: { output_artifact: a.md }`, "missing-required-field"},
		{"selector without artifact",
			`    - dispatch: { agent: planner }`, "missing-required-field"},
		{"both artifact keys",
			`    - dispatch: { agent: planner, input_artifact: a.md, output_artifact: b.md }`, "malformed-field"},
		{"empty spelling",
			`    - dispatch: { agent: planner, output_artifact: "" }`, "malformed-field"},
		{"empty spelling in a list",
			`    - dispatch: { agent: planner, output_artifact: ["a.md", ""] }`, "malformed-field"},
		{"empty list",
			`    - dispatch: { agent: planner, output_artifact: [] }`, "malformed-field"},
		{"match below 1",
			`    - dispatch: { agent: planner, output_artifact: a.md, match: 0 }`, "malformed-field"},
		{"position below 1",
			`    - at: 0`, "malformed-field"},
		{"unknown selector key",
			`    - dispatch: { agent: planner, output_artifact: a.md, nth: 2 }`, "unknown-field"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, report := parseTaskMessages(c.entry + "\n")

			for _, d := range report.Diagnostics {
				if d.Code != c.code {
					continue
				}
				if !strings.HasPrefix(d.Pointer, "assertions.task_messages[0]") || d.Message == "" {
					t.Errorf("Pointer = %q, Message = %q, want the entry pointed at and a message", d.Pointer, d.Message)
				}
				return
			}
			t.Errorf("no %q diagnostic, got: %v", c.code, report.Diagnostics)
		})
	}
}
