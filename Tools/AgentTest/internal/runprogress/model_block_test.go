package runprogress_test

// Tests for the blocked state in the progress model.

import (
	"testing"
	"time"

	"mosaic-agent-test/internal/domain"
	"mosaic-agent-test/internal/runprogress"
)

func blockStatus(triesLeft int) *domain.BlockStatus {
	return &domain.BlockStatus{
		Message:   "quota exceeded",
		NextTry:   time.Date(2026, 8, 7, 12, 1, 0, 0, time.UTC),
		TriesLeft: triesLeft,
	}
}

func assertBlock(t *testing.T, m runprogress.Model, want *domain.BlockStatus) {
	t.Helper()
	got := m.Block()
	switch {
	case want == nil && got != nil:
		t.Errorf("Block() = %+v, want none", got)
	case want != nil && (got == nil || *got != *want):
		t.Errorf("Block() = %+v, want %+v", got, want)
	}
}

func TestModel_Block_FollowsTheLatestEvent(t *testing.T) {
	m := foldAll(runprogress.Model{}, []domain.ProgressEvent{
		{Kind: domain.ProgressSuiteStarted, TotalRuns: 3},
		{Kind: domain.ProgressBlockStatus, Block: blockStatus(15)},
		{Kind: domain.ProgressBlockStatus, Block: blockStatus(14)},
	})

	assertBlock(t, m, blockStatus(14))
}

func TestModel_Block_IsSetByAnyKindThatCarriesIt(t *testing.T) {
	m := foldAll(runprogress.Model{}, []domain.ProgressEvent{
		{Kind: domain.ProgressRunDropped, Block: blockStatus(15)},
	})

	assertBlock(t, m, blockStatus(15))
}

func TestModel_Block_EndsWithTheNextEventWithoutOne(t *testing.T) {
	kinds := []domain.ProgressKind{
		domain.ProgressSuiteStarted, domain.ProgressTestStarted, domain.ProgressTestFinished,
		domain.ProgressRunDropped, domain.ProgressSuiteFinished,
	}
	for _, kind := range kinds {
		t.Run(string(kind), func(t *testing.T) {
			m := foldAll(runprogress.Model{}, []domain.ProgressEvent{
				{Kind: domain.ProgressBlockStatus, Block: blockStatus(15)},
			})
			assertBlock(t, m, blockStatus(15))

			m = foldAll(m, []domain.ProgressEvent{{Kind: kind}})

			assertBlock(t, m, nil)
		})
	}
}

func TestModel_Block_IsNotChangedByAnInvocation(t *testing.T) {
	m := foldAll(runprogress.Model{}, []domain.ProgressEvent{
		{Kind: domain.ProgressBlockStatus, Block: blockStatus(15)},
		{Kind: domain.ProgressInvocation},
	})

	assertBlock(t, m, blockStatus(15))
}

func TestModel_Block_NoneBeforeAnyBlock(t *testing.T) {
	assertBlock(t, runprogress.Model{}, nil)
}
