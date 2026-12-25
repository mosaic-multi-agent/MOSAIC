package domain

// Verdict is the outcome of evaluating one run against a test definition.
type Verdict string

const (
	VerdictPass    Verdict = "PASS"
	VerdictFail    Verdict = "FAIL"
	VerdictTimeout Verdict = "TIMEOUT"
)

// VerdictNotRun is the aggregate verdict of a test without any result. It is
// in no verdict count and is never the verdict of a run.
const VerdictNotRun Verdict = "NOT_RUN"

// FailureReason names why a verdict was not VerdictPass.
type FailureReason string

const (
	// An assertion the test declared did not hold.
	ReasonAssertion FailureReason = "ASSERTION"
	// A lock was reclaimed, so a state update may have been lost and the
	// verdict rests on possibly-wrong state. Reported distinctly so an
	// infrastructure fault is never mistaken for a subject regression.
	ReasonStateIntegrity FailureReason = "STATE_INTEGRITY"
	// The run exceeded its timeout. A distinct verdict, not a species of FAIL.
	ReasonTimeout FailureReason = "TIMEOUT"
	// The tool itself could not complete the run.
	ReasonInfrastructure FailureReason = "INFRASTRUCTURE"
	// A reply held back by a release condition was never released.
	ReasonReplyHeld FailureReason = "REPLY_HELD"
)
