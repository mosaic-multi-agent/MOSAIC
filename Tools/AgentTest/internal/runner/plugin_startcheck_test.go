package runner_test

// The start check: for a plan that says the plugin proves itself before the
// subject's first output, the run is stopped at the first output line unless
// the plugin is active then.

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"mosaic-agent-test/internal/domain"
	"mosaic-agent-test/internal/runner"
)

// shortLife ends a subject before the plugin would be polled for the first time,
// so that only a check made at its first line can stop it.
const shortLife = runner.SentinelPollInterval * 4 / 5

// startSubject is a subject that writes its first line at once and ends by
// itself after its life, unless it is terminated before.
type startSubject struct {
	ended      atomic.Bool
	terminated atomic.Bool
	// stopped is the disposition reported when the run is stopped.
	stopped domain.RunDisposition
	life    time.Duration
}

func newStartSubject(stopped domain.RunDisposition) *startSubject {
	return &startSubject{stopped: stopped, life: shortLife}
}

func (s *startSubject) launch(ctx context.Context, plan domain.SpawnPlan) (domain.SubjectResult, error) {
	defer s.ended.Store(true)
	if plan.OnFirstOutput != nil {
		plan.OnFirstOutput()
	}
	select {
	case <-ctx.Done():
		s.terminated.Store(true)
		return domain.SubjectResult{Disposition: s.stopped}, ctx.Err()
	case <-time.After(s.life):
		return domain.SubjectResult{Disposition: domain.DispositionCompleted}, nil
	}
}

func assertTerminated(t *testing.T, s *startSubject, want bool) {
	t.Helper()
	if got := s.terminated.Load(); got != want {
		t.Errorf("subject terminated = %v, want %v", got, want)
	}
}

// whileRunning reports atStart as long as the subject runs and an active plugin
// afterwards, so that the check made after the run finds nothing.
func (s *startSubject) whileRunning(atStart func() (domain.PluginStatus, error)) func(int) (domain.PluginStatus, error) {
	return func(int) (domain.PluginStatus, error) {
		if s.ended.Load() {
			return domain.PluginStatus{State: domain.PluginActive}, nil
		}
		return atStart()
	}
}

func reportOf(state domain.PluginState, cause string) func() (domain.PluginStatus, error) {
	return func() (domain.PluginStatus, error) {
		return domain.PluginStatus{State: state, Cause: cause}, nil
	}
}

func newStartCheckHarness(t *testing.T, declared bool) *harness {
	t.Helper()
	h := newHarness(t)
	h.Adapter.plan.PluginProofAtFirstOutput = declared
	// Long enough that a missing proof cannot run into the activation limit.
	h.Deps.PluginActivationLimit = time.Hour
	return h
}

func TestRun_PluginNotActiveAtFirstOutput_StopsTheRun(t *testing.T) {
	cases := map[string]struct {
		status    func() (domain.PluginStatus, error)
		wantCause string
	}{
		"inactive": {reportOf(domain.PluginInactive, "plugin did not attach"), "plugin did not attach"},
		"no proof": {reportOf(domain.PluginPending, ""), "plugin"},
		"unreadable": {func() (domain.PluginStatus, error) {
			return domain.PluginStatus{}, errors.New("marker unreadable")
		}, "plugin"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			h := newStartCheckHarness(t, true)
			subject := newStartSubject(domain.DispositionTimedOut)
			h.Launcher.launchFn = subject.launch

			result, ev := superviseRun(t, h, subject.whileRunning(tc.status))

			assertTerminated(t, subject, true)
			assertInfrastructureStop(t, result, ev, tc.wantCause)
		})
	}
}

// A subject stopped this early may look as if it never started. The run is
// still a failure of the tool, not of the spawn.
func TestRun_StartCheckStop_IsNotASpawnFailure(t *testing.T) {
	h := newStartCheckHarness(t, true)
	subject := newStartSubject(domain.DispositionSpawnFailed)
	h.Launcher.launchFn = subject.launch

	result, ev := superviseRun(t, h, subject.whileRunning(reportOf(domain.PluginInactive, "plugin did not attach")))

	assertTerminated(t, subject, true)
	assertInfrastructureStop(t, result, ev, "plugin did not attach")
}

// Once the first line has arrived, a plugin without proof is not waited for,
// even if it was active at that line.
func TestRun_PluginPendingAfterActiveAtFirstOutput_StopsTheRun(t *testing.T) {
	h := newStartCheckHarness(t, true)
	subject := newStartSubject(domain.DispositionTimedOut)
	subject.life = 8 * runner.SentinelPollInterval
	h.Launcher.launchFn = subject.launch
	var reads atomic.Int32

	result, ev := superviseRun(t, h, subject.whileRunning(func() (domain.PluginStatus, error) {
		if reads.Add(1) == 1 {
			return domain.PluginStatus{State: domain.PluginActive}, nil
		}
		return domain.PluginStatus{State: domain.PluginPending}, nil
	}))

	assertTerminated(t, subject, true)
	assertInfrastructureStop(t, result, ev, "plugin")
}

func TestRun_PluginActiveAtFirstOutput_IsLeftAlone(t *testing.T) {
	h := newStartCheckHarness(t, true)
	subject := newStartSubject(domain.DispositionTimedOut)
	h.Launcher.launchFn = subject.launch

	result, ev := superviseRun(t, h, subject.whileRunning(reportOf(domain.PluginActive, "")))

	assertTerminated(t, subject, false)
	assertLeftAlone(t, result, ev)
}

func TestRun_PlanWithoutProofAtFirstOutput_ToleratesAPendingPlugin(t *testing.T) {
	h := newStartCheckHarness(t, false)
	subject := newStartSubject(domain.DispositionTimedOut)
	h.Launcher.launchFn = subject.launch

	result, ev := superviseRun(t, h, subject.whileRunning(reportOf(domain.PluginPending, "")))

	assertTerminated(t, subject, false)
	assertLeftAlone(t, result, ev)
}
