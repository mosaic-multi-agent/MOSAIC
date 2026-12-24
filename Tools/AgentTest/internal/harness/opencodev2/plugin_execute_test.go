package opencodev2_test

// The execute tool runs a program that can call the host's API, including the
// part that starts sessions. That route is closed; every other program runs as
// it would without the plugin.

import (
	"reflect"
	"testing"
)

// code runs one program through the execute tool from the parent session.
func code(label, id, program string) pluginStep {
	return pluginStep{Kind: "code", Label: label, ID: id, SessionID: "ses_p", Input: obj{"code": program}}
}

func TestPluginRuns_ProgramThatUsesSessionsIsRefused(t *testing.T) {
	t.Parallel()
	for name, program := range map[string]string{
		"create":       `await tools.opencode.session.create({ agent: "worker" })`,
		"prompt":       `return await tools.opencode.session.prompt({ sessionID: "ses_x", text: "go" })`,
		"held in name": "const s = tools.opencode.session\nawait s.create({})",
		"among others": "await tools.opencode.models.list()\nawait tools.opencode.session.create({})",
		// The same reference in other ordinary spellings.
		"broken over lines":  "await tools.opencode\n  .session\n  .create({})",
		"bracket on session": `await tools.opencode["session"].create({})`,
		"bracket on host":    `await tools["opencode"].session.create({})`,
		"optional chaining":  `await tools.opencode?.session.create({})`,
		"destructured":       "const { session } = tools.opencode\nawait session.create({})",
		"aliased host":       "const oc = tools.opencode\nawait oc.session.create({})",
		// The host taken out of the tools first.
		"destructured host": "const { opencode } = tools\nawait opencode.session.create({})",
		"aliased tools":     "const t = tools\nawait t.opencode.session.create({})",
	} {
		program := program
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			out := runPlugin(t, accepting(code("c", "call_1", program)))

			assertFailed(t, out, "c", "Permission denied: subagent")
			if len(out.ExecuteToolRuns) != 0 {
				t.Errorf("the program ran: %v", out.ExecuteToolRuns)
			}
			// An ordinary refusal is not an infrastructure fault.
			if faults := harnessFaults(t, out); len(faults) != 0 {
				t.Errorf("harness faults = %v, want none", faults)
			}
		})
	}
}

func TestPluginRuns_OtherProgramsRunUnchanged(t *testing.T) {
	t.Parallel()
	const program = "const found = await tools.opencode.models.list()\nreturn found.length // one session is enough"

	out := runPlugin(t, accepting(code("c", "call_1", program)))

	ex, ran := out.Executions["c"]
	if !ran || ex.Threw != nil {
		t.Fatalf("an ordinary program did not run: %+v", ex)
	}
	if want := []obj{{"code": program}}; !reflect.DeepEqual(out.ExecuteToolRuns, want) {
		t.Errorf("programs run = %v, want %v", out.ExecuteToolRuns, want)
	}
	if want := (obj{"output": "ran", "content": "ran"}); !reflect.DeepEqual(ex.Result, want) {
		t.Errorf("result = %v, want the tool's own %v", ex.Result, want)
	}
	if !reflect.DeepEqual(out.ExecuteDefinitionAfter, out.ExecuteDefinitionBefore) {
		t.Errorf("execute tool definition = %v, want %v", out.ExecuteDefinitionAfter, out.ExecuteDefinitionBefore)
	}
}

func TestPluginRuns_ExecuteInputWithoutProgramTextRunsUnchanged(t *testing.T) {
	t.Parallel()
	for name, input := range map[string]obj{
		"no code":         {"note": "nothing to run"},
		"code not a text": {"code": true},
	} {
		input := input
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			step := pluginStep{Kind: "code", Label: "c", ID: "call_1", SessionID: "ses_p", Input: input}

			out := runPlugin(t, accepting(step))

			if ex, ran := out.Executions["c"]; !ran || ex.Threw != nil {
				t.Fatalf("the call did not run: %+v", ex)
			}
			if want := []obj{input}; !reflect.DeepEqual(out.ExecuteToolRuns, want) {
				t.Errorf("inputs run = %v, want %v", out.ExecuteToolRuns, want)
			}
		})
	}
}
