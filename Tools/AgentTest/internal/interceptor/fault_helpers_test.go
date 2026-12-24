package interceptor_test

// Shared fixtures for the fail-closed tests: an adapter wrapper that records
// the outcomes the shell asked it to translate, and fault-record assertions.

import (
	"errors"
	"strings"
	"sync"
	"testing"

	"mosaic-agent-test/internal/domain"
	"mosaic-agent-test/internal/invlog"
)

// refusalText is what a subject is told when the test tool itself fails.
const refusalText = "This operation could not be completed."

// outcomeRecorder records every outcome handed to the wrapped adapter. When
// failOn matches an outcome, translating it fails instead; "*" fails them all.
type outcomeRecorder struct {
	domain.HarnessAdapter

	mu       sync.Mutex
	outcomes []domain.InterceptionOutcome
	failOn   domain.OutcomeKind
}

func (r *outcomeRecorder) TranslateOutcome(o domain.InterceptionOutcome, c domain.InterceptedCall) ([]byte, error) {
	if r.failOn == "*" || (r.failOn != "" && o.Kind == r.failOn) {
		return nil, errors.New("planted translation failure")
	}
	r.mu.Lock()
	r.outcomes = append(r.outcomes, o)
	r.mu.Unlock()
	return r.HarnessAdapter.TranslateOutcome(o, c)
}

func (r *outcomeRecorder) last(t *testing.T) domain.InterceptionOutcome {
	t.Helper()
	r.mu.Lock()
	defer r.mu.Unlock()
	if len(r.outcomes) == 0 {
		t.Fatal("the shell translated no outcome at all")
	}
	return r.outcomes[len(r.outcomes)-1]
}

func record(h *testHarness) *outcomeRecorder {
	r := &outcomeRecorder{HarnessAdapter: h.Config.Adapter}
	h.Config.Adapter = r
	return r
}

// assertContained checks that a failed observation-only call still gets a
// decodable answer, exits 0 and leaves a diagnostic.
func assertContained(t *testing.T, exitCode int, reply, diag []byte) {
	t.Helper()
	if exitCode != 0 {
		t.Fatalf("Run returned exit code %d, want 0", exitCode)
	}
	if got := decodeReply(t, reply); got.Kind == "" {
		t.Fatal("expected a valid outcome kind in the neutral reply")
	}
	if len(diag) == 0 {
		t.Error("expected a diagnostic to be written to Config.Diag")
	}
}

// assertRefusal checks that the last answer is a neutral infrastructure
// refusal, so the call can never reach a real subagent.
func assertRefusal(t *testing.T, r *outcomeRecorder, reply []byte, exitCode int) {
	t.Helper()
	if exitCode != 0 {
		t.Fatalf("exit code = %d, want 0 for a well-formed answer", exitCode)
	}
	if got := decodeReply(t, reply); got.Kind != "halt" {
		t.Fatalf("reply Kind = %q, want %q: a tool failure must refuse the dispatch", got.Kind, "halt")
	}
	o := r.last(t)
	if o.HaltReason != domain.HaltInfrastructure {
		t.Errorf("HaltReason = %q, want %q", o.HaltReason, domain.HaltInfrastructure)
	}
	if o.Message != refusalText {
		t.Errorf("refusal Message = %q, want the neutral text %q", o.Message, refusalText)
	}
	if o.Reply != "" {
		t.Errorf("refusal carries a reply %q", o.Reply)
	}
}

// faultRecords returns the infrastructure fault records of log.
func faultRecords(t *testing.T, log invlog.Log) []domain.LogRecord {
	t.Helper()
	var out []domain.LogRecord
	for _, rec := range readLog(t, log) {
		if rec.Kind == domain.RecordRun && rec.Event == domain.RunEventInfrastructureFault {
			out = append(out, rec)
		}
	}
	return out
}

// assertFault checks that exactly one fault was recorded and that its cause
// names every one of words.
func assertFault(t *testing.T, log invlog.Log, words ...string) domain.LogRecord {
	t.Helper()
	faults := faultRecords(t, log)
	if len(faults) != 1 {
		t.Fatalf("infrastructure fault records = %+v, want exactly 1", faults)
	}
	if faults[0].Detail == "" {
		t.Error("fault record has no cause")
	}
	for _, w := range words {
		if !strings.Contains(strings.ToLower(faults[0].Detail), strings.ToLower(w)) {
			t.Errorf("fault cause = %q, want it to mention %q", faults[0].Detail, w)
		}
	}
	return faults[0]
}

// failingLog fails the first failures appends, then behaves normally.
type failingLog struct {
	invlog.Log
	mu       sync.Mutex
	failures int
}

func (l *failingLog) Append(records ...domain.LogRecord) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.failures > 0 {
		l.failures--
		return errors.New("planted append failure")
	}
	return l.Log.Append(records...)
}
