package opencodev2_test

// The two-step reply of the generated plugin: the tool answers "working in the
// background" at once, and the reply arrives later as a message of the parent
// session, linked to its dispatch through identifiers.

import (
	"reflect"
	"strings"
	"testing"

	"mosaic-agent-test/internal/domain"
	"mosaic-agent-test/internal/harness/opencodev2"
)

func workingText(session string) string {
	return strings.Join([]string{
		"The subagent is working in the background (sessionID: " + session + `). You will receive a <background-result kind="subagent"> message when it goes idle, and again after each later round of work.`,
		"DO NOT sleep, poll, proactively check on its progress, or duplicate this subagent's work.",
		"Work on non-overlapping tasks, or briefly tell the user what you launched and end your response.",
		"To send it follow-ups or change its instructions while it runs, call subagent again with this sessionID.",
	}, "\n")
}

func TestPluginRuns_ReplacesOnlyWhatTheSubagentToolExecutes(t *testing.T) {
	t.Parallel()
	out := runPlugin(t, accepting())

	if out.ID != "mosaic-interceptor" || out.SetupError != "" {
		t.Errorf("plugin id = %q, setup error = %q", out.ID, out.SetupError)
	}
	if !out.Replaced {
		t.Errorf("the subagent tool still executes natively")
	}
	if !reflect.DeepEqual(out.DefinitionAfter, out.DefinitionBefore) {
		t.Errorf("tool definition changed: %v, want %v", out.DefinitionAfter, out.DefinitionBefore)
	}
	if out.LogAfterSetup != 0 {
		t.Errorf("setup started %d interceptor processes, want none", out.LogAfterSetup)
	}
}

func TestPluginRuns_SetupToleratesAHostWithoutATool(t *testing.T) {
	t.Parallel()
	run := accepting()
	run.Scenario.NoToolHost = true
	out := runPlugin(t, run)

	if out.SetupError != "" {
		t.Errorf("setup rejected on a bare host: %s", out.SetupError)
	}
}

func TestPluginRuns_AcceptedDispatchAnswersWorkingInTheBackground(t *testing.T) {
	t.Parallel()
	input := taskInput("worker", "get beta")
	out := runPlugin(t, accepting(dispatch("a", "call_1", input)))

	session := startedSession(t, out, "a")
	if !strings.HasPrefix(session, "ses_") {
		t.Errorf("session ID = %q, want the host's ses_ form", session)
	}
	for _, word := range []string{"stub", "mock", "fake", "mosaic"} {
		if strings.Contains(strings.ToLower(session), word) {
			t.Errorf("session ID %q shows test vocabulary %q", session, word)
		}
	}
	want := obj{
		"output":   obj{"sessionID": session, "status": "running", "output": workingText(session)},
		"content":  workingText(session),
		"metadata": obj{"sessionID": session, "status": "running"},
	}
	if got := out.Executions["a"].Result; !reflect.DeepEqual(got, want) {
		t.Errorf("tool result = %#v\nwant %#v", got, want)
	}
	if len(out.Deliveries) != 0 {
		t.Errorf("a reply was delivered before release: %v", out.Deliveries)
	}
}

func TestPluginRuns_ForwardsTheDispatchAndItsReleaseWithTheCallID(t *testing.T) {
	t.Parallel()
	input := taskInput("worker", "get beta")
	out := runPlugin(t, accepting(dispatch("a", "call_1", input), release("call_1", "done", 1)))

	pres := out.callsForPhase("pre")
	if len(pres) != 1 {
		t.Fatalf("pre calls = %d, want 1", len(pres))
	}
	assertSubset(t, obj{
		"hook_event_name": "execute.before", "tool": "subagent", "sessionID": "ses_p", "agent": "orchestrator",
		"messageID": "msg_1", "id": "call_1", "input": input,
	}, pres[0].Payload)

	releases := out.callsForPhase("release")
	if len(releases) == 0 {
		t.Fatalf("no release call was made")
	}
	assertSubset(t, obj{"hook_event_name": "subagent.release", "id": "call_1"}, releases[0].Payload)
	wantArgs := "--control-dir " + out.ControlDir + " --harness opencode-v2 --phase release"
	if got := strings.Join(releases[0].Args, " "); !strings.Contains(got, wantArgs) {
		t.Errorf("release bridge arguments = %q, want them to contain %q", got, wantArgs)
	}
	adapter := opencodev2.New(opencodev2.Options{})
	call, err := adapter.TranslateCall(domain.PhaseRelease, []byte(releases[0].Stdin))
	if err != nil || call.CorrelationToken != "call_1" {
		t.Errorf("the adapter reads the release payload as %q, %v", call.CorrelationToken, err)
	}
}

func TestPluginRuns_DeliversTheExactReplyAsABackgroundResult(t *testing.T) {
	t.Parallel()
	description := `say "hi" & <go>`
	reply := "{ \"status_code\" : \"SUCCESS\",\n\t\"note\": \"<a&b> \u00e9\u4e2d\U0001F600 \\\"q\\\"\" }\n"
	out := runPlugin(t, accepting(
		dispatch("a", "call_1", taskInput("worker", description)),
		release("call_1", reply, 1),
		pause(800),
	))

	session := startedSession(t, out, "a")
	if len(out.Deliveries) != 1 {
		t.Fatalf("deliveries = %d, want exactly 1", len(out.Deliveries))
	}
	assertDelivery(t, out.Deliveries[0], session, "worker", description, reply)
}

func TestPluginRuns_AgentsAndIdenticalCopiesReleasedInReverseOrderKeepTheirReplies(t *testing.T) {
	t.Parallel()
	plan := []struct{ label, id, agent, description string }{
		{"a", "call_1", "worker", "same work"},
		{"b", "call_2", "worker", "same work"},
		{"c", "call_3", "checker", "check one"},
		{"d", "call_4", "checker", "check two"},
	}
	var steps []pluginStep
	for _, p := range plan {
		steps = append(steps, dispatch(p.label, p.id, taskInput(p.agent, p.description)))
	}
	for n, i := 1, len(plan)-1; i >= 0; n, i = n+1, i-1 {
		steps = append(steps, release(plan[i].id, "reply for "+plan[i].id, n))
	}
	out := runPlugin(t, accepting(steps...))

	if len(out.Deliveries) != len(plan) {
		t.Fatalf("deliveries = %d, want %d", len(out.Deliveries), len(plan))
	}
	seen := map[string]bool{}
	for i, p := range plan {
		session := startedSession(t, out, p.label)
		if seen[session] {
			t.Errorf("session ID %q is used by two dispatches", session)
		}
		seen[session] = true
		assertDelivery(t, out.Deliveries[len(plan)-1-i], session, p.agent, p.description, "reply for "+p.id)
	}
}

func TestPluginRuns_FollowUpToASessionThePluginMadeIsANewDispatchKeepingTheID(t *testing.T) {
	t.Parallel()
	first := runPluginFollowUp(t)

	session := startedSession(t, first, "a")
	if got := startedSession(t, first, "b"); got != session {
		t.Errorf("follow-up session ID = %q, want the original %q", got, session)
	}
	if len(first.Deliveries) != 2 {
		t.Fatalf("deliveries = %d, want 2", len(first.Deliveries))
	}
	assertDelivery(t, first.Deliveries[1], session, "worker", "second round", "second reply")

	pres := first.callsForPhase("pre")
	if len(pres) != 2 {
		t.Fatalf("pre calls = %d, want 2", len(pres))
	}
	assertSubset(t, obj{"id": "call_2"}, pres[1].Payload)
	call, err := opencodev2.New(opencodev2.Options{}).TranslateCall(domain.PhasePre, []byte(pres[1].Stdin))
	if err != nil {
		t.Fatalf("the adapter cannot read the follow-up's pre payload: %v", err)
	}
	if call.CorrelationToken != "call_2" || call.Identity.AgentIdentity != "worker" {
		t.Errorf("follow-up translated as token %q agent %q", call.CorrelationToken, call.Identity.AgentIdentity)
	}
}

// runPluginFollowUp makes a dispatch and then a follow-up to its session. The
// session ID is only known at run time, so the follow-up input refers to it
// through the placeholder the driver resolves.
func runPluginFollowUp(t *testing.T) pluginOutcome {
	t.Helper()
	followUp := taskInput("worker", "second round")
	followUp["sessionID"] = "$a"
	return runPlugin(t, accepting(
		dispatch("a", "call_1", taskInput("worker", "first round")),
		release("call_1", "first reply", 1),
		dispatch("b", "call_2", followUp),
		release("call_2", "second reply", 2),
	))
}

func TestPluginRuns_FollowUpToAnUnknownSessionIsRefused(t *testing.T) {
	t.Parallel()
	input := taskInput("worker", "continue")
	input["sessionID"] = "ses_somebody_elses"
	out := runPlugin(t, accepting(dispatch("a", "call_1", input), pause(800)))

	if out.Executions["a"].Threw == nil {
		t.Errorf("a follow-up to an unknown session returned %v, want an error", out.Executions["a"].Result)
	}
	if len(out.Deliveries) != 0 {
		t.Errorf("a reply was delivered: %v", out.Deliveries)
	}
}
