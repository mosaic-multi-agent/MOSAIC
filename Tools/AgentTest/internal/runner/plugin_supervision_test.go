package runner_test

// Supervision of a harness that reports its plugin: a run whose plugin is not
// active is stopped, its cause is recorded as a failure of the tool, and the
// run is left out of pass rates.

import (
	"context"
	"errors"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"mosaic-agent-test/internal/domain"
	"mosaic-agent-test/internal/evaluate"
	"mosaic-agent-test/internal/runner"
)

// reportingAdapter adds a scripted plugin report to the stub adapter.
type reportingAdapter struct {
	*stubAdapter

	mu     sync.Mutex
	asked  int
	status func(call int) (domain.PluginStatus, error)
}

func (a *reportingAdapter) PluginStatus(context.Context, domain.Sandbox) (domain.PluginStatus, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.asked++
	return a.status(a.asked)
}

func fixedStatus(state domain.PluginState, cause string) func(int) (domain.PluginStatus, error) {
	return func(int) (domain.PluginStatus, error) {
		return domain.PluginStatus{State: state, Cause: cause}, nil
	}
}

// superviseRun runs one attempt with the given report and subject, returning
// the evidence the evaluator saw beside the result.
func superviseRun(t *testing.T, h *harness, status func(int) (domain.PluginStatus, error)) (domain.TestResult, domain.RunEvidence) {
	t.Helper()
	h.Deps.Adapter = &reportingAdapter{stubAdapter: h.Adapter, status: status}
	var evidence domain.RunEvidence

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	result, err := runner.Run(ctx, h.Deps, newRequest("plugin"), func(ev domain.RunEvidence) domain.TestResult {
		evidence = ev
		return evaluate.Evaluate(ev)
	})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	return result, evidence
}

// runUntilStopped is a subject that only ends when it is terminated. It moves
// the runner's clock along while it waits.
func runUntilStopped(h *harness) func(context.Context, domain.SpawnPlan) (domain.SubjectResult, error) {
	return func(ctx context.Context, _ domain.SpawnPlan) (domain.SubjectResult, error) {
		for ctx.Err() == nil {
			time.Sleep(20 * time.Millisecond)
			h.Clock.Advance(20 * time.Millisecond)
		}
		return domain.SubjectResult{Disposition: domain.DispositionTimedOut}, ctx.Err()
	}
}

func faultCausesOf(ev domain.RunEvidence) []string {
	var causes []string
	for _, r := range ev.Records {
		if r.Kind == domain.RecordRun && r.Event == domain.RunEventInfrastructureFault {
			causes = append(causes, r.Detail)
		}
	}
	return causes
}

func assertInfrastructureStop(t *testing.T, result domain.TestResult, ev domain.RunEvidence, wantCause string) {
	t.Helper()
	if got := result.SubjectResult.Disposition; got != domain.DispositionInfrastructureStop {
		t.Errorf("disposition = %q, want %q", got, domain.DispositionInfrastructureStop)
	}
	causes := strings.Join(faultCausesOf(ev), "\n")
	if !strings.Contains(causes, wantCause) {
		t.Errorf("fault causes = %q, want one naming %q", causes, wantCause)
	}
	if got := evaluate.ExclusionOf(result); got != domain.ExclusionInfrastructure {
		t.Errorf("exclusion = %q, want %q", got, domain.ExclusionInfrastructure)
	}
}

func TestRun_InactivePlugin_StopsTheRunAsAnInfrastructureFailure(t *testing.T) {
	h := newHarness(t)
	h.Launcher.launchFn = runUntilStopped(h)

	result, ev := superviseRun(t, h, fixedStatus(domain.PluginInactive, "plugin did not attach"))

	assertInfrastructureStop(t, result, ev, "plugin did not attach")
}

func TestRun_PluginWithoutProofPastTheActivationLimit_StopsTheRun(t *testing.T) {
	h := newHarness(t)
	h.Deps.PluginActivationLimit = 300 * time.Millisecond
	h.Launcher.launchFn = runUntilStopped(h)

	result, ev := superviseRun(t, h, fixedStatus(domain.PluginPending, ""))

	assertInfrastructureStop(t, result, ev, "plugin")
}

func TestRun_StopFile_StopsTheRunAndNamesItsCause(t *testing.T) {
	h := newHarness(t)
	wait := runUntilStopped(h)
	h.Launcher.launchFn = func(ctx context.Context, plan domain.SpawnPlan) (domain.SubjectResult, error) {
		// The file appears only after the run has been checked a few times.
		select {
		case <-ctx.Done():
		case <-time.After(3 * runner.SentinelPollInterval):
		}
		path := h.Adapter.lastProvisionReq.Sandbox.InfrastructureStopPath()
		if err := os.WriteFile(path, []byte("dispatch refused: plugin is broken"), 0o644); err != nil {
			return domain.SubjectResult{}, err
		}
		return wait(ctx, plan)
	}

	result, ev := superviseRun(t, h, fixedStatus(domain.PluginActive, ""))

	assertInfrastructureStop(t, result, ev, "plugin is broken")
}

// A subject that ends by itself before the plugin ever proved itself is a
// failure of the tool all the same.
func TestRun_PluginNotActiveAfterTheRun_IsAFault(t *testing.T) {
	cases := map[string]func(int) (domain.PluginStatus, error){
		"no proof": fixedStatus(domain.PluginPending, ""),
		"unreadable": func(int) (domain.PluginStatus, error) {
			return domain.PluginStatus{}, errors.New("plugin marker unreadable")
		},
	}
	for name, status := range cases {
		t.Run(name, func(t *testing.T) {
			h := newHarness(t)

			result, ev := superviseRun(t, h, status)

			if len(faultCausesOf(ev)) == 0 {
				t.Error("no fault recorded")
			}
			if got := evaluate.ExclusionOf(result); got != domain.ExclusionInfrastructure {
				t.Errorf("exclusion = %q, want %q", got, domain.ExclusionInfrastructure)
			}
		})
	}
}

func TestRun_SubjectThatNeverStarted_StaysASpawnFailure(t *testing.T) {
	h := newHarness(t)
	h.Launcher.launchFn = func(context.Context, domain.SpawnPlan) (domain.SubjectResult, error) {
		return domain.SubjectResult{Disposition: domain.DispositionSpawnFailed}, nil
	}

	result, ev := superviseRun(t, h, fixedStatus(domain.PluginPending, ""))

	if causes := faultCausesOf(ev); len(causes) != 0 {
		t.Errorf("fault causes = %v, want none", causes)
	}
	if got := evaluate.ExclusionOf(result); got != domain.ExclusionSpawnFailed {
		t.Errorf("exclusion = %q, want %q", got, domain.ExclusionSpawnFailed)
	}
}

// completesAfter is a subject that ends by itself after d, moving the runner's
// clock along while it runs.
func completesAfter(h *harness, d time.Duration) func(context.Context, domain.SpawnPlan) (domain.SubjectResult, error) {
	return func(ctx context.Context, _ domain.SpawnPlan) (domain.SubjectResult, error) {
		end := time.Now().Add(d)
		for time.Now().Before(end) {
			if ctx.Err() != nil {
				return domain.SubjectResult{Disposition: domain.DispositionTimedOut}, ctx.Err()
			}
			time.Sleep(20 * time.Millisecond)
			h.Clock.Advance(20 * time.Millisecond)
		}
		return domain.SubjectResult{Disposition: domain.DispositionCompleted}, nil
	}
}

// statusThen reports first for the first n calls and later afterwards.
func statusThen(n int, first, later domain.PluginStatus) func(int) (domain.PluginStatus, error) {
	return func(call int) (domain.PluginStatus, error) {
		if call <= n {
			return first, nil
		}
		return later, nil
	}
}

func assertLeftAlone(t *testing.T, result domain.TestResult, ev domain.RunEvidence) {
	t.Helper()
	if got := result.SubjectResult.Disposition; got != domain.DispositionCompleted {
		t.Errorf("disposition = %q, want %q", got, domain.DispositionCompleted)
	}
	if causes := faultCausesOf(ev); len(causes) != 0 {
		t.Errorf("fault causes = %v, want none", causes)
	}
}

func TestRun_PluginThatProvesItselfInTime_IsLeftAlone(t *testing.T) {
	h := newHarness(t)
	h.Deps.PluginActivationLimit = 3 * time.Second
	h.Launcher.launchFn = completesAfter(h, 3*runner.SentinelPollInterval)

	result, ev := superviseRun(t, h, statusThen(1,
		domain.PluginStatus{State: domain.PluginPending}, domain.PluginStatus{State: domain.PluginActive}))

	assertLeftAlone(t, result, ev)
}

// With no limit set the default applies, which a plugin that is still attaching
// after a few checks is well within.
func TestRun_UnsetActivationLimit_AllowsABrieflyPendingPlugin(t *testing.T) {
	h := newHarness(t)
	h.Launcher.launchFn = completesAfter(h, 4*runner.SentinelPollInterval)

	result, ev := superviseRun(t, h, statusThen(2,
		domain.PluginStatus{State: domain.PluginPending}, domain.PluginStatus{State: domain.PluginActive}))

	assertLeftAlone(t, result, ev)
}

func TestRun_PluginTurningInactiveLater_StopsTheRun(t *testing.T) {
	h := newHarness(t)
	h.Launcher.launchFn = runUntilStopped(h)

	result, ev := superviseRun(t, h, statusThen(2,
		domain.PluginStatus{State: domain.PluginActive},
		domain.PluginStatus{State: domain.PluginInactive, Cause: "plugin detached"}))

	assertInfrastructureStop(t, result, ev, "plugin detached")
}
