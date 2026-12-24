package dispatches_test

// Tests for listing the dispatches of a run from its invocation log.

import (
	"testing"
	"time"

	"mosaic-agent-test/internal/dispatches"
	"mosaic-agent-test/internal/domain"
)

func at(second int) time.Time {
	return time.Date(2026, 8, 7, 12, 0, second, 0, time.UTC)
}

func startOf(seq int, token string, second int) domain.LogRecord {
	return domain.LogRecord{
		Kind:             domain.RecordStart,
		Seq:              seq,
		Identity:         planner(),
		Group:            "domains",
		CorrelationToken: token,
		Timestamp:        at(second),
		Outcome:          domain.OutcomeAccept,
		Message: &domain.TaskMessage{
			OutputArtifacts: []string{token + ".md"},
			Extraction:      domain.ExtractionParsed,
		},
	}
}

func endOf(token string, second int) domain.LogRecord {
	return domain.LogRecord{Kind: domain.RecordEnd, CorrelationToken: token, Timestamp: at(second)}
}

func TestFromRecords_ListsStartRecordsInSequenceOrder(t *testing.T) {
	records := []domain.LogRecord{
		startOf(2, "b", 2),
		{Kind: domain.RecordRun, Event: domain.RunEventSubjectSpawned, Timestamp: at(0)},
		startOf(1, "a", 1),
		endOf("a", 3),
	}

	got := dispatches.FromRecords(records)

	if len(got) != 2 {
		t.Fatalf("len = %d, want 2", len(got))
	}
	first := got[0]
	if first.Seq != 1 || got[1].Seq != 2 {
		t.Errorf("sequence = %d, %d, want 1, 2", first.Seq, got[1].Seq)
	}
	if first.Identity != planner() || first.Group != "domains" || !first.StartedAt.Equal(at(1)) {
		t.Errorf("dispatch 1 = %+v, want identity, group and start time of its record", first)
	}
	if len(first.Message.OutputArtifacts) != 1 || first.Message.OutputArtifacts[0] != "a.md" {
		t.Errorf("Message.OutputArtifacts = %v, want [a.md]", first.Message.OutputArtifacts)
	}
}

func TestFromRecords_EndRecordsAreLinkedByTokenNotByPosition(t *testing.T) {
	records := []domain.LogRecord{
		startOf(1, "a", 1),
		startOf(2, "b", 2),
		endOf("b", 3),
		endOf("a", 4),
		endOf("a", 9),
	}

	got := dispatches.FromRecords(records)

	if len(got) != 2 {
		t.Fatalf("len = %d, want 2", len(got))
	}
	for i, want := range []time.Time{at(4), at(3)} {
		if !got[i].Finished || !got[i].FinishedAt.Equal(want) || got[i].Refused {
			t.Errorf("dispatch %d: finished=%v at %v refused=%v, want finished at %v, not refused",
				i+1, got[i].Finished, got[i].FinishedAt, got[i].Refused, want)
		}
	}
}

func TestFromRecords_HaltedStartIsRefusedAndFinishedAtItsStart(t *testing.T) {
	halted := startOf(1, "a", 5)
	halted.Outcome = domain.OutcomeHalt

	got := dispatches.FromRecords([]domain.LogRecord{halted})

	if len(got) != 1 {
		t.Fatalf("len = %d, want 1", len(got))
	}
	if !got[0].Refused || !got[0].Finished || !got[0].FinishedAt.Equal(at(5)) {
		t.Errorf("dispatch = %+v, want refused and finished at its own start", got[0])
	}
}

func TestFromRecords_WithoutEndRecord_IsNotFinished(t *testing.T) {
	got := dispatches.FromRecords([]domain.LogRecord{startOf(1, "a", 1), endOf("other", 2)})

	if len(got) != 1 {
		t.Fatalf("len = %d, want 1", len(got))
	}
	if got[0].Finished || got[0].Refused {
		t.Errorf("dispatch = %+v, want neither finished nor refused", got[0])
	}
}
