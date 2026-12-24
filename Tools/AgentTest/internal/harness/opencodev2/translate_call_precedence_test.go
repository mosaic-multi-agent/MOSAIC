package opencodev2_test

// Tests for the order in which TranslateCall reports problems: the first
// matching rule wins.

import (
	"strings"
	"testing"

	"mosaic-agent-test/internal/domain"
	"mosaic-agent-test/internal/harness/opencodev2"
)

func TestTranslateCall_WrongDiscriminatorBeatsTheToolName(t *testing.T) {
	payload := prePayload(map[string]any{"agent": "w"})
	payload["hook_event_name"] = "execute.other"
	payload["tool"] = "bash"

	call, err := translate(t, domain.PhasePre, payload)

	if err == nil || !strings.Contains(err.Error(), "unrecognised") {
		t.Errorf("TranslateCall = %+v, %v, want the unrecognised error", call, err)
	}
}

func TestTranslateCall_UnsupportedPhaseBeatsANonObjectPayload(t *testing.T) {
	a := opencodev2.New(opencodev2.Options{})

	_, err := a.TranslateCall(domain.InterceptionPhase("bogus"), []byte("not json"))

	if err == nil || !strings.Contains(err.Error(), "unrecognised") {
		t.Errorf("TranslateCall(unknown phase, not JSON) error = %v, want the unrecognised error", err)
	}
}

func TestTranslateCall_Pre_SessionIDOfAnotherTypeIsStillADispatch(t *testing.T) {
	for name, sessionID := range map[string]any{"number": 5, "null": nil, "boolean": true} {
		t.Run(name, func(t *testing.T) {
			call := mustTranslate(t, domain.PhasePre, prePayload(map[string]any{"agent": "worker", "prompt": "p", "sessionID": sessionID}))

			if call.Identity.AgentIdentity != "worker" {
				t.Errorf("Identity = %+v, want a worker dispatch", call.Identity)
			}
		})
	}
}
