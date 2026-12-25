package suite_test

// Tests for the warm-up run: one run goes alone when a test starts, when a
// suite continues and after a pause that held back a run.

import (
	"context"
	"testing"

	"mosaic-agent-test/internal/domain"
	"mosaic-agent-test/internal/suite"
)

func endAll(runs []*heldRun, o scriptedOutcome) {
	for _, h := range runs {
		h.end(o)
	}
}

func assertEndedComplete(t *testing.T, s *suite.Suite, sr suiteReturn) {
	t.Helper()
	if sr.err != nil {
		t.Fatalf("Suite.Run returned an error: %v", sr.err)
	}
	if reason := endOf(t, s).Reason; reason != suite.EndComplete {
		t.Errorf("End().Reason = %q, want %q", reason, suite.EndComplete)
	}
}

func TestScheduler_EveryNewTestStartsWithOneRunAlone(t *testing.T) {
	runner := newGateRunner(t)
	s := newScheduled(suite.Options{Runner: runner, MaxConcurrentRuns: 4})
	run := startSuite(t, s, context.Background(), buildPlan(
		resolvedTest("test-a", 4, 1.0), resolvedTest("test-b", 3, 1.0)))

	runner.expectOnly(t).end(passes())
	endAll(runner.nextN(t, 3), passes())
	second := runner.expectOnly(t)
	if second.key.TestName != "test-b" {
		t.Errorf("run of %s started, want test-b", second.key.TestName)
	}
	second.end(passes())
	endAll(runner.nextN(t, 2), passes())

	assertEndedComplete(t, s, run.wait(t))
}

func TestScheduler_WhileWarmUpRunsFailToLaunch_OnlySingleRunsStart(t *testing.T) {
	runner := newGateRunner(t)
	s := newScheduled(suite.Options{Runner: runner, MaxConcurrentRuns: 4})
	run := startSuite(t, s, context.Background(), buildPlan(resolvedTest("test-a", 4, 1.0)))

	for range 3 {
		runner.expectOnly(t).end(launchFails())
	}
	runner.expectOnly(t).end(passes())
	endAll(runner.nextN(t, 3), passes())

	assertEndedComplete(t, s, run.wait(t))
}

func TestScheduler_WarmUpThatFailsItsVerdict_StillOpensParallelRuns(t *testing.T) {
	runner := newGateRunner(t)
	s := newScheduled(suite.Options{Runner: runner, MaxConcurrentRuns: 4})
	run := startSuite(t, s, context.Background(), buildPlan(resolvedTest("test-a", 3, 0.0)))

	runner.expectOnly(t).end(scriptedOutcome{evidence: failingEvidence()})
	endAll(runner.nextN(t, 2), passes())

	assertEndedComplete(t, s, run.wait(t))
}

func TestScheduler_ContinuingInTheMiddleOfATest_StartsWithOneRunAlone(t *testing.T) {
	clock := newFakeClock()
	runner := newGateRunner(t)
	s := newScheduled(suite.Options{
		Runner:            runner,
		Clock:             clock,
		MaxConcurrentRuns: 4,
		Done: []domain.RepetitionResult{
			doneRepetition("test-a", 1, clock.Now()),
			doneRepetition("test-a", 3, clock.Now()),
		},
	})
	run := startSuite(t, s, context.Background(), buildPlan(resolvedTest("test-a", 5, 1.0)))

	first := runner.expectOnly(t)
	first.end(passes())
	rest := runner.nextN(t, 2)
	endAll(rest, passes())

	assertEndedComplete(t, s, run.wait(t))
	seen := map[int]bool{first.key.RunNumber: true, rest[0].key.RunNumber: true, rest[1].key.RunNumber: true}
	if !seen[2] || !seen[4] || !seen[5] {
		t.Errorf("ran repetitions %v, want 2, 4 and 5", seen)
	}
}

func TestScheduler_AfterAPauseThatHeldBackRuns_StartsWithOneRunAlone(t *testing.T) {
	runner := newGateRunner(t)
	pause := suite.NewPauseControl()
	sink := &recordingSink{}
	s := newScheduled(suite.Options{Runner: runner, Progress: sink, Pause: pause, MaxConcurrentRuns: 2})
	run := startSuite(t, s, context.Background(), buildPlan(resolvedTest("test-a", 6, 1.0)))

	runner.expectOnly(t).end(passes())
	inFlight := runner.nextN(t, 2)
	pause.Pause()
	endAll(inFlight, passes())
	waitEvents(t, sink, domain.ProgressTestFinished, 3)
	runner.expectNoStart(t)
	pause.Resume()

	runner.expectOnly(t).end(passes())
	endAll(runner.nextN(t, 2), passes())

	assertEndedComplete(t, s, run.wait(t))
}

func TestScheduler_AfterAPause_NoWarmUpRunStartsBesideAnEarlierRun(t *testing.T) {
	runner := newGateRunner(t)
	pause := suite.NewPauseControl()
	sink := &recordingSink{}
	s := newScheduled(suite.Options{Runner: runner, Progress: sink, Pause: pause, MaxConcurrentRuns: 3})
	run := startSuite(t, s, context.Background(), buildPlan(resolvedTest("test-a", 7, 1.0)))

	runner.expectOnly(t).end(passes())
	inFlight := runner.nextN(t, 3)
	pause.Pause()
	inFlight[0].end(passes())
	waitEvents(t, sink, domain.ProgressTestFinished, 2)
	runner.expectNoStart(t)
	pause.Resume()
	runner.expectNoStart(t)
	inFlight[1].end(passes())
	runner.expectNoStart(t)
	inFlight[2].end(passes())

	runner.expectOnly(t).end(passes())
	endAll(runner.nextN(t, 2), passes())

	assertEndedComplete(t, s, run.wait(t))
}

func TestScheduler_PauseThatHeldBackNothing_NeedsNoWarmUp(t *testing.T) {
	runner := newGateRunner(t)
	pause := suite.NewPauseControl()
	s := newScheduled(suite.Options{Runner: runner, Pause: pause, MaxConcurrentRuns: 2})
	run := startSuite(t, s, context.Background(), buildPlan(resolvedTest("test-a", 5, 1.0)))

	runner.expectOnly(t).end(passes())
	inFlight := runner.nextN(t, 2)
	pause.Pause()
	pause.Resume()
	inFlight[0].end(passes())
	third := runner.next(t) // starts beside the run still in flight
	inFlight[1].end(passes())
	fourth := runner.next(t)
	third.end(passes())
	fourth.end(passes())

	assertEndedComplete(t, s, run.wait(t))
}
