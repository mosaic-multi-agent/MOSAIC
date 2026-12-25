package evaluate

import (
	"fmt"
	"strings"

	"mosaic-agent-test/internal/domain"
)

// Aggregate combines the results of a test's repetitions against its
// declared pass rate. A test without any result is VerdictNotRun.
//
// An excluded run is skipped for the denominator and recorded in Exclusions
// with the reason it was excluded, so the report can say why a run did not
// count without a reader inspecting a retained sandbox. len(Exclusions)
// always equals Excluded.
//
// InfrastructureFailure is set when two or more runs in one repetition set
// were excluded for the SAME reason — a fault that recurred after its single
// retry — or on a single runner error, which needs no threshold because it was
// never retried. A fault of the tool recorded during a run without a runner
// error is retried, so it falls under the two-occurrence threshold and one
// that the retry recovers from does not fail the test. Requiring the same
// reason preserves the existing state-integrity behaviour exactly and stops
// one state-integrity fault plus one unrelated spawn failure from being read
// as a recurrence.
func Aggregate(results []domain.TestResult, policy domain.RepetitionPolicy) domain.AggregateResult {
	out := domain.AggregateResult{
		Runs:             results,
		RequiredPassRate: policy.PassRate,
		TotalCost:        domain.CostReport{Attribution: domain.AttributionAttributed},
		Exclusions:       []domain.ExcludedRun{}, // always initialized; wire renders [] not null
	}

	exclusionReasonCounts := make(map[domain.ExclusionReason]int)
	infrastructureReason := false

	for _, r := range results {
		if out.TestName == "" {
			out.TestName = r.Key.TestName
		}
		if out.NumericID == 0 {
			out.NumericID = r.NumericID
		}

		// A runner error was never retried, so one occurrence is enough,
		// whatever the run is excluded for.
		if r.RunnerError {
			infrastructureReason = true
		}

		reason := ExclusionOf(r)
		if reason != "" {
			exclusionReasonCounts[reason]++
			// Preserve InfrastructureFailure for infrastructure-excluded runs.
			// Mechanism #2 (the direct hasReason check in the counted-run block
			// below) no longer reaches these runs because they continue before
			// that block. Setting the flag here ensures InfrastructureFailure
			// is still set when an infra-only run is excluded.
			// A fault recorded during a run was retried, so it is left to the
			// recurrence threshold below.
			neverRetried := reason == domain.ExclusionInfrastructure && !isRecordedFault(r)
			if neverRetried || isModelExclusion(reason) {
				infrastructureReason = true
			}
			out.Excluded++
			out.Exclusions = append(out.Exclusions, domain.ExcludedRun{
				Key:               r.Key,
				Reason:            reason,
				TerminationReason: r.TerminationReason,
				Detail:            exclusionDetail(r, reason),
			})
			continue
		}

		out.Counted++
		out.TotalCost = out.TotalCost.Add(r.Cost)
		if r.Verdict == domain.VerdictPass {
			out.Passed++
		}
		if hasReason(r.Reasons, domain.ReasonInfrastructure) {
			infrastructureReason = true
		}
	}

	if out.Counted > 0 {
		out.PassRate = float64(out.Passed) / float64(out.Counted)
	}

	// InfrastructureFailure is set when:
	//  - any exclusion reason recurred (same reason appearing 2+ times means
	//    the fault persisted after its single retry), or
	//  - a runner error, an invalid-model exclusion or a counted run carrying
	//    ReasonInfrastructure was seen (never retried, so no two-occurrence
	//    threshold applies).
	for _, count := range exclusionReasonCounts {
		if count >= 2 {
			out.InfrastructureFailure = true
			break
		}
	}
	if infrastructureReason {
		out.InfrastructureFailure = true
	}

	switch {
	case len(results) == 0:
		out.Verdict = domain.VerdictNotRun
	case out.InfrastructureFailure:
		out.Verdict = domain.VerdictFail
		out.Reasons = append(out.Reasons, domain.ReasonInfrastructure)
	case out.Counted == 0:
		out.Verdict = domain.VerdictFail
	case out.PassRate >= policy.PassRate:
		out.Verdict = domain.VerdictPass
	default:
		out.Verdict = domain.VerdictFail
	}

	return out
}

// exclusionDetail returns a human-readable explanation for why a run was
// excluded, sufficient to understand the exclusion without inspecting the
// retained sandbox. Never returns the empty string.
func exclusionDetail(r domain.TestResult, reason domain.ExclusionReason) string {
	switch reason {
	case domain.ExclusionModelMismatch, domain.ExclusionModelEvidenceMissing:
		return r.ModelValidityDetail
	case domain.ExclusionSpawnFailed:
		if r.SubjectResult.HarnessError != "" {
			return "harness failed: " + r.SubjectResult.HarnessError
		}
		if r.SubjectResult.Stderr != "" {
			return "harness process exited non-zero: " + r.SubjectResult.Stderr
		}
		if r.SubjectResult.ExitCode != 0 {
			return fmt.Sprintf("harness process exited non-zero (exit status %d)", r.SubjectResult.ExitCode)
		}
		return "harness process exited non-zero"
	case domain.ExclusionStateIntegrity:
		return "lock was reclaimed; one or more state updates may have been lost"
	case domain.ExclusionInfrastructure:
		var causes []string
		for _, c := range r.Conditions {
			if c.Kind == domain.ConditionInfrastructureFault {
				causes = append(causes, c.Detail)
			}
		}
		if len(causes) > 0 {
			return "the test tool failed during the run: " + strings.Join(causes, "; ")
		}
		// Extract the runner error detail from conditions if available.
		for _, c := range r.Conditions {
			if c.Kind == domain.ConditionRunNotStarted && c.Detail != "" {
				return "runner/deploy error before subject started: " + c.Detail
			}
		}
		return "infrastructure failure prevented the attempt from starting"
	default:
		return string(reason)
	}
}

// hasReason reports whether reasons contains want.
func hasReason(reasons []domain.FailureReason, want domain.FailureReason) bool {
	for _, r := range reasons {
		if r == want {
			return true
		}
	}
	return false
}

// isRecordedFault reports whether r ran and recorded a fault of the tool, as
// opposed to never having started.
func isRecordedFault(r domain.TestResult) bool {
	return hasCondition(r.Conditions, domain.ConditionInfrastructureFault) &&
		!hasCondition(r.Conditions, domain.ConditionRunNotStarted)
}

// hasCondition reports whether conditions holds one of kind.
func hasCondition(conditions []domain.RunCondition, kind domain.RunConditionKind) bool {
	for _, c := range conditions {
		if c.Kind == kind {
			return true
		}
	}
	return false
}

// isModelExclusion reports whether reason is one of the invalid-subject-model
// exclusions, which are infrastructure failures on their own and are never
// retried, so no recurrence threshold applies.
func isModelExclusion(reason domain.ExclusionReason) bool {
	return reason == domain.ExclusionModelMismatch || reason == domain.ExclusionModelEvidenceMissing
}
