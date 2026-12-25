package suite_test

// Tests for what the suite puts into the report about a subject's exit, and
// what it keeps of a run whose harness could not be started.

import (
	"context"
	"errors"
	"slices"
	"testing"

	"mosaic-agent-test/internal/domain"
	"mosaic-agent-test/internal/report"
	"mosaic-agent-test/internal/suite"
)

func exitedEvidence(d domain.RunDisposition) domain.RunEvidence {
	ev := passingEvidence()
	ev.SubjectResult = domain.SubjectResult{
		Disposition: d, ExitCode: 1, Stderr: "killed", RawOutput: "partial",
	}
	return ev
}

func TestSuiteRun_KilledRunThatIsNoFailedLaunch_ReportsNoSubjectFailure(t *testing.T) {
	cases := map[string]domain.RunDisposition{
		"early exit":   domain.DispositionEarlyExit,
		"real timeout": domain.DispositionTimedOut,
	}
	for name, disposition := range cases {
		t.Run(name, func(t *testing.T) {
			_, run, _ := recordedRun(t, failsAfterEvaluating(exitedEvidence(disposition), nil, nil))

			if run.Subject != (report.SubjectFailure{}) {
				t.Errorf("Subject = %+v, want zero", run.Subject)
			}
			if classes := report.Classify(run); slices.Contains(classes, report.ClassSubjectFailure) {
				t.Errorf("Classify = %v, want no %q", classes, report.ClassSubjectFailure)
			}
		})
	}
}

func TestSuiteRun_FailedLaunch_IsNotInTheReport(t *testing.T) {
	timedOutInRetry := exitedEvidence(domain.DispositionTimedOut)
	timedOutInRetry.SubjectResult.InProviderRetry = true
	cases := map[string]domain.RunEvidence{
		"failed spawn":                  exitedEvidence(domain.DispositionSpawnFailed),
		"timed out in provider retries": timedOutInRetry,
	}
	for name, evidence := range cases {
		t.Run(name, func(t *testing.T) {
			r := newScriptedRunner()
			r.scriptFor("test-a", scriptedOutcome{evidence: evidence}, passes())
			s := newSuite(r, newFakeClock(), &recordingSink{})

			result, err := runSuite(t, s, context.Background(), buildPlan(resolvedTest("test-a", 1, 1.0)))
			if err != nil {
				t.Fatalf("Suite.Run returned an error: %v", err)
			}

			test := result.Tests[0]
			if len(test.Runs) != 1 || len(test.Aggregate.Runs) != 1 {
				t.Fatalf("got %d run reports and %d attempts, want 1 and 1",
					len(test.Runs), len(test.Aggregate.Runs))
			}
			if test.Runs[0].Subject != (report.SubjectFailure{}) || test.Runs[0].Verdict != domain.VerdictPass {
				t.Errorf("run = %+v, want the passing run only", test.Runs[0])
			}
		})
	}
}

func TestSuiteRun_StartFailureReturnedAsRunnerError_KeepsItsMessage(t *testing.T) {
	r := newRuleRunner(func(_ domain.RunKey, nth int) scriptedOutcome {
		if nth > 0 {
			return passes()
		}
		failed := exitedEvidence(domain.DispositionSpawnFailed)
		failed.SubjectResult.HarnessError = "executable not found"
		return scriptedOutcome{evidence: failed, err: errors.New("executable not found")}
	})
	recorder := &mockRecorder{}
	s := newScheduled(suite.Options{Runner: r, Recorder: recorder, MaxConcurrentRuns: 1})

	completed(t, s, buildPlan(resolvedTest("test-a", 1, 1.0)))

	outputs := recorder.savedOutputs()
	if len(outputs) != 1 || outputs[0].Message != "executable not found" {
		t.Errorf("outputs = %+v, want one with the harness's message", outputs)
	}
}
