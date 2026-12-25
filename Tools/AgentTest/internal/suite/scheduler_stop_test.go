package suite_test

// Tests for the two ways of stopping a session: let running runs finish, or
// stop at once.

import (
	"context"
	"slices"
	"testing"
	"time"

	"mosaic-agent-test/internal/domain"
	"mosaic-agent-test/internal/suite"
)

type stopFixture struct {
	runner   *gateRunner
	sink     *recordingSink
	recorder *mockRecorder
	control  *suite.RunControl
	pause    *suite.PauseControl
	suite    *suite.Suite
}

func newStopFixture(t *testing.T, bound int, configure ...func(*suite.Options)) *stopFixture {
	f := &stopFixture{
		runner:   newGateRunner(t),
		sink:     &recordingSink{},
		recorder: &mockRecorder{},
		control:  suite.NewRunControl(),
		pause:    suite.NewPauseControl(),
	}
	options := suite.Options{
		Runner:            f.runner,
		Progress:          f.sink,
		Recorder:          f.recorder,
		Control:           f.control,
		Pause:             f.pause,
		MaxConcurrentRuns: bound,
	}
	for _, c := range configure {
		c(&options)
	}
	f.suite = newScheduled(options)
	return f
}

func (f *stopFixture) start(t *testing.T, ctx context.Context, repetitions int) runningSuite {
	return startSuite(t, f.suite, ctx, buildPlan(
		resolvedTest("test-a", repetitions, 1.0), resolvedTest("test-b", 1, 1.0)))
}

// assertStopped checks that the suite ended as stopped and that exactly want
// repetitions are in the report and were saved.
func (f *stopFixture) assertStopped(t *testing.T, sr suiteReturn, want int) {
	t.Helper()
	if sr.err != nil {
		t.Errorf("Suite.Run returned an error: %v", sr.err)
	}
	if reason := endOf(t, f.suite).Reason; reason != suite.EndStopped {
		t.Errorf("End().Reason = %q, want %q", reason, suite.EndStopped)
	}
	if got := repetitionNumbers(sr.result); len(got) != want {
		t.Errorf("report holds repetitions %v, want %d", got, want)
	}
	if got := len(f.recorder.saved()); got != want {
		t.Errorf("saved %d repetitions, want %d", got, want)
	}
	if !sr.result.Partial {
		t.Error("Partial = false, want true")
	}
	if _, active := f.runner.counts(); active != 0 {
		t.Errorf("%d runs still active after Run returned", active)
	}
}

func TestScheduler_FinishRunning_InTheParallelPhase_KeepsRunningRuns(t *testing.T) {
	f := newStopFixture(t, 3)
	run := f.start(t, context.Background(), 8)
	f.runner.expectOnly(t).end(passes())
	inFlight := f.runner.nextN(t, 3)

	request(t, f.control.FinishRunning)
	for _, h := range inFlight {
		if h.ctx.Err() != nil {
			t.Error("a running run was cancelled, want it to finish")
		}
	}
	endAll(inFlight, passes())

	f.assertStopped(t, run.wait(t), 4)
	f.runner.expectNoStart(t)
}

func TestScheduler_FinishRunning_DuringTheWarmUp_KeepsOnlyTheWarmUp(t *testing.T) {
	f := newStopFixture(t, 3)
	run := f.start(t, context.Background(), 4)
	warmUp := f.runner.expectOnly(t)

	request(t, f.control.FinishRunning)
	warmUp.end(passes())

	f.assertStopped(t, run.wait(t), 1)
	f.runner.expectNoStart(t)
}

func TestScheduler_FinishRunning_StartsNoRepeatOfAFault(t *testing.T) {
	f := newStopFixture(t, 2)
	run := f.start(t, context.Background(), 1)
	warmUp := f.runner.expectOnly(t)

	request(t, f.control.FinishRunning)
	warmUp.end(faults())

	f.assertStopped(t, run.wait(t), 0)
	f.runner.expectNoStart(t)
	dropped := eventsOfKind(f.sink, domain.ProgressRunDropped)
	if len(dropped) != 1 || dropped[0].LaunchFailure != "" {
		t.Errorf("run_dropped events = %+v, want one without a launch failure", dropped)
	}
}

func TestScheduler_StoppingWhilePaused_Returns(t *testing.T) {
	cases := map[string]func(*suite.RunControl){
		"finish running": (*suite.RunControl).FinishRunning,
		"stop now":       (*suite.RunControl).StopNow,
	}
	for name, stop := range cases {
		t.Run(name, func(t *testing.T) {
			f := newStopFixture(t, 2)
			run := f.start(t, context.Background(), 4)
			warmUp := f.runner.expectOnly(t)
			f.pause.Pause()
			warmUp.end(passes())
			waitEvents(t, f.sink, domain.ProgressTestFinished, 1)
			f.runner.expectNoStart(t)

			request(t, func() { stop(f.control) })

			f.assertStopped(t, run.wait(t), 1)
		})
	}
}

// stopAtOnce lists the two ways that have the same effect.
func stopAtOnce() map[string]func(t *testing.T, f *stopFixture, cancel context.CancelFunc) {
	return map[string]func(*testing.T, *stopFixture, context.CancelFunc){
		"StopNow": func(t *testing.T, f *stopFixture, _ context.CancelFunc) {
			request(t, f.control.StopNow)
		},
		"cancelled ctx": func(_ *testing.T, _ *stopFixture, cancel context.CancelFunc) { cancel() },
		"StopNow after FinishRunning": func(t *testing.T, f *stopFixture, _ context.CancelFunc) {
			request(t, f.control.FinishRunning)
			request(t, f.control.StopNow)
		},
	}
}

func TestScheduler_StopAtOnce_DuringTheWarmUp_LeavesItNotDone(t *testing.T) {
	for name, stop := range stopAtOnce() {
		t.Run(name, func(t *testing.T) {
			f := newStopFixture(t, 3)
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			run := f.start(t, ctx, 4)
			f.runner.expectOnly(t)

			stop(t, f, cancel)

			f.assertStopped(t, run.wait(t), 0)
			f.runner.expectNoStart(t)
			if got := f.recorder.savedOutputs(); len(got) != 0 {
				t.Errorf("saved outputs = %+v, want none: a cancelled run is no failed launch", got)
			}
		})
	}
}

func TestScheduler_StopAtOnce_InTheParallelPhase_KeepsOnlyFinishedRuns(t *testing.T) {
	for name, stop := range stopAtOnce() {
		t.Run(name, func(t *testing.T) {
			f := newStopFixture(t, 3)
			f.runner.teardown = 100 * time.Millisecond
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			run := f.start(t, ctx, 4)
			f.runner.expectOnly(t).end(passes())
			inFlight := f.runner.nextN(t, 3)
			inFlight[0].end(passes())
			waitEvents(t, f.sink, domain.ProgressTestFinished, 2)

			stop(t, f, cancel)

			sr := run.wait(t)
			f.assertStopped(t, sr, 2)
			want := []int{1, inFlight[0].key.RunNumber}
			for _, r := range sr.result.Tests[0].Runs {
				if !slices.Contains(want, r.Key.RunNumber) {
					t.Errorf("report holds repetition %d, want only %v", r.Key.RunNumber, want)
				}
			}
			dropped := eventsOfKind(f.sink, domain.ProgressRunDropped)
			if len(dropped) != 2 {
				t.Fatalf("got %d run_dropped events, want 2", len(dropped))
			}
			for _, ev := range dropped {
				if ev.LaunchFailure != "" {
					t.Errorf("LaunchFailure = %q, want empty for a cancelled run", ev.LaunchFailure)
				}
			}
		})
	}
}

func TestScheduler_StopAtOnce_DuringTheRepeatOfAFault_LeavesItNotDone(t *testing.T) {
	for name, stop := range stopAtOnce() {
		t.Run(name, func(t *testing.T) {
			f := newStopFixture(t, 3)
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			run := f.start(t, ctx, 1)
			f.runner.expectOnly(t).end(faults())
			repeat := f.runner.expectOnly(t)

			stop(t, f, cancel)

			f.assertStopped(t, run.wait(t), 0)
			f.runner.expectNoStart(t)
			if got := f.recorder.savedOutputs(); len(got) != 0 {
				t.Errorf("saved outputs = %+v, want none", got)
			}
			dropped := eventsOfKind(f.sink, domain.ProgressRunDropped)
			if len(dropped) == 0 || dropped[len(dropped)-1].Run != repeat.key {
				t.Fatalf("run_dropped events = %+v, want the cancelled repeat dropped", dropped)
			}
			for _, ev := range dropped {
				if ev.LaunchFailure != "" {
					t.Errorf("LaunchFailure = %q, want empty for a cancelled run", ev.LaunchFailure)
				}
			}
		})
	}
}

func TestScheduler_ContextAlreadyCancelled_StartsNoRun(t *testing.T) {
	f := newStopFixture(t, 3)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	sr := f.start(t, ctx, 4).wait(t)

	f.assertStopped(t, sr, 0)
	if calls, _ := f.runner.counts(); calls != 0 {
		t.Errorf("runner was called %d times, want 0", calls)
	}
}

func TestScheduler_RunControl_StaysInEffectForLaterSuites(t *testing.T) {
	control := suite.NewRunControl()
	request(t, control.FinishRunning)
	runner := newRuleRunner(func(domain.RunKey, int) scriptedOutcome { return passes() })
	s := newScheduled(suite.Options{Runner: runner, Control: control})

	completed(t, s, buildPlan(resolvedTest("test-a", 2, 1.0)))

	if got := len(runner.allCalls()); got != 0 {
		t.Errorf("runner was called %d times, want 0", got)
	}
	if reason := endOf(t, s).Reason; reason != suite.EndStopped {
		t.Errorf("End().Reason = %q, want %q", reason, suite.EndStopped)
	}
}
