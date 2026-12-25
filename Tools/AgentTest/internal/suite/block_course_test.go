package suite_test

// Tests for the course of a block: the waits, the single tries, recovery, a
// second block and giving up.

import (
	"context"
	"slices"
	"testing"
	"time"

	"mosaic-agent-test/internal/domain"
	"mosaic-agent-test/internal/evaluate"
	"mosaic-agent-test/internal/suite"
)

func assertGaps(t *testing.T, got, want []time.Duration) {
	t.Helper()
	if !slices.Equal(got, want) {
		t.Errorf("times between launches = %v, want %v", got, want)
	}
}

func TestBlock_LaunchesKeepFailing_EndsAfterFifteenTries(t *testing.T) {
	r := newTimedRun(alwaysFails)
	s := r.suite(domain.BlockSettings{}, nil)

	result := completed(t, s, buildPlan(resolvedTest("test-a", 3, 1.0)))

	assertGaps(t, r.gaps(), minutes(0, 0, 0, 0, 1, 5, 15, 30, 30, 30, 30, 30, 30, 30, 30, 30, 30, 30, 30))
	want := evaluate.LaunchFailureMessage(domain.TestResult{SubjectResult: spawnFailedEvidence().SubjectResult})
	if end := endOf(t, s); end.Reason != suite.EndBlocked || end.Message != want || end.Err != nil {
		t.Errorf("End() = %+v, want reason %q with message %q", end, suite.EndBlocked, want)
	}
	if !result.Partial || len(repetitionNumbers(result)) != 0 {
		t.Errorf("Partial = %v, repetitions = %v, want partial and none", result.Partial, repetitionNumbers(result))
	}
}

func TestBlock_GivingUp_KeepsTheFinishedRepetitions(t *testing.T) {
	r := newTimedRun(func(nth int, _ time.Duration) bool { return nth > 1 })
	recorder := &mockRecorder{}
	s := r.suite(domain.BlockSettings{}, recorder)

	result := completed(t, s, buildPlan(resolvedTest("test-a", 3, 1.0), resolvedTest("test-b", 1, 1.0)))

	if got := len(r.runner.allCalls()); got != 1+launchLimit+15 {
		t.Errorf("runner was called %d times, want %d", got, 1+launchLimit+15)
	}
	if got, want := repetitionNumbers(result), []string{"test-a/1"}; !slices.Equal(got, want) {
		t.Errorf("report holds repetitions %v, want %v", got, want)
	}
	if got := len(recorder.saved()); got != 1 {
		t.Errorf("saved %d repetitions, want 1", got)
	}
	if reason := endOf(t, s).Reason; reason != suite.EndBlocked {
		t.Errorf("End().Reason = %q, want %q", reason, suite.EndBlocked)
	}
	for _, key := range r.runner.allCalls()[1:] {
		if key.TestName != "test-a" || key.RunNumber != 2 {
			t.Errorf("tried %s/%d, want the next repetition that is not done, test-a/2", key.TestName, key.RunNumber)
			break
		}
	}
}

func TestBlock_LaunchesWorkAgainLater_TheSuiteCompletesWithoutFailedLaunches(t *testing.T) {
	r := newTimedRun(func(_ int, since time.Duration) bool { return since < 10*time.Minute })
	s := r.suite(domain.BlockSettings{}, nil)

	result := completed(t, s, twoTestPlan())

	assertCompleteWithoutFailedLaunches(t, result)
	if reason := endOf(t, s).Reason; reason != suite.EndComplete {
		t.Errorf("End().Reason = %q, want %q", reason, suite.EndComplete)
	}
}

func TestBlock_AnOutageOfAboutAMinute_IsOverWithinAFewMinutes(t *testing.T) {
	r := newTimedRun(func(_ int, since time.Duration) bool { return since < 70*time.Second })
	s := r.suite(domain.BlockSettings{}, nil)
	begin := r.time.clock.Now()

	completed(t, s, buildPlan(resolvedTest("test-a", 3, 1.0)))

	if reason := endOf(t, s).Reason; reason != suite.EndComplete {
		t.Errorf("End().Reason = %q, want %q", reason, suite.EndComplete)
	}
	if took := r.time.clock.Now().Sub(begin); took > 10*time.Minute {
		t.Errorf("the suite took %v, want no 30 minute wait", took)
	}
}

func TestBlock_ASecondBlock_StartsAtOneMinuteAgain(t *testing.T) {
	// Launches 1-5 and 8-12 block; launch 6 is a failed try, 7 and 13 succeed.
	r := newTimedRun(func(nth int, _ time.Duration) bool { return nth <= 6 || (nth >= 8 && nth <= 12) })
	s := r.suite(domain.BlockSettings{}, nil)

	completed(t, s, buildPlan(resolvedTest("test-a", 5, 1.0)))

	gaps := r.gaps()
	if len(gaps) < 12 {
		t.Fatalf("got %d launches, want at least 13", len(gaps)+1)
	}
	assertGaps(t, gaps[:12], minutes(0, 0, 0, 0, 1, 5, 0, 0, 0, 0, 0, 1))
	if reason := endOf(t, s).Reason; reason != suite.EndComplete {
		t.Errorf("End().Reason = %q, want %q", reason, suite.EndComplete)
	}
}

func TestBlock_ASecondBlock_HasTheFullNumberOfTries(t *testing.T) {
	// The first block spends one of its 2 tries (launch 6) and ends with
	// launch 7. The second block, from launch 8, fails one try (launch 13).
	r := newTimedRun(func(nth int, _ time.Duration) bool { return nth != 7 && nth < 14 })
	s := r.suite(domain.BlockSettings{Tries: 2}, nil)

	result := completed(t, s, buildPlan(resolvedTest("test-a", 3, 1.0)))

	gaps := r.gaps()
	if len(gaps) < 13 {
		t.Fatalf("got %d launches, want at least 14", len(gaps)+1)
	}
	assertGaps(t, gaps[:13], minutes(0, 0, 0, 0, 1, 5, 0, 0, 0, 0, 0, 1, 5))
	if reason := endOf(t, s).Reason; reason != suite.EndComplete {
		t.Errorf("End().Reason = %q, want %q", reason, suite.EndComplete)
	}
	if got, want := repetitionNumbers(result), []string{"test-a/1", "test-a/2", "test-a/3"}; !slices.Equal(got, want) {
		t.Errorf("report holds repetitions %v, want %v", got, want)
	}
}

func TestBlock_AWaitCountsFromTheEndOfThePreviousTry(t *testing.T) {
	f := newBlockFixture(t, 1)
	run := f.start(t, context.Background(), 2)
	f.enterBlock(t)
	f.time.advance(t, time.Minute)
	try := f.runner.next(t)

	f.time.clock.Advance(10 * time.Minute)
	try.end(launchFails())

	f.time.advance(t, 5*time.Minute-time.Second)
	f.runner.expectNoStart(t)
	f.time.advance(t, time.Second)
	f.runner.next(t).end(passes())
	assertEndedComplete(t, f.suite, f.drain(t, run))
}

func TestBlock_ATryThatIsOverdueAfterSleeping_StartsAtOnce(t *testing.T) {
	f := newBlockFixture(t, 1)
	run := f.start(t, context.Background(), 2)
	// A wait of 15 minutes, so that it cannot be over after a single short sleep.
	f.enterLongWait(t)

	f.time.jump(time.Hour)

	try := f.runner.next(t)
	now := f.time.clock.Now()
	waitBlock(t, f.sink, "of the overdue try, due at its start", func(b domain.BlockStatus) bool {
		return b.Trying && b.NextTry.Equal(now)
	})
	try.end(passes())
	assertEndedComplete(t, f.suite, f.drain(t, run))
}

func TestBlock_RunsInProgressWhenTheBlockStarts_AreNeitherTriesNorEndIt(t *testing.T) {
	const bound = 8
	f := newBlockFixture(t, bound, func(o *suite.Options) { o.Block.Tries = 2 })
	run := f.start(t, context.Background(), 20)
	f.runner.expectOnly(t).end(passes())
	inFlight := f.runner.nextN(t, bound)
	for i := range launchLimit {
		inFlight[0].end(launchFails())
		inFlight = inFlight[1:]
		waitEvents(t, f.sink, domain.ProgressRunDropped, i+1)
		if i < launchLimit-1 {
			inFlight = append(inFlight, f.runner.next(t))
		}
	}
	f.runner.expectNoStart(t)

	f.time.jump(time.Hour)
	f.runner.expectNoStart(t) // never a try beside a running run
	inFlight[0].end(launchFails())
	inFlight[1].end(launchFails())
	inFlight[2].end(passes())
	f.runner.expectNoStart(t)
	endAll(inFlight[3:], launchFails())

	// The first wait counts from the start of the block, so the try is overdue.
	f.runner.expectOnly(t).end(launchFails())
	f.time.advance(t, 5*time.Minute)
	f.runner.expectOnly(t).end(launchFails())

	f.drainNothing(t, run)
	if reason := endOf(t, f.suite).Reason; reason != suite.EndBlocked {
		t.Errorf("End().Reason = %q, want %q", reason, suite.EndBlocked)
	}
	if got := len(f.recorder.saved()); got != 2 {
		t.Errorf("saved %d repetitions, want the two that passed", got)
	}
}
