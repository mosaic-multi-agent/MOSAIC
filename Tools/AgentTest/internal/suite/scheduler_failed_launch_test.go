package suite_test

// Tests that a failed launch is no result: the repetition is run again before
// the next test starts and the report holds only finished repetitions.

import (
	"errors"
	"fmt"
	"slices"
	"testing"

	"mosaic-agent-test/internal/domain"
	"mosaic-agent-test/internal/preflight"
	"mosaic-agent-test/internal/report"
	"mosaic-agent-test/internal/suite"
)

// failFirstLaunchOf fails the first launch of each named repetition.
func failFirstLaunchOf(reps ...repKey) *ruleRunner {
	return failLaunchesOf(1, reps...)
}

// failLaunchesOf fails the first times launches of each named repetition.
func failLaunchesOf(times int, reps ...repKey) *ruleRunner {
	return newRuleRunner(func(key domain.RunKey, nth int) scriptedOutcome {
		if nth < times && slices.Contains(reps, repKey{key.TestName, key.RunNumber}) {
			return launchFails()
		}
		return passes()
	})
}

func twoTestPlan() preflight.Plan {
	return buildPlan(resolvedTest("test-a", 3, 1.0), resolvedTest("test-b", 3, 1.0))
}

func assertCompleteWithoutFailedLaunches(t *testing.T, result report.Result) {
	t.Helper()
	want := []string{"test-a/1", "test-a/2", "test-a/3", "test-b/1", "test-b/2", "test-b/3"}
	if got := repetitionNumbers(result); !slices.Equal(got, want) {
		t.Errorf("report holds repetitions %v, want %v", got, want)
	}
	for _, tr := range result.Tests {
		if tr.Aggregate.Excluded != 0 || tr.Aggregate.Counted != 3 || len(tr.Aggregate.Runs) != 3 {
			t.Errorf("%s: Excluded/Counted/attempts = %d/%d/%d, want 0/3/3", tr.TestName,
				tr.Aggregate.Excluded, tr.Aggregate.Counted, len(tr.Aggregate.Runs))
		}
		if tr.Aggregate.Verdict != domain.VerdictPass {
			t.Errorf("%s: verdict = %q, want PASS", tr.TestName, tr.Aggregate.Verdict)
		}
	}
	if result.Partial {
		t.Error("Partial = true, want a complete report")
	}
}

func TestScheduler_SingleFailedLaunches_AreRepeatedUntilTheSuiteIsComplete(t *testing.T) {
	cases := map[string][]repKey{
		"in the warm-up":           {{"test-a", 1}, {"test-b", 1}},
		"in the parallel phase":    {{"test-a", 2}, {"test-b", 3}},
		"in the last repetition":   {{"test-a", 3}},
		"in warm-up and later run": {{"test-a", 1}, {"test-a", 2}},
	}
	for name, failing := range cases {
		for _, bound := range []int{1, 4} {
			t.Run(fmt.Sprintf("%s at bound %d", name, bound), func(t *testing.T) {
				runner := failFirstLaunchOf(failing...)
				s := newScheduled(suite.Options{Runner: runner, MaxConcurrentRuns: bound})

				result := completed(t, s, twoTestPlan())

				assertCompleteWithoutFailedLaunches(t, result)
				if got, want := len(runner.allCalls()), 6+len(failing); got != want {
					t.Errorf("runner was called %d times, want %d", got, want)
				}
				if reason := endOf(t, s).Reason; reason != suite.EndComplete {
					t.Errorf("End().Reason = %q, want %q", reason, suite.EndComplete)
				}
				if bound == 1 && runner.peak != 1 {
					t.Errorf("peak runs in flight = %d, want 1 at a bound of 1", runner.peak)
				}
			})
		}
	}
}

func TestScheduler_NextTestStartsOnlyWhenNothingIsLeftToRepeat(t *testing.T) {
	for _, bound := range []int{1, 4} {
		// Each fails twice, so repeating once on the spot is not enough. At most
		// four launches fail in a row, below the limit.
		runner := failLaunchesOf(2, repKey{"test-a", 2}, repKey{"test-a", 3})
		s := newScheduled(suite.Options{Runner: runner, MaxConcurrentRuns: bound})

		result := completed(t, s, twoTestPlan())

		assertCompleteWithoutFailedLaunches(t, result)
		calls := runner.allCalls()
		if len(calls) != 10 {
			t.Fatalf("bound %d: runner was called %d times, want 10", bound, len(calls))
		}
		for i, c := range calls {
			want := "test-a"
			if i >= 7 {
				want = "test-b"
			}
			if c.TestName != want {
				t.Errorf("bound %d: call %d ran %s, want %s", bound, i, c.TestName, want)
			}
		}
	}
}

func TestScheduler_FailedLaunchReturnedAsRunnerError_IsRepeated(t *testing.T) {
	runner := newRuleRunner(func(_ domain.RunKey, nth int) scriptedOutcome {
		if nth == 0 {
			return scriptedOutcome{evidence: spawnFailedEvidence(), err: errors.New("could not start")}
		}
		return passes()
	})
	s := newScheduled(suite.Options{Runner: runner, MaxConcurrentRuns: 1})

	result := completed(t, s, buildPlan(resolvedTest("test-a", 1, 1.0)))

	agg := result.Tests[0].Aggregate
	if len(runner.allCalls()) != 2 || len(agg.Runs) != 1 || agg.Verdict != domain.VerdictPass {
		t.Errorf("calls/attempts/verdict = %d/%d/%q, want 2/1/PASS", len(runner.allCalls()), len(agg.Runs), agg.Verdict)
	}
}

func TestScheduler_FailedLaunchDoesNotUseUpTheSingleRepeatOfAFault(t *testing.T) {
	cases := map[string][]scriptedOutcome{
		"launch fails before the fault": {launchFails(), faults(), passes()},
		"launch fails after the fault":  {faults(), launchFails(), passes()},
		"launches fail around it":       {launchFails(), faults(), launchFails(), passes()},
	}
	for name, script := range cases {
		t.Run(name, func(t *testing.T) {
			runner := newRuleRunner(func(_ domain.RunKey, nth int) scriptedOutcome {
				return script[min(nth, len(script)-1)]
			})
			s := newScheduled(suite.Options{Runner: runner, MaxConcurrentRuns: 1})

			result := completed(t, s, buildPlan(resolvedTest("test-a", 1, 1.0)))

			agg := result.Tests[0].Aggregate
			if len(runner.allCalls()) != len(script) {
				t.Errorf("runner was called %d times, want %d", len(runner.allCalls()), len(script))
			}
			if agg.Excluded != 1 || agg.Counted != 1 || len(agg.Runs) != 2 || agg.Verdict != domain.VerdictPass {
				t.Errorf("Excluded/Counted/attempts/verdict = %d/%d/%d/%q, want 1/1/2/PASS",
					agg.Excluded, agg.Counted, len(agg.Runs), agg.Verdict)
			}
		})
	}
}

func TestScheduler_EveryRunGetsItsOwnIDAndARisingAttemptIndex(t *testing.T) {
	var attempts []int
	runner := newRuleRunner(func(_ domain.RunKey, nth int) scriptedOutcome {
		return []scriptedOutcome{launchFails(), launchFails(), faults(), passes()}[min(nth, 3)]
	})
	s := newScheduled(suite.Options{
		Runner:            runner,
		MaxConcurrentRuns: 1,
		RunID: func(testID string, runNumber, attempt int) string {
			attempts = append(attempts, attempt)
			return deterministicRunID(testID, runNumber, attempt)
		},
	})

	completed(t, s, buildPlan(resolvedTest("test-a", 1, 1.0)))

	calls := runner.allCalls()
	if len(calls) != 4 {
		t.Fatalf("runner was called %d times, want 4", len(calls))
	}
	seen := map[string]bool{}
	for _, c := range calls {
		if seen[c.RunID] {
			t.Errorf("run ID %q was used twice", c.RunID)
		}
		seen[c.RunID] = true
	}
	for i := 1; i < len(attempts); i++ {
		if attempts[i] <= attempts[i-1] {
			t.Errorf("attempt indices = %v, want each higher than the one before", attempts)
			break
		}
	}
}
