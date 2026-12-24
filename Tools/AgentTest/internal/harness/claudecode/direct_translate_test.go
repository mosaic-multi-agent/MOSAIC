package claudecode_test

// Translation of the calls and answers of direct delivery: the mod's release
// call, the harness-side failure of a dispatch, and the replies of the pre and
// release phases.

import (
	"encoding/json"
	"testing"

	"mosaic-agent-test/internal/domain"
	"mosaic-agent-test/internal/harness/claudecode"
)

func releasePayload(token string) []byte {
	b, _ := json.Marshal(map[string]string{"tool_use_id": token, "agent_id": "agent-1", "agent_type": "Worker"})
	return b
}

func dispatchFailedPayload(token, agentType, reason string) []byte {
	b, _ := json.Marshal(map[string]any{
		"hook_event_name": "PostToolUseFailure",
		"session_id":      "sess-1",
		"tool_name":       claudecode.NativeDispatchToolName,
		"tool_use_id":     token,
		"tool_input":      map[string]string{"subagent_type": agentType, "prompt": "do the work"},
		"error":           reason,
	})
	return b
}

func translateOn(t *testing.T, phase domain.InterceptionPhase, native []byte) (*claudecode.Adapter, domain.InterceptedCall) {
	t.Helper()
	a := claudecode.New(claudecode.Options{})
	call, err := a.TranslateCall(phase, native)
	if err != nil {
		t.Fatalf("TranslateCall(%s): %v", phase, err)
	}
	return a, call
}

func answerJSON(t *testing.T, a *claudecode.Adapter, outcome domain.InterceptionOutcome, call domain.InterceptedCall) map[string]any {
	t.Helper()
	raw, err := a.TranslateOutcome(outcome, call)
	if err != nil {
		t.Fatalf("TranslateOutcome(%s): %v", outcome.Kind, err)
	}
	var out map[string]any
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatalf("answer %q is not JSON: %v", raw, err)
	}
	return out
}

func TestTranslateCall_ReleaseIsLinkedByToolUseID(t *testing.T) {
	_, call := translateOn(t, domain.PhaseRelease, releasePayload("toolu_A"))

	if call.Phase != domain.PhaseRelease || call.CorrelationToken != "toolu_A" {
		t.Errorf("call = phase %q token %q, want release toolu_A", call.Phase, call.CorrelationToken)
	}
}

func TestTranslateCall_MalformedReleaseIsAnError(t *testing.T) {
	// The phase must be understood, so that the error is about the payload.
	a, _ := translateOn(t, domain.PhaseRelease, releasePayload("toolu_A"))

	if _, err := a.TranslateCall(domain.PhaseRelease, []byte("not json")); err == nil {
		t.Error("TranslateCall accepted a malformed release payload")
	}
}

func TestTranslateCall_DispatchFailedIsLinkedByToolUseIDEvenForAnUnknownAgent(t *testing.T) {
	_, call := translateOn(t, domain.PhaseDispatchFailed,
		dispatchFailedPayload("toolu_A", "no-such-agent", "Agent type not found"))

	if call.Phase != domain.PhaseDispatchFailed || call.CorrelationToken != "toolu_A" {
		t.Errorf("call = phase %q token %q, want dispatch_failed toolu_A", call.Phase, call.CorrelationToken)
	}
}

func TestTranslateCall_DispatchFailedOfAnotherEventIsAnError(t *testing.T) {
	// The phase must be understood, so that the error is about the payload.
	a, _ := translateOn(t, domain.PhaseDispatchFailed,
		dispatchFailedPayload("toolu_A", "Worker", "failed"))
	other := []byte(`{"hook_event_name":"PostToolUse","tool_name":"Agent","tool_use_id":"toolu_A"}`)

	if _, err := a.TranslateCall(domain.PhaseDispatchFailed, other); err == nil {
		t.Error("TranslateCall accepted a PostToolUse payload as a failed dispatch")
	}
}

func TestTranslateOutcome_ReleaseAnswersUseTheWireForm(t *testing.T) {
	const reply = "line one\n\"two\" <&>"
	cases := []struct {
		name    string
		outcome domain.InterceptionOutcome
		want    map[string]any
	}{
		{"wait", domain.InterceptionOutcome{Kind: domain.OutcomeWait}, map[string]any{"decision": "wait"}},
		{"deliver", domain.InterceptionOutcome{Kind: domain.OutcomeDeliver, Reply: reply},
			map[string]any{"decision": "deliver", "reply": reply}},
		{"refuse", domain.InterceptionOutcome{Kind: domain.OutcomeHalt, HaltReason: domain.HaltDispatchClosed, Message: "closed"},
			map[string]any{"decision": "refuse", "reason": "closed"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			a, call := translateOn(t, domain.PhaseRelease, releasePayload("toolu_A"))

			got := answerJSON(t, a, c.outcome, call)

			if len(got) != len(c.want) {
				t.Errorf("answer = %v, want %v", got, c.want)
			}
			for k, v := range c.want {
				if got[k] != v {
					t.Errorf("answer[%q] = %v, want %v", k, got[k], v)
				}
			}
		})
	}
}

func preCallOn(t *testing.T) (*claudecode.Adapter, domain.InterceptedCall) {
	t.Helper()
	id := domain.CollaboratorIdentity{ToolName: domain.DispatchToolName, AgentIdentity: "no-such-agent"}
	return translateOn(t, domain.PhasePre, conformanceNativePre(id, domain.TaskMessage{Raw: "do the work"}, "toolu_A"))
}

// An accepted dispatch is left to the harness exactly as it is, so that an
// unknown agent is rejected by the harness itself.
func TestTranslateOutcome_AcceptChangesNothingAboutTheDispatch(t *testing.T) {
	a, call := preCallOn(t)

	got := answerJSON(t, a, domain.InterceptionOutcome{Kind: domain.OutcomeAccept}, call)

	if len(got) != 0 {
		t.Errorf("answer = %v, want the neutral reply", got)
	}
}

func TestTranslateOutcome_RefusalWithoutStopRunOnlyDenies(t *testing.T) {
	a, call := preCallOn(t)

	got := answerJSON(t, a, domain.InterceptionOutcome{Kind: domain.OutcomeHalt, Message: "refused"}, call)

	if _, ok := got["continue"]; ok {
		t.Errorf("answer = %v, want no continue key", got)
	}
	out, _ := got["hookSpecificOutput"].(map[string]any)
	if out["permissionDecision"] != "deny" {
		t.Errorf("answer = %v, want a denial", got)
	}
}

func TestTranslateOutcome_RefusalWithStopRunAlsoEndsTheRun(t *testing.T) {
	a, call := preCallOn(t)

	got := answerJSON(t, a, domain.InterceptionOutcome{Kind: domain.OutcomeHalt, Message: "refused", StopRun: true}, call)

	if got["continue"] != false || got["stopReason"] != "refused" {
		t.Errorf("answer = %v, want continue false and stopReason %q", got, "refused")
	}
	out, _ := got["hookSpecificOutput"].(map[string]any)
	if out["permissionDecision"] != "deny" || out["permissionDecisionReason"] != "refused" {
		t.Errorf("answer = %v, want a denial with the message", got)
	}
}

func TestTranslateOutcome_DispatchFailedAnswerIsNeutral(t *testing.T) {
	a, call := translateOn(t, domain.PhaseDispatchFailed, dispatchFailedPayload("toolu_A", "Worker", "boom"))

	got := answerJSON(t, a, domain.InterceptionOutcome{Kind: domain.OutcomePassthrough}, call)

	if len(got) != 0 {
		t.Errorf("answer = %v, want the neutral reply", got)
	}
}
