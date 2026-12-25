package claudecode_test

// What the generated mod leaves behind when the harness ends a call that is
// waiting for a held reply: the fault file is marked, so that the tool can tell
// this abort from a failure of its own release call.
//
// The field name is written literally: it is what the plugin, which is not Go
// code, puts on disk.

import (
	"encoding/json"
	"os"
	"testing"
)

const gaveUpField = "gave_up_waiting"

// rawFaultsByToken returns the fault files of a run, as written, by token.
func rawFaultsByToken(t *testing.T, controlDir string) map[string]map[string]any {
	t.Helper()
	faults := map[string]map[string]any{}
	for _, f := range harnessFaultFiles(t, controlDir) {
		data, err := os.ReadFile(f)
		if err != nil {
			t.Fatalf("reading fault file: %v", err)
		}
		var fault map[string]any
		if err := json.Unmarshal(data, &fault); err != nil {
			t.Fatalf("fault file %s is not JSON: %v", f, err)
		}
		token, _ := fault["token"].(string)
		faults[token] = fault
	}
	return faults
}

func requireGaveUp(t *testing.T, out modOutcome, token string) {
	t.Helper()
	fault := rawFaultsByToken(t, out.ControlDir)[token]
	if fault[gaveUpField] != true {
		t.Errorf("fault of %s = %v, want %s true", token, fault, gaveUpField)
	}
}

func requireNotGaveUp(t *testing.T, out modOutcome, token string) {
	t.Helper()
	fault := rawFaultsByToken(t, out.ControlDir)[token]
	if _, present := fault[gaveUpField]; present {
		t.Errorf("fault of %s = %v, want no %s field", token, fault, gaveUpField)
	}
}

// twoRequestSteps runs the first request of one dispatch and a further one.
func twoRequestSteps(overrunAfterMs int) []modStep {
	return []modStep{
		{Kind: "spawn", ToolUseID: "toolu_A", AgentID: "agent-a", AgentType: "Worker"},
		{Kind: "turn", Name: "toolu_A", AgentID: "agent-a", OverrunAfter: overrunAfterMs},
		{Kind: "await", Name: "toolu_A"},
		{Kind: "turn", Name: "again", AgentID: "agent-a", Index: 1},
		{Kind: "await", Name: "again"},
	}
}

// requireAbortedWait asserts that no request reached the model and that the
// fault names the dispatch and says the harness gave up.
func requireAbortedWait(t *testing.T, out modOutcome) {
	t.Helper()
	requireRefusal(t, out, "toolu_A")
	requireNeutralAnswerWithoutModel(t, out, "again")
	requireGaveUp(t, out, "toolu_A")
}

// The error the harness raises on an abort is not known, so none of its wording
// may matter.
func TestMod_ReleaseCallRejectedWhileWaiting_MarksThatTheHarnessGaveUp(t *testing.T) {
	cases := []struct {
		name  string
		abort abortCall
	}{
		{"abort error after one wait", abortCall{OnCall: 2, Name: "AbortError", Message: "The operation was aborted"}},
		{"cancellation after two waits", abortCall{OnCall: 3, Message: "process.run: cancelled by the host"}},
		{"stalled subagent", abortCall{OnCall: 2, Message: "agent stalled: no progress for 600s"}},
		{"error without a message", abortCall{OnCall: 2}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			c.abort.ToolUseID = "toolu_A"

			out := runMod(t, modRun{
				Scripts: map[string]dispatchScript{"toolu_A": {Gate: true, Reply: "never"}},
				Scenario: modScenario{
					AbortCalls: []abortCall{c.abort}, Steps: twoRequestSteps(0),
				},
			})

			requireAbortedWait(t, out)
		})
	}
}

func TestMod_HookEndedWhileWaiting_MarksThatTheHarnessGaveUp(t *testing.T) {
	out := runMod(t, modRun{
		Scripts:  map[string]dispatchScript{"toolu_A": {Gate: true, Reply: "never"}},
		Scenario: modScenario{Steps: twoRequestSteps(4000)},
	})

	requireAbortedWait(t, out)
}

func TestMod_FailuresThatAreNoAbortedWait_AreNotMarked(t *testing.T) {
	text := func(s string) *string { return &s }
	cases := []struct {
		name      string
		script    dispatchScript
		abort     []abortCall
		callLimit int
		overrun   int
	}{
		{name: "rejected before any wait", script: dispatchScript{Gate: true},
			abort: []abortCall{{ToolUseID: "toolu_A", OnCall: 1, Message: "The operation was aborted"}}},
		{name: "hook ended before any wait", script: dispatchScript{SleepMs: 30000}, overrun: 1000},
		{name: "release call fails after a wait", script: dispatchScript{Waits: 1, Exit: 1, Stderr: "diagnostic-detail"}},
		{name: "release is refused after a wait", script: dispatchScript{Waits: 1, Stdout: text(`{"decision":"refuse","reason":"no"}`)}},
		{name: "unknown decision after a wait", script: dispatchScript{Waits: 1, Stdout: text(`{"decision":"maybe"}`)}},
		{name: "unreadable answer after a wait", script: dispatchScript{Waits: 1, Stdout: text("diagnostic-detail {")}},
		{name: "release call exceeds its own time limit after a wait",
			script: dispatchScript{Waits: 1, SleepMs: 30000}, callLimit: 3000},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			out := runMod(t, modRun{
				Scripts:     map[string]dispatchScript{"toolu_A": c.script},
				CallLimitMs: c.callLimit,
				Scenario:    modScenario{AbortCalls: c.abort, Steps: twoRequestSteps(c.overrun)},
			})

			requireRefusal(t, out, "toolu_A")
			requireNotGaveUp(t, out, "toolu_A")
		})
	}
}

// The wait of one dispatch says nothing about another one.
func TestMod_OnlyTheDispatchThatWasWaitingIsMarked(t *testing.T) {
	steps := append(dispatchSteps("toolu_A", "agent-a", "Worker"),
		modStep{Kind: "waitCalls", ToolUseID: "toolu_A", Count: 2})
	steps = append(steps, dispatchSteps("toolu_B", "agent-b", "Worker")...)
	steps = append(steps,
		modStep{Kind: "await", Name: "toolu_B"},
		modStep{Kind: "await", Name: "toolu_A"})

	out := runMod(t, modRun{
		Scripts: map[string]dispatchScript{
			"toolu_A": {Gate: true, Reply: "never"},
			"toolu_B": {Gate: true, Reply: "never"},
		},
		Scenario: modScenario{Steps: steps, AbortCalls: []abortCall{
			{ToolUseID: "toolu_A", OnCall: 8, Message: "The operation was aborted"},
			{ToolUseID: "toolu_B", OnCall: 1, Message: "The operation was aborted"},
		}},
	})

	requireGaveUp(t, out, "toolu_A")
	requireNotGaveUp(t, out, "toolu_B")
}
