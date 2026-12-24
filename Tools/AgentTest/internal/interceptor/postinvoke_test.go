package interceptor_test

// The post call of a dispatch only observes: the reply reaches the subject
// through the release call, so post finishes nothing and records nothing.

import (
	"testing"

	"mosaic-agent-test/internal/domain"
)

func TestRun_PostInvocation_PassesThroughAndLeavesTheDispatchOpen(t *testing.T) {
	h := newDirectHarness(t, waitingState("corr-1"), shellRegistry())

	reply, exitCode, _ := run(t, h.Config, domain.PhasePost, encodePost(t, workerIdentity("worker"), "corr-1"))

	if exitCode != 0 {
		t.Fatalf("Run returned exit code %d, want 0", exitCode)
	}
	if got := decodeReply(t, reply); got.Kind != "passthrough" || got.Token != "corr-1" {
		t.Errorf("reply = kind %q token %q, want passthrough for corr-1", got.Kind, got.Token)
	}
	dispatches := readState(t, h.Store).Dispatches
	if len(dispatches) != 1 || dispatches[0].State != domain.DispatchWaiting {
		t.Errorf("Dispatches = %+v, want the one dispatch still waiting", dispatches)
	}
	if records := readLog(t, h.Log); len(records) != 0 {
		t.Errorf("log records = %+v, want none", records)
	}
}
