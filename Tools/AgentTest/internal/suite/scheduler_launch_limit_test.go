package suite_test

// Tests for the count of failed launches in a row that starts a block.

import (
	"context"
	"testing"
	"time"

	"mosaic-agent-test/internal/domain"
	"mosaic-agent-test/internal/evaluate"
	"mosaic-agent-test/internal/suite"
)

const launchLimit = 5

func TestScheduler_OnlyFailedLaunches_RunOneAtATimeAndEndTheSuiteAsBlocked(t *testing.T) {
	const tries = 2
	for _, bound := range []int{1, 4} {
		runner := newRuleRunner(func(domain.RunKey, int) scriptedOutcome { return launchFails() })
		virtual := newInstantTime()
		s := newScheduled(suite.Options{
			Runner:            runner,
			MaxConcurrentRuns: bound,
			Clock:             virtual.clock,
			Wait:              virtual.Wait,
			Block:             domain.BlockSettings{Tries: tries},
		})

		result := completed(t, s, buildPlan(resolvedTest("test-a", 3, 1.0), resolvedTest("test-b", 1, 1.0)))

		if got := len(runner.allCalls()); got != launchLimit+tries {
			t.Errorf("bound %d: runner was called %d times, want %d", bound, got, launchLimit+tries)
		}
		if runner.peak != 1 {
			t.Errorf("bound %d: %d runs at once, want single runs", bound, runner.peak)
		}
		if got := repetitionNumbers(result); len(got) != 0 {
			t.Errorf("bound %d: report holds repetitions %v, want none", bound, got)
		}
		if !result.Partial {
			t.Errorf("bound %d: Partial = false, want true", bound)
		}
		end := endOf(t, s)
		want := evaluate.LaunchFailureMessage(domain.TestResult{SubjectResult: spawnFailedEvidence().SubjectResult})
		if end.Reason != suite.EndBlocked || end.Message != want || end.Err != nil {
			t.Errorf("bound %d: End() = %+v, want reason %q with message %q", bound, end, suite.EndBlocked, want)
		}
	}
}

func TestScheduler_ARunThatIsNoFailedLaunch_StartsTheCountAgain(t *testing.T) {
	cases := map[string]scriptedOutcome{
		"passing run":      passes(),
		"failing verdict":  {evidence: failingEvidence()},
		"fault during run": faults(),
		"wrong model":      {evidence: withObservedModel(passingEvidence(), "model-b")},
	}
	for name, between := range cases {
		t.Run(name, func(t *testing.T) {
			calls := 0
			runner := newRuleRunner(func(domain.RunKey, int) scriptedOutcome {
				calls++
				switch {
				case calls == launchLimit:
					return between
				case calls < 2*launchLimit:
					return launchFails()
				}
				return passes()
			})
			s := newScheduled(suite.Options{Runner: runner, MaxConcurrentRuns: 1})

			completed(t, s, buildPlan(resolvedTest("test-a", 3, 0.0)))

			if reason := endOf(t, s).Reason; reason != suite.EndComplete {
				t.Errorf("End().Reason = %q, want %q: four failures on each side of another run", reason, suite.EndComplete)
			}
		})
	}
}

func TestScheduler_FailedLaunchesOfTwoTests_AreNotCountedCumulatively(t *testing.T) {
	runner := newRuleRunner(func(_ domain.RunKey, nth int) scriptedOutcome {
		if nth < launchLimit-1 {
			return launchFails()
		}
		return passes()
	})
	s := newScheduled(suite.Options{Runner: runner, MaxConcurrentRuns: 1})

	result := completed(t, s, buildPlan(resolvedTest("test-a", 1, 1.0), resolvedTest("test-b", 1, 1.0)))

	if reason := endOf(t, s).Reason; reason != suite.EndComplete {
		t.Errorf("End().Reason = %q, want %q", reason, suite.EndComplete)
	}
	if result.Partial {
		t.Error("Partial = true, want false")
	}
}

// The passing run started before the failing ones and ends between them, so
// only a count in the order runs end stays below the limit.
func TestScheduler_ARunEndingBetweenFailedLaunches_StartsTheCountAgain(t *testing.T) {
	const bound = 3
	runner := newGateRunner(t)
	sink := &recordingSink{}
	s := newScheduled(suite.Options{Runner: runner, Progress: sink, MaxConcurrentRuns: bound})
	run := startSuite(t, s, context.Background(), buildPlan(resolvedTest("test-a", 12, 1.0)))
	runner.expectOnly(t).end(passes())
	inFlight := runner.nextN(t, bound)
	dropped := 0
	failNewest := func() {
		for range launchLimit - 1 {
			inFlight[bound-1].end(launchFails())
			dropped++
			waitEvents(t, sink, domain.ProgressRunDropped, dropped)
			inFlight[bound-1] = runner.next(t)
		}
	}

	failNewest()
	oldest := inFlight[0]
	oldest.end(passes())
	inFlight[0] = runner.next(t)
	failNewest()

	endAll(inFlight, passes())
	for done := false; !done; {
		select {
		case h := <-runner.started:
			h.end(passes())
		case sr := <-run.done:
			assertEndedComplete(t, s, sr)
			done = true
		case <-time.After(endTimeout):
			t.Fatalf("Suite.Run did not return within %v", endTimeout)
		}
	}
}

func TestScheduler_AtTheLimit_RunsInProgressFinishAndAreKept(t *testing.T) {
	const bound = 6
	runner := newGateRunner(t)
	sink := &recordingSink{}
	recorder := &mockRecorder{}
	virtual := newInstantTime()
	s := newScheduled(suite.Options{
		Runner:            runner,
		Progress:          sink,
		Recorder:          recorder,
		MaxConcurrentRuns: bound,
		Clock:             virtual.clock,
		Wait:              virtual.Wait,
		Block:             domain.BlockSettings{Tries: 1},
	})
	run := startSuite(t, s, context.Background(), buildPlan(resolvedTest("test-a", 12, 1.0)))

	runner.expectOnly(t).end(passes())
	inFlight := runner.nextN(t, bound)
	for i := range launchLimit {
		inFlight[0].end(launchFails())
		inFlight = inFlight[1:]
		waitEvents(t, sink, domain.ProgressRunDropped, i+1)
		if i < launchLimit-1 {
			inFlight = append(inFlight, runner.next(t))
		}
	}
	runner.expectNoStart(t)
	kept := len(inFlight)
	endAll(inFlight, passes())
	runner.expectOnly(t).end(launchFails()) // the only try

	sr := run.wait(t)
	if sr.err != nil {
		t.Fatalf("Suite.Run returned an error: %v", sr.err)
	}
	if got := len(repetitionNumbers(sr.result)); got != kept+1 {
		t.Errorf("report holds %d repetitions, want %d", got, kept+1)
	}
	if got := len(recorder.saved()); got != kept+1 {
		t.Errorf("saved %d repetitions, want %d", got, kept+1)
	}
	if reason := endOf(t, s).Reason; reason != suite.EndBlocked {
		t.Errorf("End().Reason = %q, want %q", reason, suite.EndBlocked)
	}
}
