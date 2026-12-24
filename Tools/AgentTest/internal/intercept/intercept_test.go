package intercept_test

// Tests for the pure interception decision core at the pre-invocation point:
// numbering, log records, side effects and extraction of the dispatch message.

import (
	"testing"

	"mosaic-agent-test/internal/domain"
)

const acceptedReply = `{"status_code":"SUCCESS"}`

func baseState() domain.RunState {
	return domain.RunState{
		SchemaVersion:        1,
		TestID:               "example",
		RunNumber:            1,
		SequenceCounter:      0,
		CollaboratorCounters: map[string]int{},
	}
}

func researcherSession(t *testing.T) *directSession {
	t.Helper()
	return newDirectSession(t, directRegistry(directStub("researcher", 1, acceptedReply)))
}

// preExtracted dispatches the researcher with a message of the given quality.
func preExtracted(s *directSession, message domain.TaskMessage) domain.InterceptedCall {
	return domain.InterceptedCall{
		Phase:            domain.PhasePre,
		Identity:         agentID("researcher"),
		Message:          message,
		CorrelationToken: "tok-1",
	}
}

func TestDecide_Pre_NumbersTheDispatchAndCountsItsCollaborator(t *testing.T) {
	id := agentID("researcher")
	s := newDirectSession(t, directRegistry(directStub("researcher", 2, acceptedReply)))
	s.state.SequenceCounter = 4
	s.state.CollaboratorCounters[id.Key()] = 1

	d := s.pre("researcher", "tok-1")

	if d.Delta.SequenceIncrement != 1 || d.Delta.CollaboratorIncrements[id.Key()] != 1 {
		t.Errorf("delta = %+v, want both counters advanced by one", d.Delta)
	}
	if got := s.tracked("tok-1").Seq; got != 5 {
		t.Errorf("seq = %d, want 5", got)
	}
}

func TestDecide_Pre_StartRecordDescribesTheInvocation(t *testing.T) {
	s := researcherSession(t)
	s.state.TestID, s.state.RunNumber = "example-test", 2

	d := s.pre("researcher", "tok-1")

	if len(d.Records) != 1 {
		t.Fatalf("records = %+v, want one", d.Records)
	}
	rec := d.Records[0]
	if rec.Kind != domain.RecordStart || rec.Identity != agentID("researcher") ||
		rec.TestID != "example-test" || rec.RunNumber != 2 || rec.Outcome != domain.OutcomeAccept {
		t.Errorf("start record = %+v", rec)
	}
}

func TestDecide_Pre_NoDeclaredSideEffects_ReturnsNoneToApply(t *testing.T) {
	s := researcherSession(t)

	d := s.pre("researcher", "tok-1")

	if d.Outcome.Kind != domain.OutcomeAccept || len(d.SideEffects) != 0 {
		t.Errorf("outcome = %q, side effects = %+v, want accept without any", d.Outcome.Kind, d.SideEffects)
	}
}

func TestDecide_ExtractionRecovered_ProceedsAndRecordsTheRecovery(t *testing.T) {
	s := researcherSession(t)

	d := s.decide(preExtracted(s, domain.TaskMessage{Extraction: domain.ExtractionRecovered}))

	if d.Outcome.Kind != domain.OutcomeAccept {
		t.Errorf("outcome = %q, want accept", d.Outcome.Kind)
	}
	if s.countEvents(domain.RunEventExtractionRecovered) != 1 {
		t.Errorf("records = %+v, want one recovery record", d.Records)
	}
}

func TestDecide_ExtractionDegraded_KnownIdentity_ProceedsWithAnErrorRecord(t *testing.T) {
	s := researcherSession(t)

	d := s.decide(preExtracted(s, domain.TaskMessage{Extraction: domain.ExtractionDegraded}))

	if d.Outcome.Kind != domain.OutcomeAccept {
		t.Errorf("outcome = %q, want accept", d.Outcome.Kind)
	}
	if !hasRecordKind(d.Records, domain.RecordError) {
		t.Errorf("records = %+v, want an error record", d.Records)
	}
}

func TestDecide_ExtractionFailed_UnknownIdentity_Halts(t *testing.T) {
	s := researcherSession(t)
	call := preExtracted(s, domain.TaskMessage{Extraction: domain.ExtractionFailed})
	call.Identity = domain.CollaboratorIdentity{}

	d := s.decide(call)

	assertHalted(t, d, domain.HaltExtractionFailed)
	if !hasRecordKind(d.Records, domain.RecordError) {
		t.Errorf("records = %+v, want an error record", d.Records)
	}
}

func hasRecordKind(records []domain.LogRecord, kind domain.RecordKind) bool {
	for _, r := range records {
		if r.Kind == kind {
			return true
		}
	}
	return false
}
