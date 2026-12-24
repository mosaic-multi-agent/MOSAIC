package evaluate_test

// The verdict of a run in which the test tool itself failed: an infrastructure
// failure that names its cause, for negative tests too, kept out of pass rates.
// An orchestrator mistake in a healthy run still counts.

import (
	"strings"
	"testing"
	"time"

	"mosaic-agent-test/internal/domain"
	"mosaic-agent-test/internal/evaluate"
	"mosaic-agent-test/internal/intercept"
)

const faultCause = "stub file could not be created: disk is full"

func faultRecord(cause string) domain.LogRecord {
	return domain.LogRecord{
		Kind:      domain.RecordRun,
		Event:     domain.RunEventInfrastructureFault,
		Timestamp: time.Date(2026, 8, 7, 12, 0, 0, 0, time.UTC),
		Detail:    cause,
	}
}

// faultedEvidence is a clean run plus one fault, declaring one assertion that
// holds or not.
func faultedEvidence(assertionHolds, negative bool) domain.RunEvidence {
	ev := baseEvidence()
	ev.Definition.Negative = negative
	ev.Definition.Assertions.FinalPhase = strp("complete")
	if !assertionHolds {
		ev.Definition.Assertions.FinalPhase = strp("blocked")
	}
	ev.Records = append(ev.Records, faultRecord(faultCause))
	return ev
}

func faultConditions(r domain.TestResult) []domain.RunCondition {
	var out []domain.RunCondition
	for _, c := range r.Conditions {
		if c.Kind == domain.ConditionInfrastructureFault {
			out = append(out, c)
		}
	}
	return out
}

func TestEvaluate_InfrastructureFault_IsAnInfrastructureFailureForAnyTest(t *testing.T) {
	cases := map[string]struct{ holds, negative bool }{
		"assertion holds":           {true, false},
		"assertion fails":           {false, false},
		"negative, assertion holds": {true, true},
		"negative, assertion fails": {false, true},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			got := evaluate.Evaluate(faultedEvidence(tc.holds, tc.negative))

			if got.Verdict != domain.VerdictFail {
				t.Errorf("Verdict = %q, want FAIL", got.Verdict)
			}
			if !hasReason(got.Reasons, domain.ReasonInfrastructure) || hasReason(got.Reasons, domain.ReasonAssertion) {
				t.Errorf("Reasons = %v, want INFRASTRUCTURE and no ASSERTION", got.Reasons)
			}
			if len(got.Assertions) == 0 {
				t.Error("assertion results are no longer listed")
			}
			conds := faultConditions(got)
			if len(conds) != 1 || !strings.Contains(conds[0].Detail, faultCause) {
				t.Errorf("fault conditions = %+v, want one naming the cause", conds)
			}
			if r := evaluate.ExclusionOf(got); r != domain.ExclusionInfrastructure {
				t.Errorf("ExclusionOf = %q, want infrastructure", r)
			}
		})
	}
}

func TestEvaluate_InfrastructureFault_TimedOutRunFailsAndKeepsTimeoutAsFurtherReason(t *testing.T) {
	ev := faultedEvidence(true, false)
	ev.SubjectResult.Disposition = domain.DispositionTimedOut

	got := evaluate.Evaluate(ev)

	if got.Verdict != domain.VerdictFail {
		t.Errorf("Verdict = %q, want FAIL, not TIMEOUT", got.Verdict)
	}
	if !hasReason(got.Reasons, domain.ReasonInfrastructure) || !hasReason(got.Reasons, domain.ReasonTimeout) {
		t.Errorf("Reasons = %v, want INFRASTRUCTURE and TIMEOUT", got.Reasons)
	}
}

func TestEvaluate_InfrastructureFault_OneConditionPerDistinctCause(t *testing.T) {
	ev := faultedEvidence(true, false)
	ev.Records = append(ev.Records, faultRecord(faultCause), faultRecord("run state unreadable"))

	got := evaluate.Evaluate(ev)

	if conds := faultConditions(got); len(conds) != 2 {
		t.Errorf("fault conditions = %+v, want one per distinct cause", conds)
	}
}

func TestEvaluate_InfrastructureFault_ReleaseOfAnUnrecordedDispatchIsNotAnOrchestratorMistake(t *testing.T) {
	// A process that crashed before recording its dispatch leaves a token the
	// later release call does not know.
	decision, err := intercept.Decide(intercept.Input{
		Call: domain.InterceptedCall{Phase: domain.PhaseRelease, CorrelationToken: "lost"},
		Now:  time.Date(2026, 8, 7, 12, 0, 0, 0, time.UTC),
	})
	if err != nil {
		t.Fatalf("Decide: %v", err)
	}
	ev := baseEvidence()
	ev.Definition.Assertions.FinalPhase = strp("blocked")
	ev.Records = append(ev.Records, decision.Records...)

	got := evaluate.Evaluate(ev)

	if hasReason(got.Reasons, domain.ReasonAssertion) || evaluate.ExclusionOf(got) != domain.ExclusionInfrastructure {
		t.Errorf("Reasons = %v, exclusion = %q, want an excluded infrastructure failure", got.Reasons, evaluate.ExclusionOf(got))
	}
}

func TestEvaluate_InfrastructureFault_HealthyRunMistakeStillCounts(t *testing.T) {
	ev := baseEvidence()
	ev.Definition.Assertions.FinalPhase = strp("blocked")

	got := evaluate.Evaluate(ev)

	if !hasReason(got.Reasons, domain.ReasonAssertion) || hasReason(got.Reasons, domain.ReasonInfrastructure) {
		t.Errorf("Reasons = %v, want only the assertion failure", got.Reasons)
	}
	if r := evaluate.ExclusionOf(got); r != "" {
		t.Errorf("ExclusionOf = %q, want the run counted", r)
	}
}

func TestAggregate_InfrastructureFaultRunIsExcludedAndExplained(t *testing.T) {
	healthy := evaluate.Evaluate(baseEvidence())
	faulted := evaluate.Evaluate(faultedEvidence(false, false))
	faulted.Key.RunNumber = 2

	got := evaluate.Aggregate([]domain.TestResult{healthy, faulted}, domain.RepetitionPolicy{Repetitions: 2, PassRate: 1.0})

	if got.Counted != 1 || got.Passed != 1 || got.Excluded != 1 {
		t.Errorf("Counted, Passed, Excluded = %d, %d, %d, want 1, 1, 1", got.Counted, got.Passed, got.Excluded)
	}
	if len(got.Exclusions) != 1 || got.Exclusions[0].Reason != domain.ExclusionInfrastructure ||
		!strings.Contains(got.Exclusions[0].Detail, faultCause) {
		t.Errorf("Exclusions = %+v, want one infrastructure exclusion carrying the cause", got.Exclusions)
	}
}

// aggregateAttempts combines the given attempts, numbered in order, at a pass
// rate every counted one has to meet.
func aggregateAttempts(attempts ...domain.TestResult) domain.AggregateResult {
	for i := range attempts {
		attempts[i].Key.RunNumber = i + 1
	}
	return evaluate.Aggregate(attempts, domain.RepetitionPolicy{Repetitions: 1, PassRate: 1.0})
}

func TestAggregate_InfrastructureFaultRecoveredByTheRetryPasses(t *testing.T) {
	got := aggregateAttempts(
		evaluate.Evaluate(faultedEvidence(true, false)),
		evaluate.Evaluate(baseEvidence()),
	)

	if got.Verdict != domain.VerdictPass || got.InfrastructureFailure {
		t.Errorf("Verdict, InfrastructureFailure = %q, %t, want PASS, false", got.Verdict, got.InfrastructureFailure)
	}
	if got.Counted != 1 || got.Excluded != 1 {
		t.Errorf("Counted, Excluded = %d, %d, want 1, 1", got.Counted, got.Excluded)
	}
}

func TestAggregate_InfrastructureFaultThatRecursIsAnInfrastructureFailure(t *testing.T) {
	got := aggregateAttempts(
		evaluate.Evaluate(faultedEvidence(true, false)),
		evaluate.Evaluate(faultedEvidence(true, false)),
	)

	if got.Verdict != domain.VerdictFail || !got.InfrastructureFailure ||
		!hasReason(got.Reasons, domain.ReasonInfrastructure) {
		t.Errorf("Verdict, InfrastructureFailure, Reasons = %q, %t, %v, want an infrastructure failure",
			got.Verdict, got.InfrastructureFailure, got.Reasons)
	}
}

func TestAggregate_RunThatNeverStartedFailsAtOnce(t *testing.T) {
	notStarted := domain.TestResult{
		Verdict:    domain.VerdictFail,
		Reasons:    []domain.FailureReason{domain.ReasonInfrastructure},
		Conditions: []domain.RunCondition{{Kind: domain.ConditionRunNotStarted, Detail: "deploy failed"}},
	}

	got := aggregateAttempts(notStarted, evaluate.Evaluate(baseEvidence()))

	if got.Verdict != domain.VerdictFail || !got.InfrastructureFailure {
		t.Errorf("Verdict, InfrastructureFailure = %q, %t, want FAIL, true", got.Verdict, got.InfrastructureFailure)
	}
}
