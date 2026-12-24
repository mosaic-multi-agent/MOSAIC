package claudecode_test

// TestConformance drives this adapter through the reusable adapter
// conformance suite (internal/harness/contract.Run), unmodified. If the suite
// ever needs changing to accommodate this adapter, that is evidence the port
// was shaped around one harness and must be raised rather than patched over
// here.

import (
	"encoding/json"
	"testing"

	"mosaic-agent-test/internal/domain"
	"mosaic-agent-test/internal/harness/claudecode"
	"mosaic-agent-test/internal/harness/contract"
)

var conformanceWorkerID = domain.CollaboratorIdentity{ToolName: domain.DispatchToolName, AgentIdentity: "Worker"}

// conformanceNativePre synthesises a native payload the way the real harness
// actually sends one. The identity it receives carries the normalized,
// harness-neutral vocabulary (see contract.Config.NativePre's doc comment);
// the wire tool_name field, in contrast, always carries this harness's own
// native dispatch-tool name, exactly as a live invocation would, regardless
// of what identity vocabulary the caller supplied.
//
// token is placed in ToolUseID, the dispatch-scoped identifier the harness
// sends on every PreToolUse event. TranslateCall recovers the token from this
// field.
func conformanceNativePre(id domain.CollaboratorIdentity, msg domain.TaskMessage, token string) []byte {
	input := claudecode.TaskToolInput{
		SubagentType: id.AgentIdentity,
		Description:  msg.TaskDescription,
		Prompt:       msg.Raw,
	}
	toolInput, _ := json.Marshal(input)
	b, _ := json.Marshal(claudecode.PreToolUsePayload{
		HookEventName: "PreToolUse",
		ToolName:      claudecode.NativeDispatchToolName,
		ToolInput:     toolInput,
		ToolUseID:     token,
	})
	return b
}

// conformanceNativeRelease and conformanceNativeDispatchFailed synthesise the
// mod's release call and the harness-side failure of a dispatch.
func conformanceNativeRelease(token string) json.RawMessage {
	return json.RawMessage(releasePayload(token))
}

func conformanceNativeDispatchFailed(token, reason string) json.RawMessage {
	return json.RawMessage(dispatchFailedPayload(token, "Worker", reason))
}

func conformanceObserve(t *testing.T, native []byte) contract.ObservedEffect {
	t.Helper()
	var release struct {
		Decision string `json:"decision"`
		Reply    string `json:"reply"`
	}
	if err := json.Unmarshal(native, &release); err != nil {
		t.Fatalf("conformanceObserve: malformed reply: %v", err)
	}
	switch release.Decision {
	case "wait":
		return contract.ObservedEffect{Kind: domain.OutcomeWait}
	case "deliver":
		return contract.ObservedEffect{Kind: domain.OutcomeDeliver, Reply: release.Reply}
	case "refuse":
		return contract.ObservedEffect{Kind: domain.OutcomeHalt}
	}
	var reply claudecode.HookReply
	if err := json.Unmarshal(native, &reply); err != nil {
		t.Fatalf("conformanceObserve: malformed reply: %v", err)
	}
	if reply.HookSpecificOutput == nil {
		return contract.ObservedEffect{Kind: domain.OutcomePassthrough}
	}
	out := reply.HookSpecificOutput
	switch out.PermissionDecision {
	case "deny":
		return contract.ObservedEffect{Kind: domain.OutcomeHalt}
	default:
		return contract.ObservedEffect{Kind: domain.OutcomePassthrough}
	}
}

func newConformanceConfig() contract.Config {
	return contract.Config{
		Name: "claude-code",
		New: func(t *testing.T, dir string) domain.HarnessAdapter {
			// The suite builds its sandbox under dir; a launch reads the
			// subject's deployed definition from there.
			writeDefaultDefinition(t, newSandbox(t, dir))
			return claudecode.New(claudecode.Options{})
		},
		NativePre:            conformanceNativePre,
		Observe:              conformanceObserve,
		NativeRelease:        conformanceNativeRelease,
		NativeDispatchFailed: conformanceNativeDispatchFailed,
		ArrangePlugin:        conformanceArrangePlugin,
		Subject: domain.SubjectUnderTest{
			Identity:       "orchestrator",
			DefinitionPath: "agents/orchestrator.md",
			OpeningMessage: "begin the run",
			Model:          "test-model",
		},
	}
}

func TestConformance(t *testing.T) {
	contract.Run(t, newConformanceConfig())
}

// The four abilities are checked here by name, so that none can be skipped
// through an undeclared capability or an unimplemented optional interface.
func TestConformance_Abilities(t *testing.T) {
	for name, check := range map[string]func(*testing.T, contract.Config) error{
		"supply":    contract.CheckReplySupply,
		"linking":   contract.CheckReplyLinking,
		"release":   contract.CheckReleaseControl,
		"detection": contract.CheckPluginDetection,
	} {
		t.Run(name, func(t *testing.T) {
			if err := check(t, newConformanceConfig()); err != nil {
				t.Error(err)
			}
		})
	}
}
