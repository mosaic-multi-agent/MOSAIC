package interceptor_test

// The shell signals the early stop only once dispatches 1 to N have all
// finished, and only after the completing reply has been written.

import (
	"path/filepath"
	"testing"

	"mosaic-agent-test/internal/domain"
)

func TestDirectRoute_BurstStopsOnlyAfterItsLastReply(t *testing.T) {
	state := baseState()
	state.EarlyExitThreshold = 3
	h := newDirectHarness(t, state, shellRegistry(
		shellStub("worker", 1, shellReply),
		shellStub("worker", 2, shellReply),
		shellStub("worker", 3, shellReply),
	))
	sentinel := filepath.Join(h.ControlDir, domain.EarlyExitSentinelName)
	for _, token := range []string{"a", "b", "c"} {
		preCall(t, h.Config, "worker", token)
	}

	for _, token := range []string{"c", "b"} {
		if got := releaseCall(t, h.Config, token); got.Kind != "deliver" {
			t.Fatalf("release %s = %+v, want deliver", token, got)
		}
		if fileExists(sentinel) {
			t.Fatalf("release %s stopped the run with dispatch 1 unfinished", token)
		}
	}
	sentinelAtAnswer := false
	out := &hookWriter{onWrite: func() { sentinelAtAnswer = fileExists(sentinel) }}
	runInto(h.Config, domain.PhaseRelease, tokenPayload("a"), out)

	if sentinelAtAnswer {
		t.Errorf("stop signal was written before the reply")
	}
	if !fileExists(sentinel) {
		t.Errorf("delivering the last reply did not stop the run")
	}
}
