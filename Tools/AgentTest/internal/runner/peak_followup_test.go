package runner_test

import (
	"testing"
	"time"

	"mosaic-agent-test/internal/domain"
	"mosaic-agent-test/internal/runner"
)

func TestBuildEvidence_FollowUpDoesNotRaiseAGroupsPeakConcurrency(t *testing.T) {
	planner := domain.CollaboratorIdentity{ToolName: "Task", AgentIdentity: "planner"}
	reviewer := domain.CollaboratorIdentity{ToolName: "Task", AgentIdentity: "plan-reviewer"}
	req := newRequest("peak-follow-up")
	req.Test.Definition.ParallelGroups = []domain.ParallelGroup{
		{Name: "planning", Members: []domain.CollaboratorIdentity{planner, reviewer}},
	}
	t0 := time.Date(2026, 8, 7, 12, 0, 0, 0, time.UTC)
	record := func(kind domain.RecordKind, seq int, token string, id domain.CollaboratorIdentity, second int) domain.LogRecord {
		return domain.LogRecord{
			Kind: kind, Seq: seq, CorrelationToken: token, Identity: id, Group: "planning",
			Timestamp: t0.Add(time.Duration(second) * time.Second),
		}
	}
	// The planner finishes and two more reviews start while the first runs.
	snap := runner.Snapshot{
		Records: []domain.LogRecord{
			record(domain.RecordStart, 1, "a", planner, 0),
			record(domain.RecordStart, 2, "b", reviewer, 1),
			record(domain.RecordEnd, 1, "a", planner, 2),
			record(domain.RecordStart, 3, "c", reviewer, 3),
			record(domain.RecordStart, 4, "d", reviewer, 4),
			record(domain.RecordEnd, 2, "b", reviewer, 5),
			record(domain.RecordEnd, 3, "c", reviewer, 6),
			record(domain.RecordEnd, 4, "d", reviewer, 7),
		},
	}

	evidence := runner.BuildEvidence(req, snap, domain.CostReport{}, 0)

	if got := evidence.PeakConcurrency["planning"]; got != 2 {
		t.Errorf(`evidence.PeakConcurrency["planning"] = %d, want 2`, got)
	}
}
