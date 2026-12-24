package evaluate_test

// A result recorded from a runner error was never retried, so one occurrence is
// an infrastructure failure whatever it is excluded for. The evaluation also
// records why the model could not be verified.

import (
	"testing"

	"mosaic-agent-test/internal/domain"
	"mosaic-agent-test/internal/evaluate"
)

func TestAggregate_SingleRunnerError_IsAnInfrastructureFailureWhateverTheExclusion(t *testing.T) {
	fault := []domain.RunCondition{{Kind: domain.ConditionInfrastructureFault, Detail: "decode failed"}}
	cases := map[string]domain.TestResult{
		"tool fault": {Reasons: []domain.FailureReason{domain.ReasonInfrastructure}, Conditions: fault},
		"state integrity": {Reasons: []domain.FailureReason{domain.ReasonStateIntegrity, domain.ReasonInfrastructure},
			Conditions: fault},
		"spawn failed": {Reasons: []domain.FailureReason{domain.ReasonInfrastructure}, Conditions: fault,
			SubjectResult: domain.SubjectResult{Disposition: domain.DispositionSpawnFailed}},
		"infrastructure stop": {Reasons: []domain.FailureReason{domain.ReasonInfrastructure}, Conditions: fault,
			SubjectResult: domain.SubjectResult{Disposition: domain.DispositionInfrastructureStop}},
	}
	for name, r := range cases {
		t.Run(name, func(t *testing.T) {
			r.Verdict = domain.VerdictFail
			r.RunnerError = true

			got := aggregateAttempts(r)

			if !got.InfrastructureFailure || got.Verdict != domain.VerdictFail {
				t.Errorf("InfrastructureFailure, Verdict = %t, %q, want true, FAIL", got.InfrastructureFailure, got.Verdict)
			}
		})
	}
}

func TestEvaluate_RecordsWhyTheModelCouldNotBeVerified(t *testing.T) {
	noEvidence := domain.ObservedModelEvidence{NoEvidence: domain.NoEvidenceUnattributedUsage, Detail: "orphan usage"}
	cases := map[string]struct {
		observed    domain.ObservedModelEvidence
		disposition domain.RunDisposition
		want        domain.NoEvidenceReason
	}{
		"completed run":   {noEvidence, domain.DispositionCompleted, domain.NoEvidenceUnattributedUsage},
		"spawn failed":    {noEvidence, domain.DispositionSpawnFailed, domain.NoEvidenceUnattributedUsage},
		"no reason named": {domain.ObservedModelEvidence{}, domain.DispositionCompleted, ""},
		"verified":        {observedModel(selectedModel), domain.DispositionCompleted, ""},
		"mismatch":        {observedModel("other-model"), domain.DispositionCompleted, ""},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			ev := baseEvidence()
			ev.ObservedSubjectModels = tc.observed
			ev.SubjectResult.Disposition = tc.disposition

			got := evaluate.Evaluate(ev)

			if got.ModelNoEvidenceReason != tc.want {
				t.Errorf("ModelNoEvidenceReason = %q, want %q", got.ModelNoEvidenceReason, tc.want)
			}
		})
	}
}
