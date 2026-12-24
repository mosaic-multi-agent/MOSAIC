package claudecode

import (
	"encoding/json"

	"mosaic-agent-test/internal/domain"
)

// These are the only types in the module that speak this harness's native
// language, and no package outside internal/harness/ may name them.

// PreToolUsePayload is the pre-invocation hook payload, and the shape of the
// report of a failed dispatch. ToolUseID is the harness's own dispatch-scoped
// identifier for this tool call; it is what links every call of one dispatch.
type PreToolUsePayload struct {
	HookEventName string          `json:"hook_event_name"`
	SessionID     string          `json:"session_id"`
	CWD           string          `json:"cwd"`
	ToolName      string          `json:"tool_name"`
	ToolInput     json.RawMessage `json:"tool_input"`
	ToolUseID     string          `json:"tool_use_id,omitempty"`
}

// TaskToolInput is the dispatch tool's input. SubagentType is where the
// composite collaborator identity's agent half comes from; it is empty for a
// plain tool call, which is exactly the future mode the composite identity
// exists to accommodate.
type TaskToolInput struct {
	SubagentType string `json:"subagent_type,omitempty"`
	Description  string `json:"description,omitempty"`
	Prompt       string `json:"prompt"`
}

// HookReply is the outbound structured reply.
type HookReply struct {
	HookSpecificOutput *HookSpecificOutput `json:"hookSpecificOutput,omitempty"`
	// Continue, when false, ends the whole run with StopReason.
	Continue   *bool  `json:"continue,omitempty"`
	StopReason string `json:"stopReason,omitempty"`
}

// HookSpecificOutput carries the permission decision.
type HookSpecificOutput struct {
	HookEventName string `json:"hookEventName"`
	// PermissionDecision is one of allow, deny, ask, defer. Only deny is ever
	// emitted by this adapter.
	PermissionDecision       string `json:"permissionDecision,omitempty"`
	PermissionDecisionReason string `json:"permissionDecisionReason,omitempty"`
}

// NeutralReply is the reply that changes nothing. It is what every contained
// failure emits.
//
// phase is accepted for symmetry with the rest of this package's
// translation surface even though the neutral shape does not currently vary
// by phase: hookSpecificOutput is simply absent, which a hook reads as "no
// decision, proceed unchanged".
func NeutralReply(phase domain.InterceptionPhase) []byte {
	b, err := json.Marshal(HookReply{})
	if err != nil {
		// HookReply{} has no field that can fail to marshal; this path is
		// unreachable in practice. A hard-coded valid reply is still a safer
		// degradation than propagating an error from a function whose whole
		// purpose is "always return something valid".
		return []byte(`{}`)
	}
	return b
}
