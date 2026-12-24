package opencodev2_test

// The native agent checks, done by the plugin because the native tool no longer
// runs. They hold whatever the interceptor would answer: here it accepts every
// dispatch, as with a generic response.

import (
	"testing"
)

// assertNumberedThenFailed requires a refused dispatch that reached the
// interceptor to be reported back as failed.
func assertNumberedThenFailed(t *testing.T, out pluginOutcome, id string) {
	t.Helper()
	if len(out.callsForPhase("pre")) == 0 {
		return // refused before it was numbered
	}
	failed := out.callsForPhase("dispatch_failed")
	if len(failed) != 1 {
		t.Errorf("a numbered, refused dispatch was reported as failed %d times, want 1", len(failed))
		return
	}
	assertSubset(t, obj{"hook_event_name": "subagent.failed", "id": id}, failed[0].Payload)
}

func TestPluginRuns_RefusedAgentsFailWithTheGenuineMessage(t *testing.T) {
	t.Parallel()
	cases := map[string]struct{ agent, message string }{
		"unknown": {"ghost", "Unknown agent: ghost"},
		"primary": {"boss", "Agent boss cannot run as a subagent"},
		"denied":  {"secret", "Permission denied: subagent"},
	}
	for name, c := range cases {
		c := c
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			run := accepting(dispatch("a", "call_1", taskInput(c.agent, "d")),
				idle("i", "ses_p"), waitIdle("i", 3000))
			run.Scenario.Denied = []string{"secret"}
			out := runPlugin(t, run)

			assertFailed(t, out, "a", c.message)
			assertNumberedThenFailed(t, out, "call_1")
			if len(out.Deliveries) != 0 {
				t.Errorf("a reply was delivered for a refused agent: %v", out.Deliveries)
			}
			if !out.Steps[2].Resolved {
				t.Errorf("a refused dispatch holds the session")
			}
			assertNoHarnessFault(t, out)
		})
	}
}

func TestPluginRuns_ChecksPermissionAsTheNativeToolDoes(t *testing.T) {
	t.Parallel()
	run := accepting(dispatch("a", "call_1", taskInput("checker", "d")))
	run.Scenario.WrappedAgentList = true
	out := runPlugin(t, run)

	startedSession(t, out, "a")
	if len(out.Permissions) != 1 {
		t.Fatalf("permission requests = %d, want 1", len(out.Permissions))
	}
	assertSubset(t, obj{
		"sessionID": "ses_p", "agent": "orchestrator", "action": "subagent",
		"resources": []any{"checker"}, "save": []any{"checker"},
		"source": obj{"type": "tool", "messageID": "msg_1", "id": "call_1"},
	}, out.Permissions[0])
}
