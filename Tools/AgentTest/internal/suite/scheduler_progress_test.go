package suite_test

// Tests for the progress figures of continued suites and failed launches.

import (
	"testing"

	"mosaic-agent-test/internal/domain"
	"mosaic-agent-test/internal/suite"
)

func TestScheduler_SuiteStarted_CountsRepetitionsDoneEarlier(t *testing.T) {
	clock := newFakeClock()
	sink := &recordingSink{}
	runner := newRuleRunner(func(domain.RunKey, int) scriptedOutcome { return passes() })
	s := newScheduled(suite.Options{
		Runner: runner, Clock: clock, Progress: sink,
		Done: []domain.RepetitionResult{
			doneRepetition("test-a", 1, clock.Now()),
			doneRepetition("test-a", 2, clock.Now()),
		},
	})

	completed(t, s, buildPlan(resolvedTest("test-a", 3, 1.0)))

	started := eventsOfKind(sink, domain.ProgressSuiteStarted)
	if len(started) != 1 || started[0].DoneRuns != 2 || started[0].TotalRuns != 3 {
		t.Errorf("suite_started = %+v, want DoneRuns 2 and TotalRuns 3", started)
	}
	if got := len(eventsOfKind(sink, domain.ProgressTestFinished)); got != 1 {
		t.Errorf("got %d test_finished events, want 1", got)
	}
}

func TestScheduler_FailedLaunch_IsDroppedAndTheNextRunStartsAgain(t *testing.T) {
	sink := &recordingSink{}
	runner := newRuleRunner(func(_ domain.RunKey, nth int) scriptedOutcome {
		if nth == 0 {
			return launchFails()
		}
		return passes()
	})
	s := newScheduled(suite.Options{Runner: runner, Progress: sink, MaxConcurrentRuns: 1})

	completed(t, s, buildPlan(resolvedTest("test-a", 1, 1.0)))

	calls := runner.allCalls()
	var got []domain.ProgressKind
	for _, ev := range sink.all() {
		if ev.Kind != domain.ProgressInvocation {
			got = append(got, ev.Kind)
		}
	}
	want := []domain.ProgressKind{
		domain.ProgressSuiteStarted, domain.ProgressTestStarted, domain.ProgressRunDropped,
		domain.ProgressTestStarted, domain.ProgressTestFinished, domain.ProgressSuiteFinished,
	}
	if len(got) != len(want) {
		t.Fatalf("events = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("events = %v, want %v", got, want)
		}
	}
	dropped := eventsOfKind(sink, domain.ProgressRunDropped)[0]
	if dropped.Run != calls[0] || dropped.TestID != "test-a" || dropped.Repetition != 1 || dropped.Repetitions != 1 {
		t.Errorf("run_dropped = %+v, want the failed run of test-a repetition 1 of 1", dropped)
	}
	if dropped.LaunchFailure == "" {
		t.Error("LaunchFailure is empty, want the launch failure message")
	}
	if started := eventsOfKind(sink, domain.ProgressTestStarted); started[1].Run != calls[1] {
		t.Errorf("second test_started carries %+v, want the new run %+v", started[1].Run, calls[1])
	}
}
