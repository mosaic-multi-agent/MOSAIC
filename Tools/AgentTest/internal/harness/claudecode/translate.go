package claudecode

import (
	"encoding/json"
	"errors"
	"fmt"

	"mosaic-agent-test/internal/domain"
)

var (
	ErrPayloadUnrecognised  = errors.New("claudecode: unrecognised interception payload")
	ErrPayloadMalformed     = errors.New("claudecode: malformed interception payload")
	ErrIdentityUndetermined = errors.New("claudecode: collaborator identity not determinable from payload")
	// ErrUnrecognisedDispatchToolName is returned when a native payload
	// reports a dispatch-tool name this adapter does not know how to
	// normalize. Passing an unrecognised name through verbatim is exactly
	// how a vendor's next rename would become another invisible defect, so
	// it is surfaced as a handleable error instead.
	ErrUnrecognisedDispatchToolName = errors.New("claudecode: unrecognised native dispatch-tool name")
)

// normalizeDispatchToolName maps this harness's native dispatch-tool name to
// the normalized, harness-neutral vocabulary authored tests use. An
// unrecognised native name is rejected rather than passed through silently.
func normalizeDispatchToolName(native string) (string, error) {
	if native == NativeDispatchToolName {
		return domain.DispatchToolName, nil
	}
	return "", fmt.Errorf("%w: %q", ErrUnrecognisedDispatchToolName, native)
}

// TranslateCall implements domain.HarnessAdapter. An unrecognised event, a
// payload missing the fields identity is derived from, and a payload that
// is not valid JSON at all are each returned as a handleable error — never
// a panic and never a zero-valued call mistaken for success.
func (a *Adapter) TranslateCall(phase domain.InterceptionPhase, native []byte) (domain.InterceptedCall, error) {
	switch phase {
	case domain.PhasePre:
		return a.translatePre(native)
	case domain.PhaseRelease:
		return a.translateRelease(native)
	case domain.PhaseDispatchFailed:
		return a.translateDispatchFailed(native)
	default:
		return domain.InterceptedCall{}, fmt.Errorf("%w: interception phase %q", ErrPayloadUnrecognised, phase)
	}
}

func (a *Adapter) translatePre(native []byte) (domain.InterceptedCall, error) {
	var payload PreToolUsePayload
	if err := json.Unmarshal(native, &payload); err != nil {
		return domain.InterceptedCall{}, fmt.Errorf("%w: %v", ErrPayloadMalformed, err)
	}
	if payload.HookEventName != "PreToolUse" {
		return domain.InterceptedCall{}, fmt.Errorf("%w: hook_event_name %q", ErrPayloadUnrecognised, payload.HookEventName)
	}
	if payload.ToolName == "" {
		return domain.InterceptedCall{}, fmt.Errorf("%w: tool_name is empty", ErrIdentityUndetermined)
	}

	normalizedToolName, err := normalizeDispatchToolName(payload.ToolName)
	if err != nil {
		return domain.InterceptedCall{}, err
	}

	input, err := decodeTaskToolInput(payload.ToolInput)
	if err != nil {
		return domain.InterceptedCall{}, err
	}

	return domain.InterceptedCall{
		Phase:            domain.PhasePre,
		Identity:         domain.CollaboratorIdentity{ToolName: normalizedToolName, AgentIdentity: input.SubagentType},
		Message:          parseTaskMessage(input.Prompt),
		CorrelationToken: payload.ToolUseID,
		RawPayload:       json.RawMessage(native),
		Capabilities:     a.Capabilities(),
	}, nil
}

// decodeTaskToolInput decodes tool_input into TaskToolInput. An absent
// tool_input decodes to the zero value rather than an error: a hook event
// this adapter does not recognise is caught earlier, by hook_event_name.
func decodeTaskToolInput(raw json.RawMessage) (TaskToolInput, error) {
	var input TaskToolInput
	if len(raw) == 0 {
		return input, nil
	}
	if err := json.Unmarshal(raw, &input); err != nil {
		return TaskToolInput{}, fmt.Errorf("%w: tool_input: %v", ErrPayloadMalformed, err)
	}
	return input, nil
}

// parseTaskMessage recovers the Communication Protocol invocation carried in
// a dispatch tool's prompt text. raw is preserved verbatim regardless of
// whether it parses, so protocol validation downstream can still inspect
// what was actually sent.
//
// When the entire raw string is not valid JSON, the function scans for
// embedded JSON objects by locating each '{' and walking forward to its
// matching '}' (tracking nested braces). Each candidate is attempted in
// order; the first one that unmarshals successfully and carries a non-empty
// agent_instance_id is returned as ExtractionRecovered. If no candidate
// satisfies the requirement, ExtractionDegraded is returned.
func parseTaskMessage(raw string) domain.TaskMessage {
	if raw == "" {
		return domain.TaskMessage{Extraction: domain.ExtractionDegraded}
	}
	var tm domain.TaskMessage
	if err := json.Unmarshal([]byte(raw), &tm); err == nil && tm.AgentInstanceID != "" {
		tm.Raw = raw
		tm.Extraction = domain.ExtractionParsed
		return tm
	}
	// Fallback: scan for embedded JSON objects within prose.
	if recovered, ok := extractJSONObject(raw); ok {
		recovered.Raw = raw
		recovered.Extraction = domain.ExtractionRecovered
		return recovered
	}
	return domain.TaskMessage{Raw: raw, Extraction: domain.ExtractionDegraded}
}

// extractJSONObject scans s for all top-level '{...}' substrings (handling
// nested braces) and returns the first domain.TaskMessage that unmarshals
// successfully and carries a non-empty AgentInstanceID. The second return
// value is false when no such object is found.
func extractJSONObject(s string) (domain.TaskMessage, bool) {
	for i := 0; i < len(s); i++ {
		if s[i] != '{' {
			continue
		}
		// Walk forward tracking brace depth to find the matching '}'.
		depth := 0
		end := -1
		for j := i; j < len(s); j++ {
			switch s[j] {
			case '{':
				depth++
			case '}':
				depth--
				if depth == 0 {
					end = j
				}
			}
			if end >= 0 {
				break
			}
		}
		if end < 0 {
			// No closing brace found from this '{'; no further candidates possible.
			break
		}
		candidate := s[i : end+1]
		var tm domain.TaskMessage
		if err := json.Unmarshal([]byte(candidate), &tm); err == nil && tm.AgentInstanceID != "" {
			return tm, true
		}
		// Advance past this object to try the next one.
		i = end
	}
	return domain.TaskMessage{}, false
}

// TranslateOutcome implements domain.HarnessAdapter. call.Phase decides the
// reply's shape first: a release call has its own wire form, and any phase
// other than release and pre-invocation reports something that has already
// happened, so its reply never denies, whatever outcome the caller supplies.
//
// A dispatch is accepted or refused as issued. Its input is never rewritten
// and no result is fabricated for it, so any other outcome kind is an error.
func (a *Adapter) TranslateOutcome(outcome domain.InterceptionOutcome, call domain.InterceptedCall) ([]byte, error) {
	if call.Phase == domain.PhaseRelease {
		return translateReleaseOutcome(outcome)
	}
	if call.Phase != domain.PhasePre {
		return NeutralReply(call.Phase), nil
	}

	switch outcome.Kind {
	case domain.OutcomeAccept, domain.OutcomePassthrough:
		// The dispatch runs exactly as issued, so Claude Code itself rejects
		// an unknown or disallowed agent.
		return NeutralReply(domain.PhasePre), nil
	case domain.OutcomeHalt:
		return translateHalt(outcome)
	default:
		return nil, fmt.Errorf("%w: outcome kind %q", ErrPayloadUnrecognised, outcome.Kind)
	}
}

// translateHalt builds the deny-with-reason reply.
func translateHalt(outcome domain.InterceptionOutcome) ([]byte, error) {
	reason := outcome.Message
	if reason == "" {
		reason = "the call was not matched by any registered stub"
	}
	reply := HookReply{
		HookSpecificOutput: &HookSpecificOutput{
			HookEventName:            "PreToolUse",
			PermissionDecision:       "deny",
			PermissionDecisionReason: reason,
		},
	}
	if outcome.StopRun {
		proceed := false
		reply.Continue = &proceed
		reply.StopReason = reason
	}
	return json.Marshal(reply)
}
