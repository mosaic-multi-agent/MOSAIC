package runprogress_test

// Tests for the figures of a continued suite and of runs without a result.

import (
	"testing"

	"mosaic-agent-test/internal/domain"
	"mosaic-agent-test/internal/runprogress"
)

func TestModel_Tally_CountsRepetitionsDoneEarlierAsFinished(t *testing.T) {
	m := foldAll(runprogress.Model{}, []domain.ProgressEvent{{Kind: domain.ProgressSuiteStarted, TotalRuns: 5, DoneRuns: 2}})

	if got, want := m.Tally(), (runprogress.Tally{Finished: 2, Remaining: 3}); got != want {
		t.Errorf("Tally = %+v, want %+v", got, want)
	}
}

func TestModel_Tally_DroppedRunLeavesRunningAndIsNotFinished(t *testing.T) {
	key := domain.RunKey{RunID: "r1", TestName: "test-a", RunNumber: 1}

	m := foldAll(runprogress.Model{}, []domain.ProgressEvent{
		{Kind: domain.ProgressSuiteStarted, TotalRuns: 3},
		{Kind: domain.ProgressTestStarted, Run: key},
		{Kind: domain.ProgressRunDropped, Run: key, LaunchFailure: "no start"},
	})

	if got, want := m.Tally(), (runprogress.Tally{Remaining: 3}); got != want {
		t.Errorf("Tally = %+v, want %+v", got, want)
	}
	if running := m.Running(); len(running) != 0 {
		t.Errorf("Running = %+v, want none", running)
	}
}
