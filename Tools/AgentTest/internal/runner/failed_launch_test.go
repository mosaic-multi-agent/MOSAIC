package runner_test

// Tests for what the runner hands on about runs that did not complete: the
// evidence of a timed-out run, the difference between a timeout, an early exit
// and a cancellation, and which runs count as failed launches.

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"

	"mosaic-agent-test/internal/domain"
	"mosaic-agent-test/internal/evaluate"
	"mosaic-agent-test/internal/runner"
	"mosaic-agent-test/internal/workspace"
)

// killedSubject is what a decoder reports for a subject that was cancelled.
func killedSubject(inRetry bool) domain.SubjectResult {
	return domain.SubjectResult{
		Disposition: domain.DispositionSpawnFailed, RawOutput: "partial output",
		Stderr: "partial errors", ExitCode: 1, InProviderRetry: inRetry,
	}
}

func runTimedOut(t *testing.T, inRetry bool) domain.TestResult {
	t.Helper()
	h := newHarness(t)
	h.Launcher.launchFn = func(ctx context.Context, _ domain.SpawnPlan) (domain.SubjectResult, error) {
		<-ctx.Done()
		return killedSubject(inRetry), nil
	}
	req := newRequest("test-timeout")
	timeout := 10 * time.Millisecond
	req.Settings.Timeout = &timeout

	result, err := runner.Run(context.Background(), h.Deps, req, evaluate.Evaluate)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	return result
}

func TestRun_TestTimeout_KeepsTheEvidenceAndDistinguishesProviderRetries(t *testing.T) {
	for name, inRetry := range map[string]bool{"in provider retries": true, "otherwise": false} {
		t.Run(name, func(t *testing.T) {
			result := runTimedOut(t, inRetry)
			sr := result.SubjectResult

			if sr.Disposition != domain.DispositionTimedOut || sr.Cancelled {
				t.Errorf("Disposition/Cancelled = %q/%v, want timed_out and not cancelled", sr.Disposition, sr.Cancelled)
			}
			if sr.RawOutput != "partial output" || sr.Stderr != "partial errors" || sr.ExitCode != 1 {
				t.Errorf("evidence = %q/%q/%d, want the launcher's", sr.RawOutput, sr.Stderr, sr.ExitCode)
			}
			if got := evaluate.IsFailedLaunch(result); got != inRetry {
				t.Errorf("IsFailedLaunch = %v, want %v", got, inRetry)
			}
			if got := result.Verdict == domain.VerdictTimeout; got == inRetry {
				t.Errorf("Verdict = %q with InProviderRetry=%v", result.Verdict, inRetry)
			}
		})
	}
}

func TestRun_CancelledByTheCaller_IsMarkedCancelledAndIsNoFailedLaunch(t *testing.T) {
	h := newHarness(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	h.Launcher.launchFn = func(launchCtx context.Context, _ domain.SpawnPlan) (domain.SubjectResult, error) {
		cancel()
		<-launchCtx.Done()
		return killedSubject(false), nil
	}
	req := newRequest("cancelled-by-caller")
	timeout := time.Minute
	req.Settings.Timeout = &timeout

	result, _ := runner.Run(ctx, h.Deps, req, evaluate.Evaluate)

	if !result.SubjectResult.Cancelled {
		t.Errorf("Cancelled = false, want true")
	}
	if evaluate.IsFailedLaunch(result) {
		t.Errorf("IsFailedLaunch = true for a cancelled run")
	}
}

func TestRun_EarlyExit_IsNotMarkedCancelled(t *testing.T) {
	h := newHarness(t)
	h.Launcher.launchFn = func(ctx context.Context, plan domain.SpawnPlan) (domain.SubjectResult, error) {
		if err := os.WriteFile(plan.EarlyExitSentinel, nil, 0o600); err != nil {
			return domain.SubjectResult{}, err
		}
		<-ctx.Done()
		return killedSubject(false), nil
	}

	result, err := runner.Run(context.Background(), h.Deps, newRequest("early-exit-kept"), evaluate.Evaluate)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}

	if result.SubjectResult.Disposition != domain.DispositionEarlyExit || result.SubjectResult.Cancelled {
		t.Errorf("Disposition/Cancelled = %q/%v, want early_exit and not cancelled",
			result.SubjectResult.Disposition, result.SubjectResult.Cancelled)
	}
	if evaluate.IsFailedLaunch(result) {
		t.Errorf("IsFailedLaunch = true for an early-stopped run")
	}
}

func TestRun_MissingExecutable_ReturnsTheErrorWithAFailedLaunchResult(t *testing.T) {
	h := newHarness(t)
	startErr := errors.New("executable not found")
	h.Launcher.launchFn = func(context.Context, domain.SpawnPlan) (domain.SubjectResult, error) {
		return domain.SubjectResult{
			Disposition: domain.DispositionSpawnFailed, HarnessError: startErr.Error(),
		}, startErr
	}

	result, err := runner.Run(context.Background(), h.Deps, newRequest("missing-exe"), evaluate.Evaluate)

	if !errors.Is(err, startErr) {
		t.Fatalf("Run error = %v, want the start error", err)
	}
	if result.SubjectResult.HarnessError != startErr.Error() || !evaluate.IsFailedLaunch(result) {
		t.Errorf("SubjectResult = %+v, want a failed launch carrying the start error", result.SubjectResult)
	}
}

// uncreatableWorkspace is a workspace manager that cannot create a sandbox.
type uncreatableWorkspace struct{ workspace.Manager }

func (uncreatableWorkspace) Create(domain.RunKey) (domain.Sandbox, error) {
	return domain.Sandbox{}, errors.New("no sandbox")
}

func TestRun_SetupFailure_IsNoFailedLaunch(t *testing.T) {
	cases := map[string]func(*harness){
		"sandbox creation": func(h *harness) { h.Deps.Workspaces = uncreatableWorkspace{h.Deps.Workspaces} },
		"provisioning":     func(h *harness) { h.Adapter.provisionErr = errors.New("provisioning failed") },
		"spawn plan":       func(h *harness) { h.Adapter.planErr = errors.New("no plan") },
	}
	for name, breakSetup := range cases {
		t.Run(name, func(t *testing.T) {
			h := newHarness(t)
			breakSetup(h)

			result, err := runner.Run(context.Background(), h.Deps, newRequest("setup-failure"), evaluate.Evaluate)

			if err == nil {
				t.Fatalf("Run: want an error")
			}
			if evaluate.IsFailedLaunch(result) {
				t.Errorf("IsFailedLaunch = true for a run that could not be set up")
			}
		})
	}
}

func TestRun_PanicOfTheToolDuringExecution_IsNoFailedLaunch(t *testing.T) {
	h := newHarness(t)
	h.Launcher.launchFn = func(context.Context, domain.SpawnPlan) (domain.SubjectResult, error) {
		panic("tool bug")
	}

	result, err := runner.Run(context.Background(), h.Deps, newRequest("tool-panic"), evaluate.Evaluate)

	if err == nil {
		t.Fatalf("Run: want an error")
	}
	if evaluate.IsFailedLaunch(result) {
		t.Errorf("IsFailedLaunch = true for a panic of the tool: %+v", result.SubjectResult)
	}
}
