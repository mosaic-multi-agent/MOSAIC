package suite_test

// Tests for a fault whose repeat has not started yet: a pause only delays the
// repeat, and a suite that ends first leaves the repetition not done.

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"mosaic-agent-test/internal/domain"
	"mosaic-agent-test/internal/suite"
)

// waitRefused waits until the recorder has refused a repetition.
func waitRefused(t *testing.T, recorder *mockRecorder) {
	t.Helper()
	deadline := time.Now().Add(startTimeout)
	for recorder.refusedCount() == 0 {
		if time.Now().After(deadline) {
			t.Fatalf("no repetition was handed to the recorder within %v", startTimeout)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func TestScheduler_PauseBetweenAFaultAndItsRepeat_OnlyDelaysTheRepeat(t *testing.T) {
	f := newStopFixture(t, 2)
	run := startSuite(t, f.suite, context.Background(), buildPlan(resolvedTest("test-a", 1, 1.0)))
	warmUp := f.runner.expectOnly(t)

	f.pause.Pause()
	warmUp.end(faults())
	f.runner.expectNoStart(t)
	f.pause.Resume()
	f.runner.expectOnly(t).end(passes())

	assertEndedComplete(t, f.suite, run.wait(t))
	saved := f.recorder.saved()
	if len(saved) != 1 || len(saved[0].Attempts) != 2 {
		t.Errorf("saved = %+v, want one repetition with both attempts", saved)
	}
}

func TestScheduler_SaveFailsBeforeTheRepeatOfAFault_LeavesItNotDone(t *testing.T) {
	cause := errors.New("disk full")
	f := newStopFixture(t, 2)
	run := startSuite(t, f.suite, context.Background(), buildPlan(resolvedTest("test-a", 3, 1.0)))
	f.runner.expectOnly(t).end(passes())
	inFlight := f.runner.nextN(t, 2)

	f.recorder.failRepetitions(cause)
	inFlight[0].end(passes())
	waitRefused(t, f.recorder)
	f.runner.expectNoStart(t)
	inFlight[1].end(faults())

	sr := run.wait(t)
	f.runner.expectNoStart(t)
	if end := endOf(t, f.suite); end.Reason != suite.EndSaveFailed || !errors.Is(end.Err, cause) {
		t.Errorf("End() = %+v, want reason %q with the save error", end, suite.EndSaveFailed)
	}
	if got := len(f.recorder.saved()); got != 1 {
		t.Errorf("saved %d repetitions, want only the warm-up", got)
	}
	for _, r := range sr.result.Tests[0].Runs {
		if r.Key.RunNumber == inFlight[1].key.RunNumber {
			t.Errorf("report holds repetition %d, want it not done", r.Key.RunNumber)
		}
	}
}

func TestScheduler_BlockedBeforeTheRepeatOfAFault_LeavesItNotDone(t *testing.T) {
	const bound = 6
	virtual := newInstantTime()
	f := newStopFixture(t, bound, func(o *suite.Options) {
		o.Clock = virtual.clock
		o.Wait = virtual.Wait
		o.Block = domain.BlockSettings{Tries: 1}
	})
	run := startSuite(t, f.suite, context.Background(), buildPlan(resolvedTest("test-a", 12, 1.0)))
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
	faulted := inFlight[0]
	faulted.end(faults())
	f.runner.expectNoStart(t)
	kept := len(inFlight) - 1
	endAll(inFlight[1:], passes())
	// The only try is an earlier repetition than the faulted one.
	f.runner.expectOnly(t).end(launchFails())

	sr := run.wait(t)
	if reason := endOf(t, f.suite).Reason; reason != suite.EndBlocked {
		t.Errorf("End().Reason = %q, want %q", reason, suite.EndBlocked)
	}
	if got := len(f.recorder.saved()); got != kept+1 {
		t.Errorf("saved %d repetitions, want %d", got, kept+1)
	}
	for _, r := range sr.result.Tests[0].Runs {
		if r.Key.RunNumber == faulted.key.RunNumber {
			t.Errorf("report holds repetition %d, want it not done", r.Key.RunNumber)
		}
	}
	if !slices.ContainsFunc(eventsOfKind(f.sink, domain.ProgressRunDropped), func(ev domain.ProgressEvent) bool {
		return ev.Run == faulted.key && ev.LaunchFailure == ""
	}) {
		t.Error("the faulted run was not reported as dropped without a launch failure")
	}
}
