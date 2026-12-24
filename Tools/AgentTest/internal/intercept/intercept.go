// Package intercept holds the pure interception decision core: given a
// normalized intercepted call and the current run state, it decides what
// happens to that call and returns the answer as data.
//
// A dispatch is accepted and tracked at the pre-invocation point, and its reply
// is handed over on a later release call. Every finish is attributed by the
// dispatch's own correlation token, never by start order or reply text.
//
// Imports domain, stubmatch and dispatches only. Performs no file, network, process or
// clock access; time enters as a parameter (Input.Now).
package intercept

import (
	"time"

	"mosaic-agent-test/internal/domain"
)

// Input is everything the decision needs. Nothing is read from ambient
// state.
type Input struct {
	Call     domain.InterceptedCall
	State    domain.RunState
	Registry domain.StubRegistry
	Groups   []domain.ParallelGroup // for tagging records with their group
	Now      time.Time              // injected; the core never reads a clock

	// RunID is the run's identifier, used to expand
	// domain.RunIDPlaceholder in stub response content and generic
	// response content before they are delivered to the subject.
	// Empty disables expansion.
	RunID string
}

// Decision is the whole answer: what to tell the harness, how the state
// must change, what to log, and what files to materialise. The core
// returns these as data and mutates nothing, so a test asserts on them
// without a filesystem.
type Decision struct {
	Outcome     domain.InterceptionOutcome
	Delta       domain.StateDelta
	Records     []domain.LogRecord
	SideEffects []domain.FileEffect
	// TerminateSubject, when true, instructs the interceptor shell to write
	// the early-exit sentinel after delivering the current answer. It is set
	// on the decision that finishes the last of dispatches 1 to
	// EarlyExitThreshold.
	TerminateSubject bool
}

// Decide handles every interception phase, selected by Input.Call.Phase. The
// harness's own events (agent start, post, completion) are observation only:
// they are attributed to no dispatch.
func Decide(in Input) (Decision, error) {
	switch in.Call.Phase {
	case domain.PhasePre:
		return decideAccept(in), nil
	case domain.PhaseRelease:
		return decideRelease(in), nil
	case domain.PhaseDispatchFailed:
		return decideDispatchFailed(in), nil
	default:
		return passthroughDecision(in), nil
	}
}

func passthroughDecision(in Input) Decision {
	return Decision{Outcome: domain.InterceptionOutcome{
		Kind:             domain.OutcomePassthrough,
		CorrelationToken: in.Call.CorrelationToken,
	}}
}

// startRecord describes one intercepted call at the pre-invocation point.
func startRecord(in Input, seq, ordinal int, kind domain.OutcomeKind) domain.LogRecord {
	msg := in.Call.Message
	return domain.LogRecord{
		Kind:             domain.RecordStart,
		TestID:           in.State.TestID,
		RunNumber:        in.State.RunNumber,
		Timestamp:        in.Now,
		Seq:              seq,
		Ordinal:          ordinal,
		Identity:         in.Call.Identity,
		Group:            groupFor(in.Call.Identity, in.Groups),
		CorrelationToken: in.Call.CorrelationToken,
		Outcome:          kind,
		Message:          &msg,
	}
}

// groupFor reports the declared parallel group id belongs to, or "" when
// ungrouped.
func groupFor(id domain.CollaboratorIdentity, groups []domain.ParallelGroup) string {
	for _, g := range groups {
		for _, member := range g.Members {
			if member == id {
				return g.Name
			}
		}
	}
	return ""
}
