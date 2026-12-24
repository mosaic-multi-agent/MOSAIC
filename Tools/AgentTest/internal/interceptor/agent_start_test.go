package interceptor_test

// Tests for the interceptor shell's handling of PhaseAgentStart. An agent start
// only observes: the shell exits 0, answers passthrough, leaves every
// dispatch as it was, and contains a payload it cannot read.

import (
	"encoding/json"
	"testing"

	"mosaic-agent-test/internal/domain"
)

// encodeAgentStart builds a fake-adapter agent-start wire payload. The fake
// adapter's wire shape carries a phase, an agentID, and no token: the
// agent-start event is not a tool-use hook and does not carry a correlation
// token.
func encodeAgentStart(t *testing.T, agentID string) []byte {
	t.Helper()
	type wireAgentStart struct {
		Phase   string `json:"phase"`
		AgentID string `json:"agent_id"`
	}
	b, err := json.Marshal(wireAgentStart{Phase: string(domain.PhaseAgentStart), AgentID: agentID})
	if err != nil {
		t.Fatalf("encodeAgentStart: marshal failed: %v", err)
	}
	return b
}

// --- PhaseAgentStart always exits 0 and always replies ---

func TestRun_AgentStart_ExitsZero(t *testing.T) {
	state := waitingState("corr-token-1")

	h := newHarness(t, state, domain.StubRegistry{OnUnmatched: domain.UnmatchedHalt})

	native := encodeAgentStart(t, "agent-abc")
	_, exitCode, _ := run(t, h.Config, domain.PhaseAgentStart, native)

	if exitCode != 0 {
		t.Fatalf("Run(PhaseAgentStart) returned exit code %d, want 0 — agent-start must always exit 0", exitCode)
	}
}

func TestRun_AgentStart_AlwaysWritesDecodableReply(t *testing.T) {
	state := waitingState("corr-token-1")

	h := newHarness(t, state, domain.StubRegistry{OnUnmatched: domain.UnmatchedHalt})

	native := encodeAgentStart(t, "agent-abc")
	reply, exitCode, _ := run(t, h.Config, domain.PhaseAgentStart, native)

	if exitCode != 0 {
		t.Fatalf("Run(PhaseAgentStart) exit code %d", exitCode)
	}
	if len(reply) == 0 {
		t.Fatal("Run(PhaseAgentStart): empty reply; the shell must always write a reply")
	}
	got := decodeReply(t, reply)
	if got.Kind != "passthrough" {
		t.Errorf("Run(PhaseAgentStart): reply Kind = %q, want %q — agent-start is observation only", got.Kind, "passthrough")
	}
}

func TestRun_AgentStart_ReplyIsPassthrough(t *testing.T) {
	state := waitingState("corr-token-1")

	h := newHarness(t, state, domain.StubRegistry{OnUnmatched: domain.UnmatchedHalt})

	native := encodeAgentStart(t, "agent-abc")
	reply, _, _ := run(t, h.Config, domain.PhaseAgentStart, native)
	got := decodeReply(t, reply)

	if got.Kind == "halt" {
		t.Errorf("Run(PhaseAgentStart): reply is halt; agent-start must never halt — it is an observation-only phase")
	}
	if got.Kind == "substitute" {
		t.Errorf("Run(PhaseAgentStart): reply is substitute; agent-start must never substitute — it is an observation-only phase")
	}
	if got.Kind != "passthrough" {
		t.Errorf("Run(PhaseAgentStart): reply Kind = %q, want %q", got.Kind, "passthrough")
	}
}

// --- failure containment for PhaseAgentStart -----------------

func TestRun_AgentStart_MalformedPayload_IsContained(t *testing.T) {
	h := newHarness(t, waitingState("corr-token-1"), domain.StubRegistry{OnUnmatched: domain.UnmatchedHalt})
	malformed := []byte(`not json at all`)

	reply, exitCode, diag := run(t, h.Config, domain.PhaseAgentStart, malformed)
	assertContained(t, exitCode, reply, diag)

	assertStillWaiting(t, h)
}

func TestRun_AgentStart_LeavesTheOpenDispatchAsItWas(t *testing.T) {
	h := newHarness(t, waitingState("corr-token-1"), domain.StubRegistry{OnUnmatched: domain.UnmatchedHalt})

	_, exitCode, _ := run(t, h.Config, domain.PhaseAgentStart, encodeAgentStart(t, "agent-xyz789"))

	if exitCode != 0 {
		t.Fatalf("Run(PhaseAgentStart) exit code %d", exitCode)
	}
	assertStillWaiting(t, h)
}

// assertStillWaiting checks that the one open dispatch was neither finished
// nor recorded as finished.
func assertStillWaiting(t *testing.T, h testHarness) {
	t.Helper()
	dispatches := readState(t, h.Store).Dispatches
	if len(dispatches) != 1 || dispatches[0].State != domain.DispatchWaiting {
		t.Errorf("Dispatches = %+v, want the one dispatch still waiting", dispatches)
	}
	if ends := endsByToken(t, h); len(ends) != 0 {
		t.Errorf("end records = %+v, want none", ends)
	}
}
