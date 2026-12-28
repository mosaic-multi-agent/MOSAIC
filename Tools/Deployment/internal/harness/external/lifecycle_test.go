package external_test

// Tests for the life of a module process: keeping the first cause, starting afresh after
// Close, and shutting down through stdin.

import (
	"errors"
	"testing"
	"time"

	"mosaic-deploy/internal/domain"
	"mosaic-deploy/internal/harness/external"
)

// assertSameCause verifies that later requests of every kind report the first failure.
func assertSameCause(t *testing.T, m domain.HarnessModule, first error, method string) {
	t.Helper()
	for _, later := range []string{"tools", "target_path", "hook_plan"} {
		err := moduleCalls[later](m)

		requireRequestError(t, err, method)
		if err.Error() != first.Error() {
			t.Errorf("request %q reports %q, want the first cause %q", later, err, first)
		}
	}
}

func TestLifecycle_AfterFailure_LaterRequestsReportFirstCause(t *testing.T) {
	cases := []struct {
		name    string
		spec    faultSpec
		timeout time.Duration
		kind    error
	}{
		{"crash", faultSpec{On: "frontmatter", Fault: "crash", ExitCode: faultExit}, callTimeout, external.ErrNonZeroExit},
		{"exit code 0", faultSpec{On: "frontmatter", Fault: "crash"}, callTimeout, external.ErrEmptyResponse},
		{"timeout", faultSpec{On: "frontmatter", Fault: "hang"}, hangTimeout, external.ErrTimeout},
		{"malformed output", faultSpec{On: "frontmatter", Fault: "text"}, callTimeout, external.ErrMalformedResponse},
		{"wrong id", faultSpec{On: "frontmatter", Fault: "wrong-id"}, callTimeout, external.ErrMalformedResponse},
		{"other protocol", faultSpec{On: "frontmatter", Fault: "protocol"}, callTimeout, external.ErrProtocolMismatch},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := newTestFaultModule(t, c.spec)
			m := f.start(t, c.timeout)
			first := moduleCalls["frontmatter"](m)
			requireRequestError(t, first, "frontmatter")
			if !errors.Is(first, c.kind) {
				t.Fatalf("errors.Is(err, %v) = false for: %v", c.kind, first)
			}

			assertSameCause(t, m, first, "frontmatter")

			if got := f.starts(); got != 1 {
				t.Errorf("module processes started = %d, want 1", got)
			}
		})
	}
}

func TestLifecycle_FailureInsideInjection_IsTheCauseOfLaterRequests(t *testing.T) {
	f := newTestFaultModule(t, faultSpec{On: "injections", Fault: "crash", ExitCode: faultExit})
	m := f.start(t, callTimeout)
	m.Injection(domain.InjectionRequest{Name: "HarnessConstraints"})

	err := moduleCalls["tools"](m)

	requireRequestError(t, err, "injections")
	if !errors.Is(err, external.ErrNonZeroExit) {
		t.Errorf("errors.Is(err, ErrNonZeroExit) = false for: %v", err)
	}
	if got := f.starts(); got != 1 {
		t.Errorf("module processes started = %d, want 1", got)
	}
}

func TestLifecycle_CloseAfterFailure_NextRequestStartsFreshModule(t *testing.T) {
	f := newTestFaultModule(t, faultSpec{On: "tools", Fault: "crash", ExitCode: faultExit, OnlyFirst: true})
	m := f.start(t, callTimeout)
	if err := moduleCalls["tools"](m); err == nil {
		t.Fatal("first request: got nil error, want the crash")
	}
	if err := m.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}

	err := moduleCalls["tools"](m)

	if err != nil {
		t.Errorf("request after Close: %v", err)
	}
	if got := f.starts(); got != 2 {
		t.Errorf("module processes started = %d, want 2", got)
	}
}

func TestLifecycle_FailedRestart_IsKeptUntilNextClose(t *testing.T) {
	cases := []struct {
		name string
		spec faultSpec
	}{
		// Only the second process fails, so a restart after the second Close succeeds.
		{"crash", faultSpec{On: "handshake", Fault: "crash", ExitCode: faultExit, FromStart: 2, ToStart: 2}},
		{"error response", faultSpec{On: "handshake", Fault: "error", Code: "internal", Message: "login expired", FromStart: 2, ToStart: 2}},
		{"different id", faultSpec{LaterID: "another-harness", ToStart: 2}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := newTestFaultModule(t, c.spec)
			m := f.start(t, callTimeout)
			if err := m.Close(); err != nil {
				t.Fatalf("Close: %v", err)
			}

			first := moduleCalls["tools"](m)

			requireRequestError(t, first, "handshake")
			assertSameCause(t, m, first, "handshake")
			if got := f.starts(); got != 2 {
				t.Errorf("module processes started = %d, want 2", got)
			}
			if got := m.Ref().ID; got != "fault-harness" {
				t.Errorf("Ref().ID = %q, want the last valid description", got)
			}
			if desc := m.Descriptor(); desc == nil || desc.ID != "fault-harness" {
				t.Errorf("Descriptor() = %+v, want the last valid description", desc)
			}
			f.assertNotRunning(t)

			if err := m.Close(); err != nil {
				t.Fatalf("second Close: %v", err)
			}
			if err := moduleCalls["tools"](m); err != nil {
				t.Errorf("request after the second Close: %v", err)
			}
			if got := f.starts(); got != 3 {
				t.Errorf("module processes started = %d, want 3", got)
			}
		})
	}
}

func TestLifecycle_RefAndDescriptorAfterClose_StartNoProcess(t *testing.T) {
	f := newTestFaultModule(t, faultSpec{})
	m := f.start(t, callTimeout)
	before := m.Ref()
	if err := m.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}

	after := m.Ref()
	desc := m.Descriptor()

	if after != before || desc == nil {
		t.Errorf("Ref() = %+v, Descriptor() = %v; want the last description", after, desc)
	}
	if got := f.starts(); got != 1 {
		t.Errorf("module processes started = %d, want 1", got)
	}
}

func TestLifecycle_Close_LetsModuleExitByItself(t *testing.T) {
	f := newTestFaultModule(t, faultSpec{OnEOF: "slow-exit"})
	m := f.start(t, callTimeout)

	err := m.Close()

	if err != nil {
		t.Errorf("Close: %v", err)
	}
	if !f.exitedCleanly() {
		t.Error("module was not given the chance to exit after its stdin closed")
	}
	f.assertNotRunning(t)
}

func TestLifecycle_Close_EndsModuleIgnoringEndOfStdin(t *testing.T) {
	f := newTestFaultModule(t, faultSpec{OnEOF: "ignore"})
	m := f.start(t, callTimeout)
	started := time.Now()

	err := m.Close()

	if err != nil {
		t.Errorf("Close: %v", err)
	}
	// The grace period is short (3 seconds); the margin covers a busy machine.
	if elapsed := time.Since(started); elapsed > 15*time.Second {
		t.Errorf("Close took %v", elapsed)
	}
	f.assertNotRunning(t)
}
