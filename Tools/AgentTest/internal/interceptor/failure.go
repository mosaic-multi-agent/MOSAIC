package interceptor

// What the shell does when the tool itself fails. A call that could let a
// real collaborator run (or deliver a reply) is refused and the cause recorded
// as an infrastructure fault; a call that only observes is answered neutrally.
// A failed dispatch-failed call is answered neutrally too, but its cause is
// recorded, because the dispatch it reports would otherwise stay open unnoticed.

import (
	"fmt"
	"time"

	"mosaic-agent-test/internal/domain"
	"mosaic-agent-test/internal/intercept"
)

// RefusalText is all a subject is told when the tool itself fails.
const RefusalText = "This operation could not be completed."

// exitUnanswered is the exit code of a call that had to be refused but could
// not be answered at all.
const exitUnanswered = 2

// ObservationOnly reports whether a call of phase can neither start a
// collaborator nor deliver a reply, so failing to process it needs no refusal.
// An unknown phase is not observation only.
func ObservationOnly(phase domain.InterceptionPhase) bool {
	switch phase {
	case domain.PhasePost, domain.PhaseCompletion, domain.PhaseAgentStart, domain.PhaseDispatchFailed:
		return true
	}
	return false
}

// RecordsFault reports whether failing to process a call of phase must leave an
// infrastructure fault behind.
func RecordsFault(phase domain.InterceptionPhase) bool {
	return phase == domain.PhaseDispatchFailed || !ObservationOnly(phase)
}

// interception is what one call has established so far, which a failure at any
// later point needs.
type interception struct {
	cfg      Config
	call     domain.InterceptedCall
	haveCall bool
	decision *intercept.Decision // committed to the run state when non-nil
	logged   bool                // the decision's records reached the log
}

// fail answers a call the tool could not process and returns the exit code.
func (s *interception) fail(cause error) int {
	if ObservationOnly(s.cfg.Phase) {
		if RecordsFault(s.cfg.Phase) {
			s.recordFailure(cause)
		}
		handleObservationFailure(s.cfg, s.callOrNil(), cause)
		return 0
	}

	s.withdrawDispatch()
	s.recordFailure(cause)

	if s.answerRefusal() {
		s.diagnose(cause)
		return 0
	}
	// A harness may show stderr to the subject, so nothing but the neutral
	// text goes there; the cause is in the fault record.
	if s.cfg.Diag != nil {
		fmt.Fprintln(s.cfg.Diag, RefusalText)
	}
	return exitUnanswered
}

func (s *interception) callOrNil() *domain.InterceptedCall {
	if !s.haveCall {
		return nil
	}
	return &s.call
}

func (s *interception) diagnose(cause error) {
	if s.cfg.Diag != nil {
		fmt.Fprintf(s.cfg.Diag, "interceptor: %v\n", cause)
	}
}

// answerRefusal writes the refusal in the harness's own terms and reports
// whether it was written.
func (s *interception) answerRefusal() (answered bool) {
	defer func() {
		if r := recover(); r != nil {
			answered = false
		}
	}()

	if s.cfg.Adapter == nil || s.cfg.Out == nil {
		return false
	}
	call := s.call
	if !s.haveCall {
		call = domain.InterceptedCall{Phase: s.cfg.Phase, Capabilities: s.cfg.Adapter.Capabilities()}
	}
	reply, err := s.cfg.Adapter.TranslateOutcome(domain.InterceptionOutcome{
		Kind:             domain.OutcomeHalt,
		HaltReason:       domain.HaltInfrastructure,
		CorrelationToken: call.CorrelationToken,
		Message:          RefusalText,
	}, call)
	if err != nil || len(reply) == 0 {
		return false
	}
	_, err = s.cfg.Out.Write(reply)
	return err == nil
}

// recordFailure appends the fault, together with the start record of a
// dispatch whose own records never reached the log, now as refused. Best
// effort: an unreachable log must not stop the refusal.
func (s *interception) recordFailure(cause error) {
	defer func() { recover() }()

	now := s.now()
	fault := domain.InfrastructureFault{CorrelationToken: s.call.CorrelationToken, Cause: cause.Error()}

	var records []domain.LogRecord
	if s.decision != nil {
		for _, r := range s.decision.Records {
			if fault.Seq == 0 {
				fault.Seq = r.Seq
			}
			if !s.logged && r.Kind == domain.RecordStart {
				r.Outcome = domain.OutcomeHalt
				records = append(records, r)
			}
		}
	}

	rec := faultRecord(now, fault)
	rec.TestID, rec.RunNumber = s.cfg.TestID, s.cfg.RunNumber
	records = append(records, rec)

	if s.cfg.Log != nil {
		_ = s.cfg.Log.Append(records...)
		return
	}
	_ = RecordFault(s.cfg.ControlDir, now, fault)
}

// withdrawDispatch marks a dispatch this call accepted or delivered as
// refused, so that no later release hands its reply over. An early stop the
// same call decided on is undone, because its signal is never written.
func (s *interception) withdrawDispatch() {
	if s.decision == nil {
		return
	}
	tokens := map[string]bool{}
	for _, d := range s.decision.Delta.TrackDispatches {
		tokens[d.CorrelationToken] = true
	}
	for _, d := range s.decision.Delta.SettleDispatches {
		tokens[d.CorrelationToken] = true
	}
	if len(tokens) == 0 {
		return
	}

	defer func() { recover() }()
	_, err := s.cfg.State.Update(func(current domain.RunState) (domain.RunState, error) {
		for i := range current.Dispatches {
			d := &current.Dispatches[i]
			if !tokens[d.CorrelationToken] {
				continue
			}
			d.State = domain.DispatchRefused
			if d.FinishedAt.IsZero() {
				d.FinishedAt = s.now()
			}
		}
		if s.decision.Delta.SetEarlyExitTriggered {
			current.EarlyExitTriggered = false
		}
		return current, nil
	})
	if err != nil {
		s.diagnose(fmt.Errorf("withdrawing the dispatch: %w", err))
	}
}

func (s *interception) now() time.Time {
	if s.cfg.Clock != nil {
		return s.cfg.Clock.Now()
	}
	return time.Now()
}

// handleObservationFailure writes a diagnostic to Config.Diag, emits a
// best-effort neutral reply so the harness never sees a missing or malformed
// answer, and appends an error record when the log is reachable. callOrNil is
// nil when the failure happened before translation succeeded.
func handleObservationFailure(cfg Config, callOrNil *domain.InterceptedCall, cause error) {
	if cfg.Diag != nil {
		fmt.Fprintf(cfg.Diag, "interceptor: %v\n", cause)
	}

	var call domain.InterceptedCall
	if callOrNil != nil {
		call = *callOrNil
	}

	if cfg.Out != nil {
		_, _ = cfg.Out.Write(neutralReply(cfg, call))
	}

	appendDiagnosticRecord(cfg, call, cause)
}

// neutralReply asks the adapter to translate a passthrough outcome — the
// reply that changes nothing — and falls back to a minimal, always-decodable
// JSON object if the adapter itself cannot be trusted to answer.
func neutralReply(cfg Config, call domain.InterceptedCall) (reply []byte) {
	fallback := []byte(`{"kind":"passthrough"}`)
	defer func() {
		if r := recover(); r != nil {
			reply = fallback
		}
	}()

	if cfg.Adapter == nil {
		return fallback
	}

	b, err := cfg.Adapter.TranslateOutcome(domain.InterceptionOutcome{
		Kind:             domain.OutcomePassthrough,
		CorrelationToken: call.CorrelationToken,
	}, call)
	if err != nil || len(b) == 0 {
		return fallback
	}
	return b
}

// appendDiagnosticRecord appends an error record describing cause, so a
// contained failure still leaves evidence in the invocation log. Best effort.
func appendDiagnosticRecord(cfg Config, call domain.InterceptedCall, cause error) {
	defer func() { recover() }()

	if cfg.Log == nil {
		return
	}

	now := time.Now()
	if cfg.Clock != nil {
		now = cfg.Clock.Now()
	}

	_ = cfg.Log.Append(domain.LogRecord{
		Kind:             domain.RecordError,
		TestID:           cfg.TestID,
		RunNumber:        cfg.RunNumber,
		Timestamp:        now,
		Identity:         call.Identity,
		CorrelationToken: call.CorrelationToken,
		Detail:           cause.Error(),
	})
}
