package suite_test

// Tests for the block settings: each changes the behaviour, and a zero field
// selects its default.

import (
	"testing"
	"time"

	"mosaic-agent-test/internal/domain"
	"mosaic-agent-test/internal/suite"
)

// blockedGaps runs a suite in which every launch fails and returns the times
// between launches.
func blockedGaps(t *testing.T, block domain.BlockSettings) []time.Duration {
	t.Helper()
	r := newTimedRun(alwaysFails)
	s := r.suite(block, nil)
	completed(t, s, buildPlan(resolvedTest("test-a", 3, 1.0)))
	if reason := endOf(t, s).Reason; reason != suite.EndBlocked {
		t.Errorf("End().Reason = %q, want %q", reason, suite.EndBlocked)
	}
	return r.gaps()
}

func TestBlockSettings_FailedLaunches_SetsWhenABlockStarts(t *testing.T) {
	got := blockedGaps(t, domain.BlockSettings{FailedLaunches: 2, Tries: 2})

	assertGaps(t, got, minutes(0, 1, 5))
}

func TestBlockSettings_Tries_SetsWhenTheSuiteGivesUp(t *testing.T) {
	got := blockedGaps(t, domain.BlockSettings{Tries: 3})

	assertGaps(t, got, minutes(0, 0, 0, 0, 1, 5, 15))
}

func TestBlockSettings_LongestWait_LimitsEveryWait(t *testing.T) {
	half := 30 * time.Second
	cases := map[string]struct {
		longest time.Duration
		want    []time.Duration
	}{
		"between 5 and 15 minutes": {10 * time.Minute, minutes(0, 1, 5, 10, 10)},
		"below 5 minutes":          {3 * time.Minute, minutes(0, 1, 3, 3, 3)},
		"below 1 minute":           {half, []time.Duration{0, half, half, half, half}},
		"above 30 minutes":         {45 * time.Minute, minutes(0, 1, 5, 15, 45)},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			got := blockedGaps(t, domain.BlockSettings{FailedLaunches: 2, Tries: 4, LongestWait: tc.longest})

			assertGaps(t, got, tc.want)
		})
	}
}
