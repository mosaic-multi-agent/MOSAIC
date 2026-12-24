// Accepting, releasing and failing a dispatch.
package intercept

import (
	"encoding/json"
	"strings"

	"mosaic-agent-test/internal/dispatches"
	"mosaic-agent-test/internal/domain"
	"mosaic-agent-test/internal/stubmatch"
)

// closedMessage is what the harness is told when a dispatch cannot be answered.
const closedMessage = "This operation could not be completed."

// decideAccept numbers a new dispatch and either accepts it, choosing its
// reply, or refuses it.
func decideAccept(in Input) Decision {
	id := in.Call.Identity
	seq := in.State.SequenceCounter + 1
	ordinal := in.State.CollaboratorCounters[id.Key()] + 1
	token := in.Call.CorrelationToken

	if in.Call.Message.Extraction == domain.ExtractionFailed || id.IsZero() {
		d := refuse(in, seq, ordinal, domain.HaltExtractionFailed,
			"This operation could not be understood and cannot proceed.")
		d.Records = append(d.Records, domain.LogRecord{
			Kind:             domain.RecordError,
			TestID:           in.State.TestID,
			RunNumber:        in.State.RunNumber,
			Timestamp:        in.Now,
			Seq:              seq,
			CorrelationToken: token,
			Event:            domain.RunEventExtractionFailed,
		})
		return d
	}

	var d Decision
	result := matchDispatch(in, seq, ordinal)
	reply, effects, found := chooseReply(in, result)
	switch {
	case len(result.Ambiguous) > 0:
		d = refuseAmbiguous(in, seq, ordinal, result.Ambiguous)
	case found:
		d = Decision{
			Outcome:     domain.InterceptionOutcome{Kind: domain.OutcomeAccept, CorrelationToken: token},
			SideEffects: effects,
		}
		tracked := trackedDispatch(in, seq, domain.DispatchWaiting)
		tracked.Reply = reply
		if result.Matched {
			tracked.ReleaseWhen = result.Stub.ReleaseWhen
		}
		d.Delta = domain.StateDelta{SequenceIncrement: 1, TrackDispatches: []domain.TrackedDispatch{tracked}}
		d.Records = []domain.LogRecord{startRecord(in, seq, ordinal, d.Outcome.Kind)}
		d.Records = append(d.Records, extractionRecords(in, seq)...)
	default:
		d = refuse(in, seq, ordinal, domain.HaltUnmatched, "This operation was not expected in this run.")
		d.Records = append(d.Records, extractionRecords(in, seq)...)
		d.Records = append(d.Records, domain.LogRecord{
			Kind:      domain.RecordRun,
			TestID:    in.State.TestID,
			RunNumber: in.State.RunNumber,
			Timestamp: in.Now,
			Event:     domain.RunEventUnmatchedInvocation,
		})
	}
	d.Delta.CollaboratorIncrements = map[string]int{id.Key(): 1}
	return d
}

// matchDispatch chooses the stubs for the dispatch numbered seq.
func matchDispatch(in Input, seq, ordinal int) stubmatch.Result {
	earlier := make([]dispatches.Dispatch, 0, len(in.State.Dispatches))
	for _, d := range in.State.Dispatches {
		earlier = append(earlier, dispatches.Dispatch{Seq: d.Seq, Identity: d.Identity, Message: d.Message})
	}
	return stubmatch.MatchCall(in.Registry, stubmatch.Call{
		Dispatch: dispatches.Dispatch{Seq: seq, Identity: in.Call.Identity, Message: in.Call.Message},
		Ordinal:  ordinal,
		Earlier:  earlier,
		RunID:    in.RunID,
	})
}

// chooseReply returns the reply text and declared files for a dispatch: its
// stub's, or the generic response when the registry's policy provides one.
func chooseReply(in Input, result stubmatch.Result) (reply string, effects []domain.FileEffect, found bool) {
	var raw json.RawMessage
	switch {
	case len(result.Ambiguous) > 0:
		return "", nil, false
	case result.Matched:
		raw, effects = result.Stub.Response, result.Stub.SideEffects
	case result.Policy == domain.UnmatchedGenericResponse:
		raw = result.GenericResponse
	default:
		return "", nil, false
	}
	return placeholderValues(in).ExpandJSON(string(raw)), effects, true
}

// placeholderValues are the values authored content takes for this call.
func placeholderValues(in Input) domain.PlaceholderValues {
	return domain.PlaceholderValues{RunID: in.RunID, AgentInstanceID: in.Call.Message.AgentInstanceID}
}

// refuseAmbiguous refuses a dispatch that several stubs fit equally well. The
// test setup is at fault, not the orchestrator, so it is recorded as a failure
// of the test tool.
func refuseAmbiguous(in Input, seq, ordinal int, candidates []domain.Stub) Decision {
	labels := make([]string, len(candidates))
	for i, stub := range candidates {
		labels[i] = stubmatch.Label(stub)
	}
	d := refuse(in, seq, ordinal, domain.HaltInfrastructure, closedMessage)
	d.Records = append(d.Records, extractionRecords(in, seq)...)
	d.Records = append(d.Records, domain.LogRecord{
		Kind:             domain.RecordRun,
		TestID:           in.State.TestID,
		RunNumber:        in.State.RunNumber,
		Timestamp:        in.Now,
		Seq:              seq,
		CorrelationToken: in.Call.CorrelationToken,
		Event:            domain.RunEventInfrastructureFault,
		Detail:           "stubs fit this dispatch equally well: " + strings.Join(labels, "; "),
	})
	return d
}

// refuse numbers and tracks a dispatch that is halted at the pre-invocation
// point. The refusal is its answer, so the dispatch is finished here.
func refuse(in Input, seq, ordinal int, reason domain.HaltReason, message string) Decision {
	outcome := domain.InterceptionOutcome{
		Kind:             domain.OutcomeHalt,
		HaltReason:       reason,
		CorrelationToken: in.Call.CorrelationToken,
		Message:          message,
	}
	tracked := trackedDispatch(in, seq, domain.DispatchRefused)
	tracked.FinishedAt = in.Now
	d := Decision{
		Outcome: outcome,
		Delta:   domain.StateDelta{SequenceIncrement: 1, TrackDispatches: []domain.TrackedDispatch{tracked}},
		Records: []domain.LogRecord{startRecord(in, seq, ordinal, outcome.Kind)},
	}
	finishDispatch(in, &d, seq)
	return d
}

func trackedDispatch(in Input, seq int, state domain.DispatchState) domain.TrackedDispatch {
	message := in.Call.Message
	message.Raw = ""
	return domain.TrackedDispatch{
		Seq:              seq,
		CorrelationToken: in.Call.CorrelationToken,
		Identity:         in.Call.Identity,
		Message:          message,
		State:            state,
		StartedAt:        in.Now,
	}
}

// decideRelease answers whether an accepted dispatch's reply may be delivered,
// and delivers it when it may.
func decideRelease(in Input) Decision {
	token := in.Call.CorrelationToken
	dispatch, known := findDispatch(in.State, token)
	if !known {
		return unknownRelease(in)
	}

	deliver := Decision{Outcome: domain.InterceptionOutcome{
		Kind:             domain.OutcomeDeliver,
		CorrelationToken: token,
		Reply:            dispatch.Reply,
	}}

	switch dispatch.State {
	case domain.DispatchDelivered:
		return deliver
	case domain.DispatchWaiting:
		// Time passing never releases a held reply: only the awaited event does.
		if in.State.EarlyExitTriggered ||
			!dispatches.Released(dispatch.ReleaseWhen, dispatches.FromTracked(in.State.Dispatches), in.RunID) {
			return Decision{Outcome: domain.InterceptionOutcome{Kind: domain.OutcomeWait, CorrelationToken: token}}
		}
		finish(in, &deliver, dispatch, domain.DispatchDelivered, domain.FinishDelivered)
		return deliver
	default:
		return Decision{Outcome: domain.InterceptionOutcome{
			Kind:             domain.OutcomeHalt,
			HaltReason:       domain.HaltDispatchClosed,
			CorrelationToken: token,
			Message:          closedMessage,
		}}
	}
}

// unknownRelease refuses a release that names no tracked dispatch and records
// the fault.
func unknownRelease(in Input) Decision {
	cause := "release call without a correlation token"
	if in.Call.CorrelationToken != "" {
		cause = "release call for an unknown correlation token"
	}
	return Decision{
		Outcome: domain.InterceptionOutcome{
			Kind:             domain.OutcomeHalt,
			HaltReason:       domain.HaltInfrastructure,
			CorrelationToken: in.Call.CorrelationToken,
			Message:          closedMessage,
		},
		Records: []domain.LogRecord{{
			Kind:             domain.RecordRun,
			TestID:           in.State.TestID,
			RunNumber:        in.State.RunNumber,
			Timestamp:        in.Now,
			CorrelationToken: in.Call.CorrelationToken,
			Event:            domain.RunEventInfrastructureFault,
			Detail:           cause,
		}},
	}
}

// decideDispatchFailed finishes a waiting dispatch the harness itself failed.
// A dispatch already finished, or unknown, is left as it is.
func decideDispatchFailed(in Input) Decision {
	d := passthroughDecision(in)
	dispatch, known := findDispatch(in.State, in.Call.CorrelationToken)
	if known && dispatch.State == domain.DispatchWaiting {
		finish(in, &d, dispatch, domain.DispatchFailed, domain.FinishHarnessFailed)
	}
	return d
}

// finish settles a waiting dispatch, writes its end record and counts it
// towards the early stop.
func finish(in Input, d *Decision, dispatch domain.TrackedDispatch, state domain.DispatchState, kind domain.FinishKind) {
	d.Delta.SettleDispatches = []domain.DispatchSettlement{{
		CorrelationToken: dispatch.CorrelationToken,
		State:            state,
		At:               in.Now,
	}}

	end := domain.LogRecord{
		Kind:             domain.RecordEnd,
		TestID:           in.State.TestID,
		RunNumber:        in.State.RunNumber,
		Timestamp:        in.Now,
		Seq:              dispatch.Seq,
		Identity:         dispatch.Identity,
		Group:            groupFor(dispatch.Identity, in.Groups),
		CorrelationToken: dispatch.CorrelationToken,
		Finish:           kind,
	}
	if kind == domain.FinishDelivered {
		reply := dispatch.Reply
		end.Reply = &reply
	}
	d.Records = append(d.Records, end)

	finishDispatch(in, d, dispatch.Seq)
}

func findDispatch(state domain.RunState, token string) (domain.TrackedDispatch, bool) {
	if token == "" {
		return domain.TrackedDispatch{}, false
	}
	for _, d := range state.Dispatches {
		if d.CorrelationToken == token {
			return d, true
		}
	}
	return domain.TrackedDispatch{}, false
}

// extractionRecords reports a dispatch message that was only partly readable.
func extractionRecords(in Input, seq int) []domain.LogRecord {
	switch in.Call.Message.Extraction {
	case domain.ExtractionRecovered:
		return []domain.LogRecord{{
			Kind:      domain.RecordRun,
			TestID:    in.State.TestID,
			RunNumber: in.State.RunNumber,
			Timestamp: in.Now,
			Event:     domain.RunEventExtractionRecovered,
		}}
	case domain.ExtractionDegraded:
		return []domain.LogRecord{{
			Kind:             domain.RecordError,
			TestID:           in.State.TestID,
			RunNumber:        in.State.RunNumber,
			Timestamp:        in.Now,
			Seq:              seq,
			Identity:         in.Call.Identity,
			CorrelationToken: in.Call.CorrelationToken,
		}}
	}
	return nil
}
