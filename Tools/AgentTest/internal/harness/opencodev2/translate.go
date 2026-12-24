package opencodev2

// Call and outcome translation between the interceptor wire payloads and the
// normalized interception model.

import (
	"encoding/json"
	"errors"
	"fmt"

	"mosaic-agent-test/internal/domain"
)

var (
	errPayloadUnrecognised  = errors.New("opencode-v2: unrecognised interception payload")
	errPayloadMalformed     = errors.New("opencode-v2: malformed interception payload")
	errIdentityUndetermined = errors.New("opencode-v2: collaborator identity not determinable from payload")
	errUnrecognisedTool     = errors.New("opencode-v2: unrecognised native dispatch-tool name")
)

// TranslateCall implements domain.HarnessAdapter. Never panics.
func (a *Adapter) TranslateCall(phase domain.InterceptionPhase, native []byte) (domain.InterceptedCall, error) {
	var wantEvent string
	switch phase {
	case domain.PhasePre:
		wantEvent = hookEventBefore
	case domain.PhaseRelease:
		wantEvent = hookEventRelease
	case domain.PhaseDispatchFailed:
		wantEvent = hookEventFailed
	default:
		return domain.InterceptedCall{}, fmt.Errorf("%w: interception phase %q", errPayloadUnrecognised, phase)
	}

	obj, ok := decodeWireObject(native)
	if !ok {
		return domain.InterceptedCall{}, fmt.Errorf("%w: not a JSON object", errPayloadMalformed)
	}
	if name, _, ok := obj.str("hook_event_name"); !ok || name != wantEvent {
		return domain.InterceptedCall{}, fmt.Errorf("%w: hook_event_name does not match phase %q", errPayloadUnrecognised, phase)
	}

	if phase == domain.PhasePre {
		return a.translateDispatch(obj, native)
	}
	return a.translateDirect(phase, obj, native)
}

// dispatchInput is the subagent call's input, with absent values empty.
type dispatchInput struct {
	agent  string
	prompt string
}

// readDispatchInput reads input.{agent,description,prompt}; present values of
// the wrong type are malformed, absent ones are empty.
func readDispatchInput(obj wireObject) (dispatchInput, error) {
	in, _, ok := obj.object("input")
	if !ok {
		return dispatchInput{}, fmt.Errorf("%w: input is not an object", errPayloadMalformed)
	}
	var out dispatchInput
	var description string
	for _, f := range []struct {
		key string
		dst *string
	}{{"agent", &out.agent}, {"description", &description}, {"prompt", &out.prompt}} {
		v, _, ok := in.str(f.key)
		if !ok {
			return dispatchInput{}, fmt.Errorf("%w: input.%s is not a string", errPayloadMalformed, f.key)
		}
		*f.dst = v
	}
	return out, nil
}

// translateDirect handles the release and dispatch-failed payloads, which name
// their dispatch by the tool call id alone.
func (a *Adapter) translateDirect(phase domain.InterceptionPhase, obj wireObject, native []byte) (domain.InterceptedCall, error) {
	id, _, ok := obj.str("id")
	if !ok || id == "" {
		return domain.InterceptedCall{}, fmt.Errorf("%w: id is empty or not a string", errPayloadMalformed)
	}
	return domain.InterceptedCall{
		Phase:            phase,
		CorrelationToken: id,
		RawPayload:       json.RawMessage(native),
		Capabilities:     a.Capabilities(),
	}, nil
}

// translateDispatch handles the pre payload, which describes one subagent call.
func (a *Adapter) translateDispatch(obj wireObject, native []byte) (domain.InterceptedCall, error) {
	tool, _, ok := obj.str("tool")
	if !ok {
		return domain.InterceptedCall{}, fmt.Errorf("%w: tool is not a string", errPayloadMalformed)
	}
	if tool == "" {
		return domain.InterceptedCall{}, fmt.Errorf("%w: tool is empty", errIdentityUndetermined)
	}
	if tool != nativeDispatchTool {
		return domain.InterceptedCall{}, fmt.Errorf("%w: %q", errUnrecognisedTool, tool)
	}
	id, _, ok := obj.str("id")
	if !ok || id == "" {
		return domain.InterceptedCall{}, fmt.Errorf("%w: id is empty or not a string", errPayloadMalformed)
	}
	in, err := readDispatchInput(obj)
	if err != nil {
		return domain.InterceptedCall{}, err
	}

	return domain.InterceptedCall{
		Phase:            domain.PhasePre,
		Identity:         domain.CollaboratorIdentity{ToolName: domain.DispatchToolName, AgentIdentity: in.agent},
		Message:          parseTaskMessage(in.prompt),
		CorrelationToken: id,
		RawPayload:       json.RawMessage(native),
		Capabilities:     a.Capabilities(),
	}, nil
}

// TranslateOutcome implements domain.HarnessAdapter.
func (a *Adapter) TranslateOutcome(outcome domain.InterceptionOutcome, call domain.InterceptedCall) ([]byte, error) {
	switch call.Phase {
	case domain.PhasePost, domain.PhaseCompletion, domain.PhaseDispatchFailed:
		return neutralReply(), nil
	}
	switch outcome.Kind {
	case domain.OutcomeAccept:
		return marshalReply(hookReply{Decision: "accept"})
	case domain.OutcomeWait:
		return marshalReply(hookReply{Decision: "wait"})
	case domain.OutcomeDeliver:
		return marshalReply(hookReply{Decision: "deliver", Reply: outcome.Reply})
	case domain.OutcomeHalt:
		reason := outcome.Message
		if reason == "" {
			reason = defaultDenyReason
		}
		return marshalReply(hookReply{Decision: "deny", Reason: reason})
	case domain.OutcomePassthrough:
		return neutralReply(), nil
	default:
		return nil, fmt.Errorf("%w: outcome kind %q", errPayloadUnrecognised, outcome.Kind)
	}
}
