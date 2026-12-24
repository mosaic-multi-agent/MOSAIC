package claudecode

// Translation of the calls direct delivery adds: the mod's release call and
// Claude Code's report of a dispatch it failed itself.

import (
	"encoding/json"
	"fmt"

	"mosaic-agent-test/internal/domain"
)

// releasePayload is what the mod sends on a release call.
type releasePayload struct {
	ToolUseID string `json:"tool_use_id"`
	AgentID   string `json:"agent_id"`
	AgentType string `json:"agent_type"`
}

// releaseReply is what the mod is answered with. Reply is a pointer so that an
// empty reply is still sent with a delivery, and is absent otherwise.
type releaseReply struct {
	Decision string  `json:"decision"` // wait | deliver | refuse
	Reply    *string `json:"reply,omitempty"`
	Reason   string  `json:"reason,omitempty"`
}

// An empty or absent tool_use_id is not an error here: the decision core
// refuses a release that names no dispatch and records the fault. A payload
// with none of the mod's keys is not a release call at all.
func (a *Adapter) translateRelease(native []byte) (domain.InterceptedCall, error) {
	var keys map[string]json.RawMessage
	if err := json.Unmarshal(native, &keys); err != nil {
		return domain.InterceptedCall{}, fmt.Errorf("%w: %v", ErrPayloadMalformed, err)
	}
	_, hasToolUse := keys["tool_use_id"]
	_, hasAgent := keys["agent_id"]
	_, hasType := keys["agent_type"]
	if !hasToolUse && !hasAgent && !hasType {
		return domain.InterceptedCall{}, fmt.Errorf("%w: not a release call", ErrPayloadUnrecognised)
	}
	var payload releasePayload
	if err := json.Unmarshal(native, &payload); err != nil {
		return domain.InterceptedCall{}, fmt.Errorf("%w: %v", ErrPayloadMalformed, err)
	}
	return domain.InterceptedCall{
		Phase:            domain.PhaseRelease,
		AgentID:          payload.AgentID,
		CorrelationToken: payload.ToolUseID,
		RawPayload:       json.RawMessage(native),
		Capabilities:     a.Capabilities(),
	}, nil
}

// The agent is taken as named, whether or not it exists: an unknown agent is
// exactly what makes Claude Code fail a dispatch.
func (a *Adapter) translateDispatchFailed(native []byte) (domain.InterceptedCall, error) {
	var payload PreToolUsePayload
	if err := json.Unmarshal(native, &payload); err != nil {
		return domain.InterceptedCall{}, fmt.Errorf("%w: %v", ErrPayloadMalformed, err)
	}
	if payload.HookEventName != "PostToolUseFailure" {
		return domain.InterceptedCall{}, fmt.Errorf("%w: hook_event_name %q", ErrPayloadUnrecognised, payload.HookEventName)
	}
	toolName, err := normalizeDispatchToolName(payload.ToolName)
	if err != nil {
		return domain.InterceptedCall{}, err
	}
	input, err := decodeTaskToolInput(payload.ToolInput)
	if err != nil {
		return domain.InterceptedCall{}, err
	}
	return domain.InterceptedCall{
		Phase:            domain.PhaseDispatchFailed,
		Identity:         domain.CollaboratorIdentity{ToolName: toolName, AgentIdentity: input.SubagentType},
		CorrelationToken: payload.ToolUseID,
		RawPayload:       json.RawMessage(native),
		Capabilities:     a.Capabilities(),
	}, nil
}

// translateReleaseOutcome renders the answer to a release call.
func translateReleaseOutcome(outcome domain.InterceptionOutcome) ([]byte, error) {
	var reply releaseReply
	switch outcome.Kind {
	case domain.OutcomeWait:
		reply = releaseReply{Decision: "wait"}
	case domain.OutcomeDeliver:
		reply = releaseReply{Decision: "deliver", Reply: &outcome.Reply}
	case domain.OutcomeHalt:
		reply = releaseReply{Decision: "refuse", Reason: outcome.Message}
	default:
		return nil, fmt.Errorf("%w: outcome kind %q on a release call", ErrPayloadUnrecognised, outcome.Kind)
	}
	return json.Marshal(reply)
}
