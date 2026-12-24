package interceptor_test

// Shared fixtures for the direct delivery shell tests. directAdapter answers
// with the outcome's reply in a field of its own, whatever the outcome kind, so
// that a reply leaking into a refusal or a wait is visible to assertions.

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"testing"
	"time"

	"mosaic-agent-test/internal/domain"
	"mosaic-agent-test/internal/harness/fake"
	"mosaic-agent-test/internal/interceptor"
)

type directAdapter struct{ *fake.Adapter }

type directWire struct {
	Kind  string `json:"kind"`
	Reply string `json:"reply,omitempty"`
	Token string `json:"token"`
}

func (a directAdapter) TranslateOutcome(o domain.InterceptionOutcome, _ domain.InterceptedCall) ([]byte, error) {
	return json.Marshal(directWire{Kind: string(o.Kind), Reply: o.Reply, Token: o.CorrelationToken})
}

func newDirectHarness(t *testing.T, state domain.RunState, registry domain.StubRegistry) testHarness {
	t.Helper()
	h := newHarness(t, state, registry)
	h.Config.Adapter = directAdapter{h.Adapter}
	return h
}

func workerIdentity(name string) domain.CollaboratorIdentity {
	return domain.CollaboratorIdentity{ToolName: "Task", AgentIdentity: name}
}

func shellStub(name string, invocation int, response string) domain.Stub {
	return domain.Stub{
		Match:    domain.StubMatch{Identity: workerIdentity(name), Invocation: invocation},
		Response: json.RawMessage(response),
	}
}

func shellRegistry(stubs ...domain.Stub) domain.StubRegistry {
	return domain.StubRegistry{SchemaVersion: 1, TestID: "example", OnUnmatched: domain.UnmatchedHalt, Stubs: stubs}
}

func tokenPayload(token string) []byte {
	b, _ := json.Marshal(map[string]string{"token": token})
	return b
}

// hookWriter calls onWrite at the moment the reply is written.
type hookWriter struct {
	buf     bytes.Buffer
	onWrite func()
}

func (w *hookWriter) Write(p []byte) (int, error) {
	if w.onWrite != nil {
		w.onWrite()
	}
	return w.buf.Write(p)
}

func runInto(cfg interceptor.Config, phase domain.InterceptionPhase, native []byte, out io.Writer) int {
	cfg.Phase = phase
	cfg.In = bytes.NewReader(native)
	cfg.Out = out
	cfg.Diag = io.Discard
	return interceptor.Run(context.Background(), cfg)
}

// call runs one interception and decodes the reply. It is safe to use from a
// goroutine: failures are reported with Errorf.
func call(t *testing.T, cfg interceptor.Config, phase domain.InterceptionPhase, native []byte) directWire {
	t.Helper()
	var out bytes.Buffer
	if code := runInto(cfg, phase, native, &out); code != 0 {
		t.Errorf("%s: exit code %d, want 0", phase, code)
	}
	var w directWire
	if err := json.Unmarshal(out.Bytes(), &w); err != nil {
		t.Errorf("%s: reply %q is not JSON: %v", phase, out.Bytes(), err)
	}
	return w
}

func preCall(t *testing.T, cfg interceptor.Config, name, token string) directWire {
	t.Helper()
	return call(t, cfg, domain.PhasePre, encodePre(t, workerIdentity(name), token, name+"#1", "do work"))
}

func releaseCall(t *testing.T, cfg interceptor.Config, token string) directWire {
	t.Helper()
	return call(t, cfg, domain.PhaseRelease, tokenPayload(token))
}

func endsByToken(t *testing.T, h testHarness) map[string][]domain.LogRecord {
	t.Helper()
	out := map[string][]domain.LogRecord{}
	for _, r := range readLog(t, h.Log) {
		if r.Kind == domain.RecordEnd {
			out[r.CorrelationToken] = append(out[r.CorrelationToken], r)
		}
	}
	return out
}

// markStopped leaves the sandbox as an early stop does: the sentinel file and
// the flag in the run state.
func markStopped(t *testing.T, h testHarness) {
	t.Helper()
	sentinel := filepath.Join(h.ControlDir, domain.EarlyExitSentinelName)
	if err := os.WriteFile(sentinel, nil, 0o644); err != nil {
		t.Fatalf("writing sentinel: %v", err)
	}
	if _, err := h.Store.Update(func(s domain.RunState) (domain.RunState, error) {
		s.EarlyExitTriggered = true
		return s, nil
	}); err != nil {
		t.Fatalf("Update: %v", err)
	}
}

// waitingState is a run state holding accepted dispatches that are not finished.
func waitingState(tokens ...string) domain.RunState {
	state := baseState()
	for i, token := range tokens {
		state.Dispatches = append(state.Dispatches, domain.TrackedDispatch{
			Seq: i + 1, CorrelationToken: token, Identity: workerIdentity("worker"),
			State: domain.DispatchWaiting, StartedAt: time.Date(2026, 8, 7, 12, 0, 0, 0, time.UTC),
			Reply: `"held"`,
		})
	}
	state.SequenceCounter = len(tokens)
	return state
}
