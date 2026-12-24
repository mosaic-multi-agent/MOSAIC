package interceptor_test

// The shell's handling of a terminating decision: the early-exit sentinel the
// supervisor watches for is written when the Nth dispatch finishes, after the
// answer that finishes it, and the cutoff leaves a record in the log. The
// ordering for a delivery and for a burst is covered in direct_route_test.go
// and early_stop_burst_test.go.

import (
	"path/filepath"
	"testing"

	"mosaic-agent-test/internal/domain"
)

// thresholdHarness is a direct harness whose run stops after n dispatches.
func thresholdHarness(t *testing.T, n int) (testHarness, string) {
	t.Helper()
	state := baseState()
	state.EarlyExitThreshold = n
	h := newDirectHarness(t, state, shellRegistry(shellStub("worker", 1, shellReply)))
	return h, filepath.Join(h.ControlDir, domain.EarlyExitSentinelName)
}

func earlyExitRecords(t *testing.T, h testHarness) int {
	t.Helper()
	n := 0
	for _, r := range readLog(t, h.Log) {
		if r.Kind == domain.RecordRun && r.Event == domain.RunEventEarlyExitTriggered {
			n++
		}
	}
	return n
}

func TestRun_Release_AtNthDispatch_RecordsEarlyExitTriggeredInLog(t *testing.T) {
	h, sentinel := thresholdHarness(t, 1)
	preCall(t, h.Config, "worker", "a")

	releaseCall(t, h.Config, "a")

	if !fileExists(sentinel) {
		t.Errorf("delivering the Nth reply did not write the sentinel")
	}
	if got := earlyExitRecords(t, h); got != 1 {
		t.Errorf("early-exit records = %d, want 1", got)
	}
}

func TestRun_Release_BelowThreshold_DoesNotWriteSentinel(t *testing.T) {
	h, sentinel := thresholdHarness(t, 2)
	preCall(t, h.Config, "worker", "a")

	got := releaseCall(t, h.Config, "a")

	if got.Kind != "deliver" {
		t.Fatalf("release = %+v, want deliver", got)
	}
	if fileExists(sentinel) || earlyExitRecords(t, h) != 0 {
		t.Errorf("the run was stopped below the threshold")
	}
}

func TestRun_DispatchFailed_AtNthDispatch_WritesSentinelAfterTheAnswer(t *testing.T) {
	h, sentinel := thresholdHarness(t, 1)
	preCall(t, h.Config, "worker", "a")
	sentinelAtAnswer := false
	out := &hookWriter{onWrite: func() { sentinelAtAnswer = fileExists(sentinel) }}

	code := runInto(h.Config, domain.PhaseDispatchFailed, tokenPayload("a"), out)

	if code != 0 {
		t.Fatalf("Run returned exit code %d, want 0", code)
	}
	if got := decodeReply(t, out.buf.Bytes()); got.Kind != "passthrough" {
		t.Errorf("reply Kind = %q, want passthrough", got.Kind)
	}
	if sentinelAtAnswer {
		t.Errorf("stop signal was written before the answer")
	}
	if !fileExists(sentinel) {
		t.Errorf("the harness failing the Nth dispatch did not stop the run")
	}
}

// A refusal at the pre point is itself the Nth answer: no release follows.
func TestRun_Pre_UnmatchedHalt_AtNthDispatch_WritesSentinelAfterTheAnswer(t *testing.T) {
	h, sentinel := thresholdHarness(t, 1)
	sentinelAtAnswer := false
	out := &hookWriter{onWrite: func() { sentinelAtAnswer = fileExists(sentinel) }}
	native := encodePre(t, workerIdentity("no-stub-identity"), "a", "no-stub-identity#1", "do work")

	code := runInto(h.Config, domain.PhasePre, native, out)

	if code != 0 {
		t.Fatalf("Run returned exit code %d, want 0", code)
	}
	if got := decodeReply(t, out.buf.Bytes()); got.Kind != "halt" {
		t.Errorf("reply Kind = %q, want halt: the unmatched call must be refused", got.Kind)
	}
	if sentinelAtAnswer {
		t.Errorf("stop signal was written before the answer")
	}
	if !fileExists(sentinel) {
		t.Errorf("refusing the Nth dispatch did not stop the run")
	}
}
