package suite_test

// Tests that runs which are unusable for a reason other than a failed launch
// are repeated or excluded, and that an excluded repetition is done.

import (
	"errors"
	"testing"

	"mosaic-agent-test/internal/domain"
	"mosaic-agent-test/internal/suite"
)

func TestScheduler_UnusableRuns_AreExcludedOrRepeatedOnceAndAreDone(t *testing.T) {
	cases := map[string]struct {
		outcome   scriptedOutcome
		wantCalls int
		reason    domain.ExclusionReason
	}{
		"not set up": {scriptedOutcome{err: errors.New("provisioning failed")}, 1, domain.ExclusionInfrastructure},
		"wrong model": {scriptedOutcome{evidence: withObservedModel(passingEvidence(), "model-b")}, 1,
			domain.ExclusionModelMismatch},
		"no model evidence": {scriptedOutcome{evidence: withoutModelEvidence(passingEvidence())}, 1,
			domain.ExclusionModelEvidenceMissing},
		"fault during the run": {faults(), 2, domain.ExclusionStateIntegrity},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			runner := newRuleRunner(func(domain.RunKey, int) scriptedOutcome { return tc.outcome })
			recorder := &mockRecorder{}
			s := newScheduled(suite.Options{Runner: runner, Recorder: recorder, MaxConcurrentRuns: 1})

			result := completed(t, s, buildPlan(resolvedTest("test-a", 1, 1.0)))

			if got := len(runner.allCalls()); got != tc.wantCalls {
				t.Errorf("runner was called %d times, want %d", got, tc.wantCalls)
			}
			agg := result.Tests[0].Aggregate
			if agg.Excluded != tc.wantCalls || len(agg.Exclusions) == 0 || agg.Exclusions[0].Reason != tc.reason {
				t.Errorf("Exclusions = %+v, want %d with reason %q", agg.Exclusions, tc.wantCalls, tc.reason)
			}
			saved := recorder.saved()
			if len(saved) != 1 || len(saved[0].Attempts) != tc.wantCalls {
				t.Errorf("saved = %+v, want one repetition with %d attempts", saved, tc.wantCalls)
			}
			if result.Partial {
				t.Error("Partial = true, want an excluded repetition to count as done")
			}
		})
	}
}
