package analysis_test

// Tests for which dispatches are recorded as the causes of a likely-rework
// mark.

import (
	"reflect"
	"testing"

	"mosaic-log-analyzer/internal/domain"
)

func rwAssertCauses(t *testing.T, run domain.RunReport, id domain.AgentInstanceID, want ...domain.AgentInstanceID) {
	t.Helper()
	d := rwDispatchOf(t, run, id)
	if d.LikelyRework != (len(want) > 0) {
		t.Errorf("%s: likely rework = %v, want %v", id, d.LikelyRework, len(want) > 0)
	}
	if !reflect.DeepEqual(d.ReworkCauses, want) {
		t.Errorf("%s: rework causes = %v, want %v", id, d.ReworkCauses, want)
	}
}

func TestReworkCauses_PreviousOfSameTypeNotSucceeding(t *testing.T) {
	cases := []struct {
		name     string
		previous rwDispatch
	}{
		{"other status", rwClosed("coder#1", "coder", "BLOCKED", 0, 10, 1)},
		{"no status", rwClosed("coder#1", "coder", "", 0, 10, 1)},
		{"open", rwOpen("coder#1", "coder", 0, 1)},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			run := rwPriceRun(t, tc.previous, rwClosed("coder#2", "coder", "SUCCESS", 20, 30, 1))

			rwAssertCauses(t, run, "coder#2", "coder#1")
			rwAssertCauses(t, run, "coder#1")
		})
	}
}

func TestReworkCauses_LatestEndedDispatchThatNeededAction(t *testing.T) {
	// reviewer#1 ends exactly when coder#2 starts.
	run := rwPriceRun(t,
		rwClosed("coder#1", "coder", "SUCCESS", 0, 10, 1),
		rwClosed("reviewer#1", "reviewer", "COMPLETED_NEEDS_ACTION", 11, 20, 1),
		rwClosed("coder#2", "coder", "SUCCESS", 20, 30, 1),
	)

	rwAssertCauses(t, run, "coder#2", "reviewer#1")
}

func TestReworkCauses_BothConditionsContributeInInstanceOrder(t *testing.T) {
	run := rwPriceRun(t,
		rwClosed("writer#1", "writer", "BLOCKED", 0, 10, 1),
		rwClosed("auditor#1", "auditor", "COMPLETED_NEEDS_ACTION", 11, 15, 1),
		rwClosed("writer#2", "writer", "SUCCESS", 20, 30, 1),
	)

	rwAssertCauses(t, run, "writer#2", "auditor#1", "writer#1")
}

func TestReworkCauses_DispatchMeetingBothConditionsIsListedOnce(t *testing.T) {
	run := rwPriceRun(t,
		rwClosed("coder#1", "coder", "COMPLETED_NEEDS_ACTION", 0, 10, 1),
		rwClosed("coder#2", "coder", "SUCCESS", 20, 30, 1),
	)

	rwAssertCauses(t, run, "coder#2", "coder#1")
}

func TestReworkCauses_TiedLatestEndCountsOnlyThoseThatNeededAction(t *testing.T) {
	run := rwPriceRun(t,
		rwClosed("coder#1", "coder", "SUCCESS", 0, 5, 1),
		rwClosed("reviewer#1", "reviewer", "COMPLETED_NEEDS_ACTION", 6, 15, 1),
		rwClosed("tester#1", "tester", "SUCCESS", 6, 15, 1),
		rwClosed("auditor#1", "auditor", "COMPLETED_NEEDS_ACTION", 6, 15, 1),
		rwClosed("coder#2", "coder", "SUCCESS", 20, 30, 1),
	)

	rwAssertCauses(t, run, "coder#2", "auditor#1", "reviewer#1")
}

func TestReworkCauses_NeededActionBeforeALaterEndingSuccessIsNotACause(t *testing.T) {
	// The mark comes from coder#1 alone: tester#1 ends after reviewer#1.
	run := rwPriceRun(t,
		rwClosed("coder#1", "coder", "BLOCKED", 0, 5, 1),
		rwClosed("reviewer#1", "reviewer", "COMPLETED_NEEDS_ACTION", 6, 8, 1),
		rwClosed("tester#1", "tester", "SUCCESS", 6, 12, 1),
		rwClosed("coder#2", "coder", "SUCCESS", 20, 30, 1),
	)

	rwAssertCauses(t, run, "coder#2", "coder#1")
}

func TestReworkCauses_OnlyThePreviousDispatchOfTheSameTypeIsACause(t *testing.T) {
	run := rwPriceRun(t,
		rwClosed("coder#1", "coder", "BLOCKED", 0, 5, 1),
		rwClosed("coder#2", "coder", "BLOCKED", 10, 15, 1),
		rwClosed("coder#3", "coder", "SUCCESS", 20, 30, 1),
	)

	rwAssertCauses(t, run, "coder#3", "coder#2")
}

func TestReworkCauses_OnlyDispatchesAtTheLatestEndByTheStart(t *testing.T) {
	// early#1 is superseded because mid#1 ends later; late#1 ends after
	// coder#2 has started.
	run := rwPriceRun(t,
		rwClosed("coder#1", "coder", "BLOCKED", 0, 5, 1),
		rwClosed("early#1", "early", "COMPLETED_NEEDS_ACTION", 6, 8, 1),
		rwClosed("mid#1", "mid", "COMPLETED_NEEDS_ACTION", 6, 12, 1),
		rwClosed("late#1", "late", "COMPLETED_NEEDS_ACTION", 6, 25, 1),
		rwClosed("coder#2", "coder", "SUCCESS", 20, 30, 1),
	)

	rwAssertCauses(t, run, "coder#2", "coder#1", "mid#1")
}

func TestReworkCauses_NoneWithoutALikelyReworkMark(t *testing.T) {
	// The other dispatches would be causes if their followers were marked.
	run := rwPriceRun(t,
		rwClosed("reviewer#1", "reviewer", "COMPLETED_NEEDS_ACTION", 0, 5, 1),
		rwClosed("first#1", "first", "SUCCESS", 6, 8, 1),
		rwClosed("coder#1", "coder", "BLOCKED", 6, 7, 1),
		rwClosed("coder#2", "coder", "SUCCESS", rwNoTime, 30, 1),
		rwClosed("tester#1", "tester", "SUCCESS", 40, 41, 1),
		rwClosed("tester#2", "tester", "SUCCESS", 50, 51, 1),
	)

	for _, id := range []domain.AgentInstanceID{"first#1", "coder#2", "tester#2"} {
		rwAssertCauses(t, run, id)
	}
}
