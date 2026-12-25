package suite

// How an error or panic of the runner is recorded. Without positive evidence
// that the subject was launched, the run is recorded as not started.

import (
	"errors"

	"mosaic-agent-test/internal/domain"
)

// recordRunnerError is the result recorded for an attempt whose runner returned
// err together with returned.
//
// A *domain.SubjectLaunchedError is a fault of the test tool: the evidence in
// returned is kept, apart from the subject's own failure reasons. Any other
// error is recorded as a run that did not start.
func recordRunnerError(key domain.RunKey, returned domain.TestResult, err error) domain.TestResult {
	var launched *domain.SubjectLaunchedError
	if !errors.As(err, &launched) {
		notStarted := notStartedResult(key, err.Error())
		// A harness that could not be started still says why.
		notStarted.SubjectResult = returned.SubjectResult
		return notStarted
	}

	result := returned
	result.Key = key
	result.Verdict = domain.VerdictFail
	result.RunnerError = true
	result.Reasons = toolFaultReasons(returned.Reasons)
	result.Conditions = append(append([]domain.RunCondition(nil), returned.Conditions...), domain.RunCondition{
		Kind:   domain.ConditionInfrastructureFault,
		Detail: err.Error(),
	})
	return result
}

// notStartedResult records an attempt of which nothing is known to have run, so
// the cause is the only evidence there is.
func notStartedResult(key domain.RunKey, cause string) domain.TestResult {
	return domain.TestResult{
		Key:         key,
		Verdict:     domain.VerdictFail,
		Reasons:     []domain.FailureReason{domain.ReasonInfrastructure},
		RunnerError: true,
		Conditions: []domain.RunCondition{{
			Kind:   domain.ConditionRunNotStarted,
			Detail: cause,
		}},
	}
}

// toolFaultReasons returns reasons for a run in which the tool failed: the
// subject's own reasons are dropped, and the infrastructure reason appears once,
// first.
func toolFaultReasons(reasons []domain.FailureReason) []domain.FailureReason {
	out := []domain.FailureReason{domain.ReasonInfrastructure}
	for _, r := range reasons {
		switch r {
		case domain.ReasonAssertion, domain.ReasonReplyHeld, domain.ReasonInfrastructure:
		default:
			out = append(out, r)
		}
	}
	return out
}
