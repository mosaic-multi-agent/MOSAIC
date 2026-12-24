package opencodev2_test

// Tests for TranslateOutcome: the reply the interceptor writes back for the
// plugin to apply. A halt becomes a deny, and a kind the plugin cannot apply is an error.

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"mosaic-agent-test/internal/domain"
	"mosaic-agent-test/internal/harness/opencodev2"
)

func preCall(t *testing.T, input map[string]any) domain.InterceptedCall {
	t.Helper()
	native := marshalPayload(t, prePayload(input))
	return domain.InterceptedCall{
		Phase:            domain.PhasePre,
		Identity:         domain.CollaboratorIdentity{ToolName: domain.DispatchToolName, AgentIdentity: "worker"},
		CorrelationToken: "call_1",
		RawPayload:       native,
	}
}

func decodeReply(t *testing.T, native []byte) map[string]any {
	t.Helper()
	var reply map[string]any
	if err := json.Unmarshal(native, &reply); err != nil {
		t.Fatalf("reply %q is not a JSON object: %v", native, err)
	}
	return reply
}

func outcomeReply(t *testing.T, outcome domain.InterceptionOutcome, call domain.InterceptedCall) map[string]any {
	t.Helper()
	native, err := opencodev2.New(opencodev2.Options{}).TranslateOutcome(outcome, call)
	if err != nil {
		t.Fatalf("TranslateOutcome(%s): %v", outcome.Kind, err)
	}
	return decodeReply(t, native)
}

func TestTranslateOutcome_HaltDeniesWithTheMessageAsReason(t *testing.T) {
	reply := outcomeReply(t, domain.InterceptionOutcome{Kind: domain.OutcomeHalt, Message: "stop here"}, preCall(t, map[string]any{"agent": "worker"}))

	want := map[string]any{"decision": "deny", "reason": "stop here"}
	if !reflect.DeepEqual(reply, want) {
		t.Errorf("reply = %v, want %v", reply, want)
	}
}

func TestTranslateOutcome_HaltWithoutMessageUsesTheDefaultReason(t *testing.T) {
	reply := outcomeReply(t, domain.InterceptionOutcome{Kind: domain.OutcomeHalt}, preCall(t, map[string]any{"agent": "worker"}))

	if reply["decision"] != "deny" || reply["reason"] != "This operation cannot proceed." {
		t.Errorf("reply = %v, want a deny with the default reason", reply)
	}
}

func TestTranslateOutcome_PassthroughIsAnEmptyObject(t *testing.T) {
	reply := outcomeReply(t, domain.InterceptionOutcome{Kind: domain.OutcomePassthrough}, preCall(t, map[string]any{"agent": "worker"}))

	if len(reply) != 0 {
		t.Errorf("reply = %v, want {}", reply)
	}
}

func TestTranslateOutcome_UnknownKindIsAnError(t *testing.T) {
	_, err := opencodev2.New(opencodev2.Options{}).TranslateOutcome(
		domain.InterceptionOutcome{Kind: domain.OutcomeKind("bogus")}, preCall(t, map[string]any{"agent": "worker"}))

	if err == nil || !strings.Contains(err.Error(), "unrecognised") {
		t.Errorf("TranslateOutcome(unknown kind) error = %v, want the unrecognised error", err)
	}
}
