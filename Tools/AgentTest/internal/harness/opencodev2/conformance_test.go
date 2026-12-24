package opencodev2_test

// TestConformance drives this adapter through the reusable adapter
// conformance suite (internal/harness/contract.Run), unmodified. If the suite
// ever needs changing to accommodate this adapter, that is evidence the port
// was shaped around one harness and must be raised rather than patched over
// here.

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"mosaic-agent-test/internal/domain"
	"mosaic-agent-test/internal/harness/contract"
	"mosaic-agent-test/internal/harness/opencodev2"
)

func mustJSON(v any) []byte {
	b, err := json.Marshal(v)
	if err != nil {
		panic("conformance: marshal: " + err.Error())
	}
	return b
}

// conformanceNativePre synthesises the pre-invocation payload the plugin
// forwards; the token rides on the tool call id.
func conformanceNativePre(id domain.CollaboratorIdentity, msg domain.TaskMessage, token string) []byte {
	return mustJSON(map[string]any{
		"hook_event_name": "execute.before", "tool": "subagent", "sessionID": "ses_p",
		"agent": "orchestrator", "messageID": "msg_1", "id": token,
		"input": map[string]any{"agent": id.AgentIdentity, "description": msg.TaskDescription, "prompt": msg.Raw},
	})
}

func conformanceObserve(t *testing.T, native []byte) contract.ObservedEffect {
	t.Helper()
	var reply struct {
		Decision string `json:"decision"`
		Reply    string `json:"reply"`
	}
	if err := json.Unmarshal(native, &reply); err != nil {
		t.Fatalf("conformanceObserve: malformed reply: %v", err)
	}
	switch reply.Decision {
	case "deny":
		return contract.ObservedEffect{Kind: domain.OutcomeHalt}
	case "accept":
		return contract.ObservedEffect{Kind: domain.OutcomeAccept}
	case "wait":
		return contract.ObservedEffect{Kind: domain.OutcomeWait}
	case "deliver":
		return contract.ObservedEffect{Kind: domain.OutcomeDeliver, Reply: reply.Reply}
	default:
		return contract.ObservedEffect{Kind: domain.OutcomePassthrough}
	}
}

// conformanceCompetingRewriteRequest plants a foreign plugin in the project
// plugins folder before Provision runs: presence alone activates a plugin, so
// a second entry is a second possible rewriter that must be refused.
func conformanceCompetingRewriteRequest(sb domain.Sandbox, subject domain.SubjectUnderTest) domain.ProvisionRequest {
	dir := filepath.Join(sb.SubjectDir, filepath.FromSlash(opencodev2.PluginsRelDir))
	if err := os.MkdirAll(dir, 0o755); err != nil {
		panic("conformanceCompetingRewriteRequest: creating plugins dir: " + err.Error())
	}
	if err := os.WriteFile(filepath.Join(dir, "someone-elses-plugin.ts"), []byte("// not written by this provisioning\n"), 0o644); err != nil {
		panic("conformanceCompetingRewriteRequest: writing foreign plugin: " + err.Error())
	}
	return domain.ProvisionRequest{
		Sandbox:         sb,
		Subject:         subject,
		InterceptorPath: "interceptor",
		InterceptorArgs: []string{"intercept"},
	}
}

func newConformanceConfig() contract.Config {
	return contract.Config{
		Name: "opencode-v2",
		New: func(t *testing.T, dir string) domain.HarnessAdapter {
			return opencodev2.New(opencodev2.Options{ScopeProbe: fixtureScopeProbe{}})
		},
		NativePre:               conformanceNativePre,
		Observe:                 conformanceObserve,
		CompetingRewriteRequest: conformanceCompetingRewriteRequest,
		NativeRelease:           func(token string) json.RawMessage { return releasePayload(token) },
		ArrangePlugin:           conformanceArrangePlugin,
		NativeDispatchFailed: func(token, reason string) json.RawMessage {
			return failedPayload(token, reason)
		},
		Subject: domain.SubjectUnderTest{
			Identity:       "orchestrator",
			DefinitionPath: "agents/orchestrator.md",
			OpeningMessage: "begin the run",
			Model:          "test/model",
		},
	}
}

func TestConformance(t *testing.T) {
	contract.Run(t, newConformanceConfig())
}

// The four abilities are checked here by name, so that none can be skipped
// through an undeclared capability or an unimplemented optional interface.
func TestConformance_Abilities(t *testing.T) {
	checks := map[string]func(*testing.T, contract.Config) error{
		"supply":    contract.CheckReplySupply,
		"linking":   contract.CheckReplyLinking,
		"release":   contract.CheckReleaseControl,
		"detection": contract.CheckPluginDetection,
	}
	for name, check := range checks {
		t.Run(name, func(t *testing.T) {
			if err := check(t, newConformanceConfig()); err != nil {
				t.Error(err)
			}
		})
	}
}
