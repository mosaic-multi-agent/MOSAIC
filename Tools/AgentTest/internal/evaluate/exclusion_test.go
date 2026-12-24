package evaluate_test

// Tests for ExclusionOf: which runs are excluded from pass-rate aggregation
// and which exclusion reason takes precedence.

import (
	"testing"

	"mosaic-agent-test/internal/domain"
	"mosaic-agent-test/internal/evaluate"
)

// --- Infrastructure exclusion ---

// TestExclusionOf_InfrastructureOnly_ReturnsExclusionInfrastructure verifies that
// a run whose only failure reason is ReasonInfrastructure (the run_not_started
// condition -- a runner error or recovered panic before the subject ran) is assigned
// ExclusionInfrastructure, removing it from the pass-rate denominator. Evidence
// from a run that never started is evidence about the infrastructure, not the subject.
func TestExclusionOf_InfrastructureOnly_ReturnsExclusionInfrastructure(t *testing.T) {
	r := domain.TestResult{
		Key:     domain.RunKey{RunID: "run-1", TestName: "example", RunNumber: 1},
		Verdict: domain.VerdictFail,
		Reasons: []domain.FailureReason{domain.ReasonInfrastructure},
		Conditions: []domain.RunCondition{
			{Kind: domain.ConditionRunNotStarted, Detail: "spawn-plan failed: exec: \"claude\": executable file not found in $PATH"},
		},
	}

	got := evaluate.ExclusionOf(r)

	if got != domain.ExclusionInfrastructure {
		t.Errorf("ExclusionOf(infrastructure-only run) = %q, want %q — a run that never started carries evidence about the infrastructure, not the subject, and must be excluded from the pass-rate denominator", got, domain.ExclusionInfrastructure)
	}
}

// TestExclusionOf_StateIntegrityPrecedesInfrastructure verifies the precedence
// ordering state_integrity > infrastructure: when a run carries both
// ReasonStateIntegrity and ReasonInfrastructure, state_integrity exclusion takes
// effect.
func TestExclusionOf_StateIntegrityPrecedesInfrastructure(t *testing.T) {
	r := domain.TestResult{
		Key:     domain.RunKey{RunID: "run-1", TestName: "example", RunNumber: 1},
		Verdict: domain.VerdictFail,
		Reasons: []domain.FailureReason{domain.ReasonStateIntegrity, domain.ReasonInfrastructure},
	}

	got := evaluate.ExclusionOf(r)

	if got != domain.ExclusionStateIntegrity {
		t.Errorf("ExclusionOf(state_integrity + infrastructure) = %q, want %q — state_integrity must precede infrastructure in the exclusion precedence chain", got, domain.ExclusionStateIntegrity)
	}
}

// TestExclusionOf_SpawnFailedPrecedesInfrastructure verifies the precedence
// ordering spawn_failed > infrastructure: when a run carries DispositionSpawnFailed
// alongside ReasonInfrastructure, the spawn_failed exclusion takes effect.
func TestExclusionOf_SpawnFailedPrecedesInfrastructure(t *testing.T) {
	r := domain.TestResult{
		Key:     domain.RunKey{RunID: "run-1", TestName: "example", RunNumber: 1},
		Verdict: domain.VerdictFail,
		Reasons: []domain.FailureReason{domain.ReasonInfrastructure},
		SubjectResult: domain.SubjectResult{
			Disposition: domain.DispositionSpawnFailed,
		},
	}

	got := evaluate.ExclusionOf(r)

	if got != domain.ExclusionSpawnFailed {
		t.Errorf("ExclusionOf(spawn_failed disposition + infrastructure reason) = %q, want %q — spawn_failed must precede infrastructure in the exclusion precedence chain", got, domain.ExclusionSpawnFailed)
	}
}
