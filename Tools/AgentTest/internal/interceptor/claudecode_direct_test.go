package interceptor_test

// The Claude Code adapter's payloads through the shell on direct delivery: the
// release call delivers the reply and ends the dispatch once, and a dispatch the
// harness itself rejects counts as finished.

import (
	"encoding/json"
	"testing"

	"mosaic-agent-test/internal/domain"
	"mosaic-agent-test/internal/harness/claudecode"
)

const claudeReply = `{"status_code":"SUCCESS"}`

func claudeJSON(t *testing.T, v map[string]any) []byte {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatalf("marshal payload: %v", err)
	}
	return b
}

func claudeToolPayload(t *testing.T, event, agentType, token string) []byte {
	t.Helper()
	prompt := claudeJSON(t, map[string]any{
		"agent_instance_id": agentType + "#1", "run_id": "run-1", "task_description": "do the work",
		"input_artifacts": []string{}, "output_artifacts": []string{},
	})
	return claudeJSON(t, map[string]any{
		"hook_event_name": event, "session_id": "sess-1", "tool_name": "Agent", "tool_use_id": token,
		"tool_input": map[string]any{"subagent_type": agentType, "prompt": string(prompt)},
	})
}

func claudeHarness(t *testing.T, registry domain.StubRegistry) testHarness {
	t.Helper()
	state := baseState()
	h := newHarness(t, state, registry)
	h.Config.Adapter = claudecode.New(claudecode.Options{})
	provePluginActive(t, &h)
	return h
}

func claudeRun(t *testing.T, h testHarness, phase domain.InterceptionPhase, native []byte) map[string]any {
	t.Helper()
	reply, code, diag := run(t, h.Config, phase, native)
	if code != 0 {
		t.Fatalf("%s exit code %d: %s", phase, code, diag)
	}
	var out map[string]any
	if err := json.Unmarshal(reply, &out); err != nil {
		t.Fatalf("%s reply %q is not JSON: %v", phase, reply, err)
	}
	return out
}

func claudeEnds(t *testing.T, h testHarness) []domain.LogRecord {
	t.Helper()
	var ends []domain.LogRecord
	for _, r := range readLog(t, h.Log) {
		if r.Kind == domain.RecordEnd {
			ends = append(ends, r)
		}
	}
	return ends
}

func TestRun_ClaudeDirect_ReleaseDeliversTheReplyAndEndsTheDispatch(t *testing.T) {
	h := claudeHarness(t, shellRegistry(shellStub("Worker", 1, claudeReply)))
	h.Config.Registry.Stubs[0].Match.Identity.ToolName = domain.DispatchToolName

	claudeRun(t, h, domain.PhasePre, claudeToolPayload(t, "PreToolUse", "Worker", "toolu_A"))
	delivered := claudeRun(t, h, domain.PhaseRelease, claudeJSON(t, map[string]any{
		"tool_use_id": "toolu_A", "agent_id": "agent-1", "agent_type": "Worker",
	}))
	if delivered["decision"] != "deliver" || delivered["reply"] != claudeReply {
		t.Errorf("release answer = %v, want deliver %q", delivered, claudeReply)
	}
	ends := claudeEnds(t, h)
	if len(ends) != 1 || ends[0].Finish != domain.FinishDelivered || ends[0].CorrelationToken != "toolu_A" {
		t.Errorf("end records = %+v, want one delivery of toolu_A", ends)
	}
	for _, r := range readLog(t, h.Log) {
		if r.Kind == domain.RecordRun || r.Kind == domain.RecordError {
			t.Errorf("unexpected record: %+v", r)
		}
	}
}

func TestRun_ClaudeDirect_UnknownAgentWithGenericResponseFailsNativelyAndFinishes(t *testing.T) {
	h := claudeHarness(t, domain.StubRegistry{
		SchemaVersion: 1, TestID: "example",
		OnUnmatched:     domain.UnmatchedGenericResponse,
		GenericResponse: json.RawMessage(claudeReply),
	})

	pre := claudeRun(t, h, domain.PhasePre, claudeToolPayload(t, "PreToolUse", "no-such-agent", "toolu_A"))
	claudeRun(t, h, domain.PhaseDispatchFailed, claudeToolPayload(t, "PostToolUseFailure", "no-such-agent", "toolu_A"))

	if len(pre) != 0 {
		t.Errorf("pre answer = %v, want the neutral reply so the harness rejects the agent itself", pre)
	}
	ends := claudeEnds(t, h)
	if len(ends) != 1 || ends[0].Finish != domain.FinishHarnessFailed {
		t.Errorf("end records = %+v, want one harness failure", ends)
	}
}
