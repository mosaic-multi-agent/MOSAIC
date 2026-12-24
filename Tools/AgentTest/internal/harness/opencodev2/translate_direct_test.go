package opencodev2_test

// Translation of the direct delivery calls and outcomes: release and
// dispatch-failed payloads name their dispatch by the tool call id, and the
// reply to the plugin says accept, wait, deliver or deny.

import (
	"reflect"
	"testing"

	"mosaic-agent-test/internal/domain"
	"mosaic-agent-test/internal/harness/opencodev2"
)

func releasePayload(token string) []byte {
	return mustJSON(map[string]any{"hook_event_name": "subagent.release", "id": token})
}

func failedPayload(token, reason string) []byte {
	return mustJSON(map[string]any{"hook_event_name": "subagent.failed", "id": token, "reason": reason})
}

func TestTranslateCall_ReleaseAndDispatchFailedNameTheDispatchByItsCallID(t *testing.T) {
	cases := map[string]struct {
		phase  domain.InterceptionPhase
		native []byte
	}{
		"release":         {domain.PhaseRelease, releasePayload("call_7")},
		"dispatch failed": {domain.PhaseDispatchFailed, failedPayload("call_7", "rejected")},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			call, err := opencodev2.New(opencodev2.Options{}).TranslateCall(c.phase, c.native)
			if err != nil {
				t.Fatalf("TranslateCall: %v", err)
			}
			if call.Phase != c.phase || call.CorrelationToken != "call_7" {
				t.Errorf("call = phase %q token %q, want %q and call_7", call.Phase, call.CorrelationToken, c.phase)
			}
		})
	}
}

func TestTranslateCall_DirectCallsWithoutACallIDOrWithAnotherEventAreErrors(t *testing.T) {
	cases := map[string]struct {
		phase  domain.InterceptionPhase
		native []byte
		valid  []byte
	}{
		"release without id":      {domain.PhaseRelease, releasePayload(""), releasePayload("c")},
		"release wrong event":     {domain.PhaseRelease, failedPayload("c", "r"), releasePayload("c")},
		"failed without id":       {domain.PhaseDispatchFailed, failedPayload("", "r"), failedPayload("c", "r")},
		"failed wrong event name": {domain.PhaseDispatchFailed, releasePayload("c"), failedPayload("c", "r")},
	}
	adapter := opencodev2.New(opencodev2.Options{})
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			// The valid payload shows that the phase itself is understood.
			if _, err := adapter.TranslateCall(c.phase, c.valid); err != nil {
				t.Fatalf("TranslateCall(valid): %v", err)
			}
			if _, err := adapter.TranslateCall(c.phase, c.native); err == nil {
				t.Errorf("TranslateCall accepted %s", c.native)
			}
		})
	}
}

func TestTranslateOutcome_DirectDeliveryDecisions(t *testing.T) {
	reply := "{\"a\": \"<x&y> \u00e9 \\\"q\\\"\"}\n"
	cases := map[string]struct {
		outcome domain.InterceptionOutcome
		want    map[string]any
	}{
		"accept":  {domain.InterceptionOutcome{Kind: domain.OutcomeAccept}, map[string]any{"decision": "accept"}},
		"wait":    {domain.InterceptionOutcome{Kind: domain.OutcomeWait}, map[string]any{"decision": "wait"}},
		"deliver": {domain.InterceptionOutcome{Kind: domain.OutcomeDeliver, Reply: reply}, map[string]any{"decision": "deliver", "reply": reply}},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			got := outcomeReply(t, c.outcome, preCall(t, map[string]any{"agent": "worker"}))

			if !reflect.DeepEqual(got, c.want) {
				t.Errorf("reply = %v, want %v", got, c.want)
			}
		})
	}
}
