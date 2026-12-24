package runner_test

// Tests that a caller of Run can tell an error before the subject was launched
// from one after it: only the latter is a *domain.SubjectLaunchedError.

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"mosaic-agent-test/internal/domain"
	"mosaic-agent-test/internal/runner"
)

const evaluatedKind = domain.RunConditionKind("evaluated_by_test")

// markingEvaluator returns a recognisable result, so a test can tell whether
// Run handed the evaluator's result back.
func markingEvaluator(domain.RunEvidence) domain.TestResult {
	return domain.TestResult{
		Verdict:    domain.VerdictPass,
		Conditions: []domain.RunCondition{{Kind: evaluatedKind}},
	}
}

func isLaunchedError(err error) bool {
	var launched *domain.SubjectLaunchedError
	return errors.As(err, &launched)
}

func hasEvaluatedResult(r domain.TestResult) bool {
	return len(r.Conditions) == 1 && r.Conditions[0].Kind == evaluatedKind
}

func launcherFailsWith(err error, disposition domain.RunDisposition) func(context.Context, domain.SpawnPlan) (domain.SubjectResult, error) {
	return func(context.Context, domain.SpawnPlan) (domain.SubjectResult, error) {
		return domain.SubjectResult{Disposition: disposition}, err
	}
}

type panickingCost struct{}

func (panickingCost) Cost(context.Context, domain.CostQuery) (domain.CostReport, error) {
	panic("cost provider blew up")
}

// panicOnceAdapter panics in its first Deprovision, which happens after the
// evaluator has returned. The second call is the recovery's own teardown.
type panicOnceAdapter struct {
	*stubAdapter
	panicked bool
}

func (a *panicOnceAdapter) Deprovision(ctx context.Context, p domain.Provisioning) error {
	if !a.panicked {
		a.panicked = true
		panic("teardown blew up")
	}
	return a.stubAdapter.Deprovision(ctx, p)
}

// panickingProvisionAdapter panics while provisioning, before the launch.
type panickingProvisionAdapter struct{ *stubAdapter }

func (panickingProvisionAdapter) Provision(context.Context, domain.ProvisionRequest) (domain.Provisioning, error) {
	panic("provisioning blew up")
}

// panickingPlanAdapter panics while building the spawn plan, before the launch.
type panickingPlanAdapter struct{ *stubAdapter }

func (panickingPlanAdapter) SpawnPlan(context.Context, domain.SubjectUnderTest, domain.Provisioning) (domain.SpawnPlan, error) {
	panic("spawn plan blew up")
}

func TestRun_ErrorBeforeTheLaunch_IsNotMarkedAndCarriesNoResult(t *testing.T) {
	cases := map[string]func(h *harness, req *runner.Request){
		"setup fails": func(_ *harness, req *runner.Request) {
			req.Test.Definition.SeedFiles = []domain.SeedFile{{Path: "notes/plan.md", Ref: "does-not-exist.json"}}
		},
		"provisioning fails": func(h *harness, _ *runner.Request) {
			h.Adapter.provisionErr = errors.New("provisioning failed")
		},
		"spawn plan fails": func(h *harness, _ *runner.Request) {
			h.Adapter.planErr = errors.New("no plan")
		},
		"provisioning panics": func(h *harness, _ *runner.Request) {
			h.Deps.Adapter = panickingProvisionAdapter{h.Adapter}
		},
		"spawn plan panics": func(h *harness, _ *runner.Request) {
			h.Deps.Adapter = panickingPlanAdapter{h.Adapter}
		},
	}
	for name, arrange := range cases {
		t.Run(name, func(t *testing.T) {
			h := newHarness(t)
			req := newRequest("before-launch")
			arrange(h, &req)

			result, err := runner.Run(context.Background(), h.Deps, req, markingEvaluator)

			if err == nil {
				t.Fatal("Run returned no error")
			}
			if isLaunchedError(err) {
				t.Errorf("error %v is marked as launched, want unmarked", err)
			}
			if len(result.Conditions) != 0 || result.Verdict != "" {
				t.Errorf("result = %+v, want zero", result)
			}
		})
	}
}

func TestRun_LauncherErrorThatIsNotMarked_StaysUnmarked(t *testing.T) {
	cases := map[string]func(context.Context, domain.SpawnPlan) (domain.SubjectResult, error){
		"subject could not be started": launcherFailsWith(errors.New("subject could not be started"), domain.DispositionSpawnFailed),
		"panic escapes the launcher": func(context.Context, domain.SpawnPlan) (domain.SubjectResult, error) {
			panic("launcher blew up")
		},
	}
	for name, launch := range cases {
		t.Run(name, func(t *testing.T) {
			h := newHarness(t)
			h.Launcher.launchFn = launch

			result, err := runner.Run(context.Background(), h.Deps, newRequest("not-started"), markingEvaluator)

			if err == nil {
				t.Fatal("Run returned no error")
			}
			if isLaunchedError(err) {
				t.Errorf("error %v is marked as launched, want unmarked", err)
			}
			if !hasEvaluatedResult(result) {
				t.Errorf("result = %+v, want the evaluator's result", result)
			}
		})
	}
}

func TestRun_MarkedLauncherError_IsReturnedMarkedWithTheEvaluatorsResult(t *testing.T) {
	h := newHarness(t)
	cause := errors.New("decoding the envelope failed")
	h.Launcher.launchFn = launcherFailsWith(&domain.SubjectLaunchedError{Err: cause}, domain.DispositionInfrastructureStop)

	result, err := runner.Run(context.Background(), h.Deps, newRequest("undecodable"), markingEvaluator)

	if !isLaunchedError(err) {
		t.Fatalf("error %v is not marked as launched", err)
	}
	if !hasEvaluatedResult(result) {
		t.Errorf("result = %+v, want the evaluator's result", result)
	}
}

func TestRun_PanicAfterTheLaunchBeforeEvaluation_IsMarkedWithAZeroResult(t *testing.T) {
	cases := map[string]struct {
		arrange func(h *harness)
		eval    domain.AttemptEvaluator
		cause   string
	}{
		"panic while gathering evidence": {
			arrange: func(h *harness) { h.Deps.Cost = panickingCost{} },
			eval:    markingEvaluator,
			cause:   "cost provider blew up",
		},
		"panic in the evaluator": {
			arrange: func(*harness) {},
			eval:    func(domain.RunEvidence) domain.TestResult { panic("evaluator blew up") },
			cause:   "evaluator blew up",
		},
		"panic after the launcher returned a marked error": {
			arrange: func(h *harness) {
				h.Launcher.launchFn = launcherFailsWith(
					&domain.SubjectLaunchedError{Err: errors.New("decoding the envelope failed")},
					domain.DispositionInfrastructureStop)
				h.Deps.Cost = panickingCost{}
			},
			eval:  markingEvaluator,
			cause: "cost provider blew up",
		},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			h := newHarness(t)
			tc.arrange(h)

			result, err := runner.Run(context.Background(), h.Deps, newRequest("panic-after-launch"), tc.eval)

			if !isLaunchedError(err) {
				t.Fatalf("error %v is not marked as launched", err)
			}
			if text := fmt.Sprint(err); !strings.Contains(text, "recovered panic") || !strings.Contains(text, tc.cause) {
				t.Errorf("error text = %q, want the recovered panic and %q", text, tc.cause)
			}
			if result.Verdict != "" || len(result.Conditions) != 0 {
				t.Errorf("result = %+v, want zero", result)
			}
			assertSandboxWasCreatedThenTornDown(t, h)
		})
	}
}

func TestRun_PanicAfterTheEvaluatorReturned_KeepsTheEvaluatorsResult(t *testing.T) {
	cases := map[string]struct {
		launch     func(context.Context, domain.SpawnPlan) (domain.SubjectResult, error)
		wantMarked bool
	}{
		"subject was launched": {nil, true},
		"subject was not started": {
			launcherFailsWith(errors.New("subject could not be started"), domain.DispositionSpawnFailed), false,
		},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			h := newHarness(t)
			h.Launcher.launchFn = tc.launch
			h.Deps.Adapter = &panicOnceAdapter{stubAdapter: h.Adapter}

			result, err := runner.Run(context.Background(), h.Deps, newRequest("panic-after-eval"), markingEvaluator)

			if err == nil {
				t.Fatal("Run returned no error, want the recovered panic")
			}
			if got := isLaunchedError(err); got != tc.wantMarked {
				t.Errorf("marked as launched = %t, want %t (error: %v)", got, tc.wantMarked, err)
			}
			if !hasEvaluatedResult(result) {
				t.Errorf("result = %+v, want the evaluator's result", result)
			}
		})
	}
}

func TestRun_PanicAfterAStartFailure_IsNotMarked(t *testing.T) {
	h := newHarness(t)
	h.Launcher.launchFn = launcherFailsWith(errors.New("subject could not be started"), domain.DispositionSpawnFailed)
	h.Deps.Cost = panickingCost{}

	_, err := runner.Run(context.Background(), h.Deps, newRequest("panic-after-start-failure"), markingEvaluator)

	if err == nil {
		t.Fatal("Run returned no error")
	}
	if isLaunchedError(err) {
		t.Errorf("error %v is marked as launched, want unmarked: the subject never started", err)
	}
}
