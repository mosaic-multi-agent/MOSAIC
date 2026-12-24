package suite_test

// Tests for how the suite records a runner error: "did not start" unless the
// error says the subject had been launched, in which case it is a fault of the
// test tool and the evaluated evidence is kept.

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"

	"mosaic-agent-test/internal/domain"
	"mosaic-agent-test/internal/preflight"
	"mosaic-agent-test/internal/report"
	"mosaic-agent-test/internal/suite"
)

const (
	toolCause          = "decoding the envelope failed"
	toolDetailPrefix   = "the test tool failed during the run: "
	startDetailPrefix  = "runner/deploy error before subject started: "
	unattributedDetail = "usage belongs to no run"
)

// funcRunner is a suite.TestRunner double that answers every call with fn and
// counts the calls.
type funcRunner struct {
	mu    sync.Mutex
	calls int
	fn    func(key domain.RunKey, eval domain.AttemptEvaluator) (domain.TestResult, error)
}

func (r *funcRunner) Run(_ context.Context, key domain.RunKey, _ preflight.ResolvedTest, eval domain.AttemptEvaluator) (domain.TestResult, error) {
	r.mu.Lock()
	r.calls++
	r.mu.Unlock()
	return r.fn(key, eval)
}

// failsAfterEvaluating evaluates evidence, lets edit adjust the result and
// returns it together with err.
func failsAfterEvaluating(evidence domain.RunEvidence, edit func(*domain.TestResult), err error) *funcRunner {
	return &funcRunner{fn: func(key domain.RunKey, eval domain.AttemptEvaluator) (domain.TestResult, error) {
		ev := evidence
		ev.Key = key
		result := eval(ev)
		if edit != nil {
			edit(&result)
		}
		return result, err
	}}
}

func failsWithoutResult(err error) *funcRunner {
	return &funcRunner{fn: func(domain.RunKey, domain.AttemptEvaluator) (domain.TestResult, error) {
		return domain.TestResult{}, err
	}}
}

func launchedError() error {
	return &domain.SubjectLaunchedError{Err: errors.New(toolCause)}
}

// recordedRun runs one single-repetition test and returns the whole report,
// the run report and the suite's raw result for that run.
func recordedRun(t *testing.T, r *funcRunner) (report.Result, report.RunReport, domain.TestResult) {
	t.Helper()
	s := suite.New(suite.Options{
		Runner:            r,
		Clock:             newFakeClock(),
		MaxConcurrentRuns: 1,
		RunID:             deterministicRunID,
	})
	result, err := runSuite(t, s, context.Background(), buildPlan(resolvedTest("test-a", 1, 1.0)))
	if err != nil {
		t.Fatalf("Suite.Run returned an error: %v", err)
	}
	if len(result.Tests) != 1 || len(result.Tests[0].Runs) != 1 || len(result.Tests[0].Aggregate.Runs) != 1 {
		t.Fatalf("got %+v, want one test with one run and one attempt", result.Tests)
	}
	return result, result.Tests[0].Runs[0], result.Tests[0].Aggregate.Runs[0]
}

func assertFailedOnceAsInfrastructure(t *testing.T, r *funcRunner, result report.Result, recorded domain.TestResult) {
	t.Helper()
	agg := result.Tests[0].Aggregate
	if r.calls != 1 {
		t.Errorf("runner was called %d times, want 1: a runner error is never retried", r.calls)
	}
	if recorded.Verdict != domain.VerdictFail || !recorded.RunnerError {
		t.Errorf("Verdict, RunnerError = %q, %t, want FAIL, true", recorded.Verdict, recorded.RunnerError)
	}
	if !agg.InfrastructureFailure || agg.Verdict != domain.VerdictFail {
		t.Errorf("InfrastructureFailure, Verdict = %t, %q, want true, FAIL", agg.InfrastructureFailure, agg.Verdict)
	}
	if result.InfrastructureFailures < 1 {
		t.Errorf("Result.InfrastructureFailures = %d, want at least 1", result.InfrastructureFailures)
	}
}

func singleExclusion(t *testing.T, result report.Result) domain.ExcludedRun {
	t.Helper()
	exclusions := result.Tests[0].Aggregate.Exclusions
	if len(exclusions) != 1 {
		t.Fatalf("Exclusions = %+v, want exactly one", exclusions)
	}
	return exclusions[0]
}

func countReason(reasons []domain.FailureReason, want domain.FailureReason) int {
	n := 0
	for _, r := range reasons {
		if r == want {
			n++
		}
	}
	return n
}

func assertFaultCondition(t *testing.T, conditions []domain.RunCondition) {
	t.Helper()
	cond, ok := findConditionKind(conditions, domain.ConditionInfrastructureFault)
	if !ok || cond.Detail != toolCause {
		t.Errorf("Conditions = %+v, want infrastructure_fault with detail %q", conditions, toolCause)
	}
	if _, ok := findConditionKind(conditions, domain.ConditionRunNotStarted); ok {
		t.Errorf("Conditions = %+v, want no run_not_started: the subject was launched", conditions)
	}
}

func TestSuiteRun_UnmarkedRunnerError_IsRecordedAsNotStarted(t *testing.T) {
	const cause = "provisioning failed"
	cases := map[string]*funcRunner{
		"without a result": failsWithoutResult(errors.New(cause)),
		"with an evaluated result": failsAfterEvaluating(
			withObservedModel(passingEvidence(), "model-b"), nil, errors.New(cause)),
	}
	for name, runner := range cases {
		t.Run(name, func(t *testing.T) {
			result, run, recorded := recordedRun(t, runner)

			assertFailedOnceAsInfrastructure(t, runner, result, recorded)
			cond, ok := findConditionKind(run.Conditions, domain.ConditionRunNotStarted)
			if !ok || cond.Detail != cause || len(run.Conditions) != 1 {
				t.Errorf("Conditions = %+v, want only run_not_started with %q", run.Conditions, cause)
			}
			if run.ModelValidity != "" || countReason(run.Reasons, domain.ReasonInfrastructure) != 1 || len(run.Reasons) != 1 {
				t.Errorf("ModelValidity, Reasons = %q, %v, want not assessed and only INFRASTRUCTURE", run.ModelValidity, run.Reasons)
			}
			if got := singleExclusion(t, result).Detail; got != startDetailPrefix+cause {
				t.Errorf("exclusion detail = %q, want %q", got, startDetailPrefix+cause)
			}
		})
	}
}

func TestSuiteRun_MarkedRunnerError_WithoutAResult_IsRecordedAsToolFault(t *testing.T) {
	runner := failsWithoutResult(launchedError())

	result, run, recorded := recordedRun(t, runner)

	assertFailedOnceAsInfrastructure(t, runner, result, recorded)
	assertFaultCondition(t, run.Conditions)
	if run.Key.RunID == "" || run.Key.TestName != "test-a" {
		t.Errorf("Key = %+v, want the run's key", run.Key)
	}
	if countReason(run.Reasons, domain.ReasonInfrastructure) != 1 {
		t.Errorf("Reasons = %v, want INFRASTRUCTURE once", run.Reasons)
	}
	exclusion := singleExclusion(t, result)
	if exclusion.Reason != domain.ExclusionInfrastructure || exclusion.Detail != toolDetailPrefix+toolCause {
		t.Errorf("exclusion = %+v, want infrastructure with detail %q", exclusion, toolDetailPrefix+toolCause)
	}
}

// A passing evaluated run must still fail when the runner reports a fault.
func TestSuiteRun_MarkedRunnerError_AfterAPassingResult_FailsTheTest(t *testing.T) {
	runner := failsAfterEvaluating(passingEvidence(), nil, launchedError())

	result, run, recorded := recordedRun(t, runner)

	assertFailedOnceAsInfrastructure(t, runner, result, recorded)
	assertFaultCondition(t, run.Conditions)
	if run.ModelValidity != domain.ModelVerified {
		t.Errorf("ModelValidity = %q, want the evaluated %q", run.ModelValidity, domain.ModelVerified)
	}
	exclusion := singleExclusion(t, result)
	if exclusion.Reason != domain.ExclusionInfrastructure || exclusion.Detail != toolDetailPrefix+toolCause {
		t.Errorf("exclusion = %+v, want infrastructure with detail %q", exclusion, toolDetailPrefix+toolCause)
	}
}

func TestSuiteRun_MarkedRunnerError_KeepsTheModelFindingAndEvidence(t *testing.T) {
	evidence := withObservedModel(failingEvidence(), "model-b")
	evidence.Cost = domain.CostReport{TotalUSD: 0.25, Attribution: domain.AttributionAttributed}
	addReplyHeld := func(r *domain.TestResult) {
		r.Reasons = append(r.Reasons, domain.ReasonReplyHeld, domain.ReasonTimeout, domain.ReasonInfrastructure)
		r.Conditions = append(r.Conditions, domain.RunCondition{Kind: domain.ConditionReplyHeld, Detail: "held"})
	}
	runner := failsAfterEvaluating(evidence, addReplyHeld, launchedError())

	result, run, recorded := recordedRun(t, runner)

	assertFailedOnceAsInfrastructure(t, runner, result, recorded)
	assertFaultCondition(t, run.Conditions)
	if _, ok := findConditionKind(run.Conditions, domain.ConditionReplyHeld); !ok {
		t.Errorf("Conditions = %+v, want the evaluated conditions kept", run.Conditions)
	}
	if run.ModelValidity != domain.ModelMismatch || len(run.ObservedSubjectModels) != 1 ||
		run.ObservedSubjectModels[0] != "model-b" || run.ModelValidityDetail == "" {
		t.Errorf("model finding = %q %v %q, want the evaluated mismatch", run.ModelValidity, run.ObservedSubjectModels, run.ModelValidityDetail)
	}
	if len(run.Assertions) == 0 || run.Cost.TotalUSD != 0.25 {
		t.Errorf("Assertions, Cost = %v, %v, want the evaluated ones", run.Assertions, run.Cost.TotalUSD)
	}
	for reason, want := range map[domain.FailureReason]int{
		domain.ReasonAssertion:       0,
		domain.ReasonReplyHeld:       0,
		domain.ReasonTimeout:         1,
		domain.ReasonModelUnverified: 1,
		domain.ReasonInfrastructure:  1,
	} {
		if got := countReason(run.Reasons, reason); got != want {
			t.Errorf("reason %s appears %d times in %v, want %d", reason, got, run.Reasons, want)
		}
	}
	if got := singleExclusion(t, result).Reason; got != domain.ExclusionModelMismatch {
		t.Errorf("exclusion reason = %q, want %q", got, domain.ExclusionModelMismatch)
	}
}

func unattributedEvidence() domain.RunEvidence {
	ev := passingEvidence()
	ev.ObservedSubjectModels = domain.ObservedModelEvidence{
		NoEvidence: domain.NoEvidenceUnattributedUsage,
		Detail:     unattributedDetail,
	}
	return ev
}

func TestSuiteRun_MarkedRunnerError_WithUsageThatBelongsToNoRun_KeepsThatFinding(t *testing.T) {
	runner := failsAfterEvaluating(unattributedEvidence(), nil, launchedError())

	result, run, recorded := recordedRun(t, runner)

	assertFailedOnceAsInfrastructure(t, runner, result, recorded)
	assertFaultCondition(t, run.Conditions)
	if run.ModelNoEvidenceReason != domain.NoEvidenceUnattributedUsage {
		t.Errorf("ModelNoEvidenceReason = %q, want %q", run.ModelNoEvidenceReason, domain.NoEvidenceUnattributedUsage)
	}
	if !strings.Contains(run.ModelValidityDetail, unattributedDetail) {
		t.Errorf("ModelValidityDetail = %q, want it to contain %q", run.ModelValidityDetail, unattributedDetail)
	}
}

// A panic that escapes the runner carries no evidence of a launch.
func TestSuiteRun_PanicEscapingTheRunner_IsRecordedAsNotStarted(t *testing.T) {
	runner := &funcRunner{fn: func(domain.RunKey, domain.AttemptEvaluator) (domain.TestResult, error) {
		panic("boom")
	}}

	result, run, recorded := recordedRun(t, runner)

	assertFailedOnceAsInfrastructure(t, runner, result, recorded)
	cond, ok := findConditionKind(run.Conditions, domain.ConditionRunNotStarted)
	if !ok || cond.Detail != "runner panicked: boom" {
		t.Errorf("Conditions = %+v, want run_not_started %q", run.Conditions, "runner panicked: boom")
	}
}

func TestSuiteRun_RunReportCarriesTheModelCheckReason(t *testing.T) {
	spawnFailed := withoutModelEvidence(passingEvidence())
	spawnFailed.SubjectResult.Disposition = domain.DispositionSpawnFailed
	lockReclaimed := stateIntegrityEvidence()
	lockReclaimed.ObservedSubjectModels = unattributedEvidence().ObservedSubjectModels

	cases := map[string]struct {
		evidence      domain.RunEvidence
		wantExclusion domain.ExclusionReason
		wantReason    domain.NoEvidenceReason
		wantDetail    string // substring; empty means no detail at all
	}{
		"verified": {passingEvidence(), "", "", ""},
		"mismatch": {withObservedModel(passingEvidence(), "model-b"), domain.ExclusionModelMismatch, "", "model-b"},
		"no usable tool": {withoutModelEvidence(passingEvidence()), domain.ExclusionModelEvidenceMissing,
			domain.NoEvidenceToolFailed, "log analyzer exited 3"},
		"usage of no run": {unattributedEvidence(), domain.ExclusionModelEvidenceMissing,
			domain.NoEvidenceUnattributedUsage, unattributedDetail},
		"excluded as spawn failed": {spawnFailed, domain.ExclusionSpawnFailed,
			domain.NoEvidenceToolFailed, "log analyzer exited 3"},
		"excluded for state integrity": {lockReclaimed, domain.ExclusionStateIntegrity,
			domain.NoEvidenceUnattributedUsage, unattributedDetail},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			// Every attempt, the retry included, sees the same evidence.
			runner := failsAfterEvaluating(tc.evidence, nil, nil)
			s := suite.New(suite.Options{Runner: runner, Clock: newFakeClock(), MaxConcurrentRuns: 1, RunID: deterministicRunID})

			result, err := runSuite(t, s, context.Background(), buildPlan(resolvedTest("test-a", 1, 1.0)))
			if err != nil {
				t.Fatalf("Suite.Run returned an error: %v", err)
			}

			assertModelCheckReason(t, result.Tests[0], tc.wantExclusion, tc.wantReason, tc.wantDetail)
		})
	}
}

func assertModelCheckReason(t *testing.T, test report.TestReport, wantExclusion domain.ExclusionReason,
	wantReason domain.NoEvidenceReason, wantDetail string) {
	t.Helper()
	if wantExclusion != "" && len(test.Aggregate.Exclusions) == 0 {
		t.Errorf("Exclusions is empty, want the run excluded with reason %q", wantExclusion)
	}
	for _, x := range test.Aggregate.Exclusions {
		if x.Reason != wantExclusion {
			t.Errorf("exclusion reason = %q, want %q", x.Reason, wantExclusion)
		}
	}
	run := test.Runs[0]
	if run.ModelNoEvidenceReason != wantReason {
		t.Errorf("ModelNoEvidenceReason = %q, want %q", run.ModelNoEvidenceReason, wantReason)
	}
	if wantDetail == "" {
		if run.ModelValidityDetail != "" {
			t.Errorf("ModelValidityDetail = %q, want empty", run.ModelValidityDetail)
		}
	} else if !strings.Contains(run.ModelValidityDetail, wantDetail) {
		t.Errorf("ModelValidityDetail = %q, want it to contain %q", run.ModelValidityDetail, wantDetail)
	}
}
