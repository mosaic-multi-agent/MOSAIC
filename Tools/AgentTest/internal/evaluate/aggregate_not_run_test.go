package evaluate_test

import (
	"testing"

	"mosaic-agent-test/internal/domain"
	"mosaic-agent-test/internal/evaluate"
)

func TestAggregate_NoResults_IsNotRun(t *testing.T) {
	policy := domain.RepetitionPolicy{Repetitions: 3, PassRate: 1.0}

	got := evaluate.Aggregate(nil, policy)

	if got.Verdict != domain.VerdictNotRun {
		t.Errorf("Verdict = %q, want %q", got.Verdict, domain.VerdictNotRun)
	}
	if len(got.Reasons) != 0 || got.InfrastructureFailure {
		t.Errorf("Reasons = %v, InfrastructureFailure = %v, want none and false",
			got.Reasons, got.InfrastructureFailure)
	}
}

func TestAggregate_SomeRepetitions_IsJudgedByThoseItHas(t *testing.T) {
	policy := domain.RepetitionPolicy{Repetitions: 3, PassRate: 1.0}

	got := evaluate.Aggregate([]domain.TestResult{passResult(1)}, policy)

	if got.Verdict != domain.VerdictPass {
		t.Errorf("Verdict = %q, want %q", got.Verdict, domain.VerdictPass)
	}
}
