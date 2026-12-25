package suite_test

// Tests for handing over finished repetitions and kept output, and for the
// subject check.

import (
	"context"
	"errors"
	"testing"

	"mosaic-agent-test/internal/domain"
	"mosaic-agent-test/internal/evaluate"
	"mosaic-agent-test/internal/suite"
)

// loggingSink adds finished repetitions to the order log.
type loggingSink struct{ log *orderLog }

func (s loggingSink) Emit(ev domain.ProgressEvent) {
	if ev.Kind == domain.ProgressTestFinished {
		s.log.add("finished", ev.TestID, ev.Repetition)
	}
}

func TestScheduler_EveryFinishedRepetitionIsHandedOverOnceWithAllAttempts(t *testing.T) {
	clock := newFakeClock()
	runner := newRuleRunner(func(key domain.RunKey, nth int) scriptedOutcome {
		switch {
		case key.RunNumber == 2 && nth == 0:
			return faults()
		case key.RunNumber == 3 && nth == 0:
			return launchFails()
		}
		return passes()
	})
	recorder := &mockRecorder{}
	s := newScheduled(suite.Options{Runner: runner, Clock: clock, Recorder: recorder, MaxConcurrentRuns: 4})

	completed(t, s, buildPlan(resolvedTest("test-a", 4, 1.0)))

	keys := recorder.savedKeys()
	for _, want := range []string{"test-a/1", "test-a/2", "test-a/3", "test-a/4"} {
		if keys[want] != 1 {
			t.Errorf("%s was saved %d times, want once", want, keys[want])
		}
	}
	for _, r := range recorder.saved() {
		wantAttempts := 1
		if r.Number == 2 {
			wantAttempts = 2
		}
		if len(r.Attempts) != wantAttempts {
			t.Errorf("repetition %d has %d attempts, want %d", r.Number, len(r.Attempts), wantAttempts)
		}
		if !r.FinishedAt.Equal(clock.Now()) {
			t.Errorf("repetition %d: FinishedAt = %v, want %v", r.Number, r.FinishedAt, clock.Now())
		}
	}
}

func TestScheduler_FailedLaunchOutputIsHandedOverBeforeTheRepetition(t *testing.T) {
	failed := spawnFailedEvidence()
	failed.SubjectResult.RawOutput = "partial stdout"
	runner := newRuleRunner(func(_ domain.RunKey, nth int) scriptedOutcome {
		if nth == 0 {
			return scriptedOutcome{evidence: failed}
		}
		return passes()
	})
	log := &orderLog{}
	recorder := &mockRecorder{log: log}
	s := newScheduled(suite.Options{Runner: runner, Recorder: recorder, MaxConcurrentRuns: 1})

	completed(t, s, buildPlan(resolvedTest("test-a", 1, 1.0)))

	outputs := recorder.savedOutputs()
	if len(outputs) != 1 {
		t.Fatalf("saved %d outputs, want 1", len(outputs))
	}
	got := outputs[0]
	message := evaluate.LaunchFailureMessage(domain.TestResult{SubjectResult: failed.SubjectResult})
	if got.Kind != domain.OutputFailedLaunch || got.ExitCode != 1 || got.Message != message {
		t.Errorf("Kind/ExitCode/Message = %q/%d/%q, want %q/1/%q", got.Kind, got.ExitCode, got.Message,
			domain.OutputFailedLaunch, message)
	}
	if got.Stdout != "partial stdout" || got.Stderr != failed.SubjectResult.Stderr || got.EndedAt.IsZero() {
		t.Errorf("Stdout/Stderr/EndedAt = %q/%q/%v, want the run's output and end time", got.Stdout, got.Stderr, got.EndedAt)
	}
	if got.Key != runner.allCalls()[0] {
		t.Errorf("Key = %+v, want the failed run's %+v", got.Key, runner.allCalls()[0])
	}
	if o, r := log.index("output test-a/1"), log.index("save test-a/1"); o < 0 || r < o {
		t.Errorf("order log = %v, want the output before the repetition", log.entries)
	}
}

func TestScheduler_TimedOutRunOutputIsHandedOver(t *testing.T) {
	timedOut := exitedEvidence(domain.DispositionTimedOut)
	runner := newRuleRunner(func(domain.RunKey, int) scriptedOutcome {
		return scriptedOutcome{evidence: timedOut}
	})
	recorder := &mockRecorder{}
	s := newScheduled(suite.Options{Runner: runner, Recorder: recorder, MaxConcurrentRuns: 1})

	completed(t, s, buildPlan(resolvedTest("test-a", 1, 1.0)))

	outputs := recorder.savedOutputs()
	if len(outputs) != 1 || outputs[0].Kind != domain.OutputTimeout {
		t.Fatalf("outputs = %+v, want one of kind %q", outputs, domain.OutputTimeout)
	}
	if outputs[0].Message != "" || outputs[0].Stdout != "partial" || outputs[0].Stderr != "killed" {
		t.Errorf("output = %+v, want no message and the run's output", outputs[0])
	}
	if len(recorder.saved()) != 1 {
		t.Errorf("saved %d repetitions, want 1", len(recorder.saved()))
	}
}

func TestScheduler_RepetitionIsSavedBeforeItIsShownAsFinished(t *testing.T) {
	log := &orderLog{}
	runner := newRuleRunner(func(domain.RunKey, int) scriptedOutcome { return passes() })
	s := newScheduled(suite.Options{
		Runner: runner, Recorder: &mockRecorder{log: log}, Progress: loggingSink{log}, MaxConcurrentRuns: 1,
	})

	completed(t, s, buildPlan(resolvedTest("test-a", 2, 1.0)))

	for _, rep := range []string{"test-a/1", "test-a/2"} {
		if save, shown := log.index("save "+rep), log.index("finished "+rep); save < 0 || shown < save {
			t.Errorf("order log = %v, want %s saved before it is finished", log.entries, rep)
		}
	}
}

func TestScheduler_SavingARepetitionFails_NoRunStartsAndRunningOnesFinish(t *testing.T) {
	runner := newGateRunner(t)
	sink := &recordingSink{}
	recorder := &mockRecorder{}
	s := newScheduled(suite.Options{Runner: runner, Progress: sink, Recorder: recorder, MaxConcurrentRuns: 3})
	run := startSuite(t, s, context.Background(), buildPlan(resolvedTest("test-a", 8, 1.0)))
	runner.expectOnly(t).end(passes())
	inFlight := runner.nextN(t, 3)
	waitEvents(t, sink, domain.ProgressTestFinished, 1)
	cause := errors.New("disk full")
	recorder.failRepetitions(cause)

	inFlight[0].end(passes())
	runner.expectNoStart(t)
	if inFlight[1].ctx.Err() != nil {
		t.Error("a running run was cancelled, want it to finish")
	}
	endAll(inFlight[1:], passes())

	sr := run.wait(t)
	end := endOf(t, s)
	if end.Reason != suite.EndSaveFailed || !errors.Is(end.Err, cause) || !errors.Is(sr.err, cause) {
		t.Errorf("End() = %+v, Run error = %v, want %q caused by %v", end, sr.err, suite.EndSaveFailed, cause)
	}
	if got := len(eventsOfKind(sink, domain.ProgressTestFinished)); got != 1 {
		t.Errorf("%d repetitions shown as finished, want only the saved one", got)
	}
}

func TestScheduler_SavingOutputFails_EndsTheSuite(t *testing.T) {
	cause := errors.New("disk full")
	runner := newRuleRunner(func(domain.RunKey, int) scriptedOutcome { return launchFails() })
	s := newScheduled(suite.Options{Runner: runner, Recorder: &mockRecorder{outErr: cause}, MaxConcurrentRuns: 1})

	sr := startSuite(t, s, context.Background(), buildPlan(resolvedTest("test-a", 2, 1.0))).wait(t)

	if got := len(runner.allCalls()); got != 1 {
		t.Errorf("runner was called %d times, want 1", got)
	}
	if end := endOf(t, s); end.Reason != suite.EndSaveFailed || !errors.Is(sr.err, cause) {
		t.Errorf("End() = %+v, Run error = %v, want %q caused by %v", end, sr.err, suite.EndSaveFailed, cause)
	}
}

func TestScheduler_SubjectCheckFailsBeforeTheFirstRun_StartsNoRun(t *testing.T) {
	cause := errors.New("agent changed")
	runner := newRuleRunner(func(domain.RunKey, int) scriptedOutcome { return passes() })
	s := newScheduled(suite.Options{
		Runner:       runner,
		CheckSubject: func(context.Context) error { return cause },
	})

	sr := startSuite(t, s, context.Background(), buildPlan(resolvedTest("test-a", 2, 1.0))).wait(t)

	if len(runner.allCalls()) != 0 {
		t.Errorf("runner was called %d times, want 0", len(runner.allCalls()))
	}
	if end := endOf(t, s); end.Reason != suite.EndSubjectChanged || !errors.Is(end.Err, cause) || !errors.Is(sr.err, cause) {
		t.Errorf("End() = %+v, Run error = %v, want %q caused by %v", end, sr.err, suite.EndSubjectChanged, cause)
	}
}

func TestScheduler_SubjectIsCheckedAgainAfterAPause(t *testing.T) {
	cause := errors.New("agent changed")
	changed := make(chan struct{})
	check := func(context.Context) error {
		select {
		case <-changed:
			return cause
		default:
			return nil
		}
	}
	runner := newGateRunner(t)
	pause := suite.NewPauseControl()
	sink := &recordingSink{}
	s := newScheduled(suite.Options{
		Runner: runner, Progress: sink, Pause: pause, CheckSubject: check, MaxConcurrentRuns: 2,
	})
	run := startSuite(t, s, context.Background(), buildPlan(resolvedTest("test-a", 4, 1.0)))
	warmUp := runner.expectOnly(t)
	pause.Pause()
	warmUp.end(passes())
	waitEvents(t, sink, domain.ProgressTestFinished, 1)
	close(changed)
	pause.Resume()

	sr := run.wait(t)
	runner.expectNoStart(t)
	if end := endOf(t, s); end.Reason != suite.EndSubjectChanged || !errors.Is(sr.err, cause) {
		t.Errorf("End() = %+v, Run error = %v, want %q", end, sr.err, suite.EndSubjectChanged)
	}
}
