package evaluate_test

// Tests for the classification of a failed launch (a run that gives no
// evidence about the subject) and its effect on exclusion and evaluation.

import (
	"strings"
	"testing"

	"mosaic-agent-test/internal/domain"
	"mosaic-agent-test/internal/evaluate"
)

func resultEnding(sr domain.SubjectResult) domain.TestResult {
	return domain.TestResult{Key: baseKey(), SubjectResult: sr}
}

func ending(d domain.RunDisposition) domain.SubjectResult {
	return domain.SubjectResult{Disposition: d}
}

func TestIsFailedLaunch(t *testing.T) {
	retrying := domain.SubjectResult{Disposition: domain.DispositionTimedOut, InProviderRetry: true}
	cases := []struct {
		name string
		sr   domain.SubjectResult
		want bool
	}{
		{"spawn failed", ending(domain.DispositionSpawnFailed), true},
		{"timeout in provider retries", retrying, true},
		{"timeout after retries were over", domain.SubjectResult{
			Disposition: domain.DispositionTimedOut, HarnessError: "rate limited"}, false},
		{"plain timeout", ending(domain.DispositionTimedOut), false},
		{"completed", ending(domain.DispositionCompleted), false},
		{"early exit while retrying", domain.SubjectResult{
			Disposition: domain.DispositionEarlyExit, InProviderRetry: true}, false},
		{"turn limit", ending(domain.DispositionTurnLimit), false},
		{"infrastructure stop", ending(domain.DispositionInfrastructureStop), false},
		{"cancelled spawn failure", domain.SubjectResult{
			Disposition: domain.DispositionSpawnFailed, Cancelled: true}, false},
		{"cancelled in retries", domain.SubjectResult{
			Disposition: domain.DispositionTimedOut, InProviderRetry: true, Cancelled: true}, false},
		{"run never set up", domain.SubjectResult{}, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := evaluate.IsFailedLaunch(resultEnding(tc.sr)); got != tc.want {
				t.Errorf("IsFailedLaunch = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestFailedLaunch_IsExcludedAndRetriedWhateverTheModelEvidence(t *testing.T) {
	endings := map[string]domain.SubjectResult{
		"spawn failed":       ending(domain.DispositionSpawnFailed),
		"timeout in retries": {Disposition: domain.DispositionTimedOut, InProviderRetry: true},
	}
	models := []domain.ModelValidity{domain.ModelVerified, domain.ModelMismatch, domain.ModelNoEvidence}
	for name, sr := range endings {
		for _, validity := range models {
			t.Run(name+"/"+string(validity), func(t *testing.T) {
				r := resultEnding(sr)
				r.ModelValidity = validity

				if got := evaluate.ExclusionOf(r); got != domain.ExclusionSpawnFailed {
					t.Errorf("ExclusionOf = %q, want %q", got, domain.ExclusionSpawnFailed)
				}
				if !evaluate.NeedsRetry(r) {
					t.Errorf("NeedsRetry = false, want true")
				}
			})
		}
	}
}

func TestEvaluate_TimeoutInProviderRetries_IsEvaluatedAsAFailedStart(t *testing.T) {
	ev := baseEvidence()
	ev.SubjectResult = domain.SubjectResult{Disposition: domain.DispositionTimedOut, InProviderRetry: true}

	got := evaluate.Evaluate(ev)

	if got.Verdict != domain.VerdictFail || hasReason(got.Reasons, domain.ReasonTimeout) {
		t.Errorf("Verdict/Reasons = %q/%v, want FAIL without a timeout", got.Verdict, got.Reasons)
	}
	if !hasConditionKind(got.Conditions, domain.ConditionSubjectNeverStarted) {
		t.Errorf("Conditions = %+v, want %q", got.Conditions, domain.ConditionSubjectNeverStarted)
	}
	for _, a := range got.Assertions {
		if a.Outcome != domain.AssertionNotEvaluated {
			t.Errorf("assertion %q = %q, want not evaluated", a.Class, a.Outcome)
		}
	}
}

func TestEvaluate_TimeoutOutsideProviderRetries_StaysATimeout(t *testing.T) {
	ev := baseEvidence()
	ev.SubjectResult = domain.SubjectResult{Disposition: domain.DispositionTimedOut, HarnessError: "rate limited"}

	got := evaluate.Evaluate(ev)

	if got.Verdict != domain.VerdictTimeout || !hasReason(got.Reasons, domain.ReasonTimeout) {
		t.Errorf("Verdict/Reasons = %q/%v, want TIMEOUT", got.Verdict, got.Reasons)
	}
}

func TestLaunchFailureMessage(t *testing.T) {
	cases := []struct {
		name string
		sr   domain.SubjectResult
		want string
	}{
		{"harness text wins", domain.SubjectResult{HarnessError: "usage limit reached", Stderr: "other", ExitCode: 1},
			"usage limit reached"},
		{"first non-blank error line", domain.SubjectResult{Stderr: "\n  \nNot logged in\nmore", ExitCode: 1},
			"Not logged in"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := evaluate.LaunchFailureMessage(resultEnding(tc.sr))

			if strings.TrimSpace(got) != tc.want {
				t.Errorf("LaunchFailureMessage = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestLaunchFailureMessage_WithoutAnyText_NamesTheExitCode(t *testing.T) {
	got := evaluate.LaunchFailureMessage(resultEnding(domain.SubjectResult{Stderr: " \n", ExitCode: 37}))

	if !strings.Contains(got, "37") {
		t.Errorf("LaunchFailureMessage = %q, want it to name exit code 37", got)
	}
}
