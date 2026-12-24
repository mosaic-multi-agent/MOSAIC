package intercept_test

// Direct delivery: a dispatch is accepted and numbered, and its reply is handed
// over on a later release call.

import (
	"encoding/json"
	"testing"

	"mosaic-agent-test/internal/domain"
)

const directReply = `{"status_code":"SUCCESS"}`

func TestDirect_Pre_AcceptsNumbersAndRecordsAWaitingDispatch(t *testing.T) {
	s := newDirectSession(t, directRegistry(directStub("researcher", 1, directReply)))

	d := s.pre("researcher", "tok-1")

	if d.Outcome.Kind != domain.OutcomeAccept {
		t.Fatalf("outcome = %q, want accept", d.Outcome.Kind)
	}
	if d.Outcome.Reply != "" {
		t.Errorf("accept carries reply %q, want none", d.Outcome.Reply)
	}
	if d.Outcome.CorrelationToken != "tok-1" {
		t.Errorf("token = %q, want tok-1", d.Outcome.CorrelationToken)
	}
	if len(s.records) != 1 || s.records[0].Kind != domain.RecordStart {
		t.Fatalf("records = %+v, want one start record", s.records)
	}
	if s.records[0].Seq != 1 || s.records[0].Outcome != domain.OutcomeAccept {
		t.Errorf("start record seq/outcome = %d/%q, want 1/accept", s.records[0].Seq, s.records[0].Outcome)
	}
	start := s.records[0]
	if start.CorrelationToken != "tok-1" || start.Identity != agentID("researcher") {
		t.Errorf("start record token/identity = %q/%+v, want tok-1/researcher", start.CorrelationToken, start.Identity)
	}
	if start.Message == nil || start.Message.AgentInstanceID != "researcher#1" || start.Message.TaskDescription != "do work" {
		t.Errorf("start record message = %+v, want the dispatched task", start.Message)
	}
	got := s.tracked("tok-1")
	if got.Seq != 1 || got.State != domain.DispatchWaiting || got.Identity != agentID("researcher") {
		t.Errorf("tracked = %+v, want seq 1, waiting, researcher", got)
	}
	if !got.StartedAt.Equal(s.now) || !got.FinishedAt.IsZero() {
		t.Errorf("times = %v/%v, want started now and not finished", got.StartedAt, got.FinishedAt)
	}
	if got.Message.TaskDescription != "do work" || got.Message.Raw != "" {
		t.Errorf("message = %+v, want the parsed message without its raw text", got.Message)
	}
}

func TestDirect_Pre_ReturnsTheStubsSideEffectsBeforeAnyDelivery(t *testing.T) {
	stub := directStub("researcher", 1, directReply)
	stub.SideEffects = []domain.FileEffect{{Path: "out/report.md", Content: "body"}}
	s := newDirectSession(t, directRegistry(stub))

	d := s.pre("researcher", "tok-1")

	if d.Outcome.Kind != domain.OutcomeAccept {
		t.Fatalf("outcome = %q, want accept", d.Outcome.Kind)
	}
	if len(d.SideEffects) != 1 || d.SideEffects[0].Path != "out/report.md" {
		t.Errorf("side effects = %+v, want the stub's file", d.SideEffects)
	}
}

func TestDirect_Release_DeliversTheReplyAtOnceAndEndsTheDispatch(t *testing.T) {
	s := newDirectSession(t, directRegistry(directStub("researcher", 1, directReply)))
	s.pre("researcher", "tok-1")

	d := s.release("tok-1")

	assertDelivered(t, d, directReply)
	end := s.onlyEnd("tok-1")
	if end.Seq != 1 || end.Identity != agentID("researcher") || end.Finish != domain.FinishDelivered {
		t.Errorf("end = %+v, want seq 1, researcher, delivered", end)
	}
	if end.Reply == nil || *end.Reply != directReply {
		t.Errorf("end reply = %v, want %q", end.Reply, directReply)
	}
	if !end.Timestamp.Equal(s.now) {
		t.Errorf("end timestamp = %v, want the delivery time %v", end.Timestamp, s.now)
	}
	got := s.tracked("tok-1")
	if got.State != domain.DispatchDelivered || !got.FinishedAt.Equal(s.now) {
		t.Errorf("tracked = %+v, want delivered at %v", got, s.now)
	}
}

func TestDirect_Release_ReplyKeepsItsBytesApartFromTheRunID(t *testing.T) {
	authored := "{ \"status_code\" : \"SUCCESS\",\n\t\"note\": \"<a&b> \u00e9 {run_id}\" }"
	want := "{ \"status_code\" : \"SUCCESS\",\n\t\"note\": \"<a&b> \u00e9 run-42\" }"
	s := newDirectSession(t, directRegistry(directStub("researcher", 1, authored)))
	s.runID = "run-42"
	s.pre("researcher", "tok-1")

	d := s.release("tok-1")

	assertDelivered(t, d, want)
	if end := s.onlyEnd("tok-1"); end.Reply == nil || *end.Reply != want {
		t.Errorf("end reply = %v, want %q", end.Reply, want)
	}
}

func TestDirect_Release_DeliversTheGenericResponse(t *testing.T) {
	reg := directRegistry()
	reg.OnUnmatched = domain.UnmatchedGenericResponse
	reg.GenericResponse = json.RawMessage(`{"run":"{run_id}"}`)
	s := newDirectSession(t, reg)
	s.runID = "run-42"

	if d := s.pre("researcher", "tok-1"); d.Outcome.Kind != domain.OutcomeAccept {
		t.Fatalf("outcome = %q, want accept", d.Outcome.Kind)
	}
	d := s.release("tok-1")

	assertDelivered(t, d, `{"run":"run-42"}`)
}

func TestDirect_Release_RepeatedDeliversTheSameReplyWithoutASecondEnd(t *testing.T) {
	s := newDirectSession(t, directRegistry(directStub("researcher", 1, directReply)))
	s.pre("researcher", "tok-1")
	s.release("tok-1")
	finishedAt := s.tracked("tok-1").FinishedAt

	d := s.release("tok-1")

	assertDelivered(t, d, directReply)
	s.onlyEnd("tok-1")
	if !s.tracked("tok-1").FinishedAt.Equal(finishedAt) {
		t.Errorf("finish time moved on a repeated release")
	}
	if len(d.Records) != 0 {
		t.Errorf("records = %+v, want none", d.Records)
	}
}

func TestDirect_Release_WaitsWhenTheRunIsAlreadyStopped(t *testing.T) {
	s := newDirectSession(t, directRegistry(directStub("researcher", 1, directReply)))
	s.pre("researcher", "tok-1")
	s.state.EarlyExitTriggered = true

	d := s.release("tok-1")

	if d.Outcome.Kind != domain.OutcomeWait {
		t.Fatalf("outcome = %q, want wait", d.Outcome.Kind)
	}
	if len(d.Records) != 0 || s.tracked("tok-1").State != domain.DispatchWaiting {
		t.Errorf("a waiting release changed something: records %+v", d.Records)
	}
}

func TestDirect_Release_DeliveredDispatchIsRedeliveredAfterTheRunStopped(t *testing.T) {
	s := newDirectSession(t, directRegistry(directStub("researcher", 1, directReply)))
	s.pre("researcher", "tok-1")
	s.release("tok-1")
	s.state.EarlyExitTriggered = true

	d := s.release("tok-1")

	assertDelivered(t, d, directReply)
}

func TestDirect_Pre_UnmatchedUnderHaltIsNumberedAndRefused(t *testing.T) {
	s := newDirectSession(t, directRegistry())

	d := s.pre("stranger", "tok-1")

	assertHalted(t, d, domain.HaltUnmatched)
	assertNoTestVocabulary(t, d.Outcome.Message)
	got := s.tracked("tok-1")
	if got.Seq != 1 || got.State != domain.DispatchRefused {
		t.Errorf("tracked = %+v, want seq 1, refused", got)
	}
	if s.records[0].Kind != domain.RecordStart || s.records[0].Outcome != domain.OutcomeHalt {
		t.Errorf("first record = %+v, want start with outcome halt", s.records[0])
	}
}

func TestDirect_Pre_UnreadableMessageIsNumberedAndRefused(t *testing.T) {
	s := newDirectSession(t, directRegistry(directStub("researcher", 1, directReply)))

	d := s.decide(domain.InterceptedCall{
		Phase:            domain.PhasePre,
		Identity:         agentID("researcher"),
		Message:          domain.TaskMessage{Extraction: domain.ExtractionFailed},
		CorrelationToken: "tok-1",
	})

	assertHalted(t, d, domain.HaltExtractionFailed)
	got := s.tracked("tok-1")
	if got.Seq != 1 || got.State != domain.DispatchRefused {
		t.Errorf("tracked = %+v, want seq 1, refused", got)
	}
}

func TestDirect_Release_OfARefusedDispatchIsClosed(t *testing.T) {
	s := newDirectSession(t, directRegistry())
	s.pre("stranger", "tok-1")

	d := s.release("tok-1")

	assertHalted(t, d, domain.HaltDispatchClosed)
	if d.Outcome.Message != directNeutralMessage {
		t.Errorf("message = %q, want %q", d.Outcome.Message, directNeutralMessage)
	}
	if len(d.Records) != 0 {
		t.Errorf("records = %+v, want none", d.Records)
	}
}

func TestDirect_Release_UnknownOrEmptyTokenIsAFault(t *testing.T) {
	for name, token := range map[string]string{"unknown": "nope", "empty": ""} {
		t.Run(name, func(t *testing.T) {
			s := newDirectSession(t, directRegistry(directStub("researcher", 1, directReply)))
			s.pre("researcher", "tok-1")

			d := s.release(token)

			assertHalted(t, d, domain.HaltInfrastructure)
			if d.Outcome.Message != directNeutralMessage {
				t.Errorf("message = %q, want %q", d.Outcome.Message, directNeutralMessage)
			}
			if len(d.Records) != 1 || d.Records[0].Kind != domain.RecordRun ||
				d.Records[0].Event != domain.RunEventInfrastructureFault || d.Records[0].Detail == "" {
				t.Errorf("records = %+v, want one infrastructure fault with a cause", d.Records)
			}
			if s.tracked("tok-1").State != domain.DispatchWaiting {
				t.Errorf("the other dispatch was touched")
			}
		})
	}
}

func TestDirect_Apply_DoesNotChangeItsReceiver(t *testing.T) {
	before := baseState()
	before.Dispatches = []domain.TrackedDispatch{{CorrelationToken: "a", State: domain.DispatchWaiting}}

	after := before.Apply(domain.StateDelta{
		SettleDispatches: []domain.DispatchSettlement{{CorrelationToken: "a", State: domain.DispatchDelivered, At: directEpoch}},
	})

	if after.Dispatches[0].State != domain.DispatchDelivered {
		t.Errorf("after = %+v, want delivered", after.Dispatches[0])
	}
	if before.Dispatches[0].State != domain.DispatchWaiting {
		t.Errorf("receiver was modified: %+v", before.Dispatches[0])
	}
}

func TestDirect_Apply_SettlingAFinishedDispatchHasNoEffect(t *testing.T) {
	state := baseState()
	state = state.Apply(domain.StateDelta{TrackDispatches: []domain.TrackedDispatch{{CorrelationToken: "a", State: domain.DispatchWaiting}}})
	state = state.Apply(domain.StateDelta{SettleDispatches: []domain.DispatchSettlement{{CorrelationToken: "a", State: domain.DispatchFailed, At: directEpoch}}})

	state = state.Apply(domain.StateDelta{SettleDispatches: []domain.DispatchSettlement{{CorrelationToken: "a", State: domain.DispatchDelivered, At: directEpoch.Add(1)}}})

	if len(state.Dispatches) != 1 {
		t.Fatalf("dispatches = %+v, want one", state.Dispatches)
	}
	if state.Dispatches[0].State != domain.DispatchFailed || !state.Dispatches[0].FinishedAt.Equal(directEpoch) {
		t.Errorf("dispatch = %+v, want failed at the first settlement", state.Dispatches[0])
	}
}
