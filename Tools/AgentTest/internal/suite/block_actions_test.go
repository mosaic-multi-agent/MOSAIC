package suite_test

// Tests for what the user can do during a block: try at once, stop, pause and
// cancel, while waiting and while a try runs.

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"mosaic-agent-test/internal/domain"
	"mosaic-agent-test/internal/suite"
)

type stopAction func(f *blockFixture, cancel context.CancelFunc)

func stopActions() map[string]stopAction {
	return map[string]stopAction{
		"finish running": func(f *blockFixture, _ context.CancelFunc) { f.control.FinishRunning() },
		"stop now":       func(f *blockFixture, _ context.CancelFunc) { f.control.StopNow() },
		"cancel":         func(_ *blockFixture, cancel context.CancelFunc) { cancel() },
	}
}

func assertBlockStopped(t *testing.T, f *blockFixture, sr suiteReturn, saved int) {
	t.Helper()
	if sr.err != nil {
		t.Errorf("Suite.Run returned an error: %v", sr.err)
	}
	if reason := endOf(t, f.suite).Reason; reason != suite.EndStopped {
		t.Errorf("End().Reason = %q, want %q", reason, suite.EndStopped)
	}
	if got := len(f.recorder.saved()); got != saved {
		t.Errorf("saved %d repetitions, want %d", got, saved)
	}
	if _, active := f.runner.counts(); active != 0 {
		t.Errorf("%d runs still active after Run returned", active)
	}
}

func TestBlockActions_StoppingWhileWaiting_EndsWithoutWaitingForTheNextTry(t *testing.T) {
	for name, stop := range stopActions() {
		for _, paused := range []bool{false, true} {
			if paused {
				name += " while paused"
			}
			t.Run(name, func(t *testing.T) {
				f := newBlockFixture(t, 2)
				ctx, cancel := context.WithCancel(context.Background())
				defer cancel()
				run := f.start(t, ctx, 4)
				f.enterBlock(t)
				if paused {
					f.pause.Pause()
				}

				stop(f, cancel)

				assertBlockStopped(t, f, f.drainNothing(t, run), 0)
			})
		}
	}
}

func TestBlockActions_StoppingDuringATry(t *testing.T) {
	for name, stop := range stopActions() {
		t.Run(name, func(t *testing.T) {
			f := newBlockFixture(t, 2)
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			run := f.start(t, ctx, 4)
			f.enterBlock(t)
			f.time.advance(t, time.Minute)
			try := f.runner.next(t)

			stop(f, cancel)

			saved := 0
			if name == "finish running" {
				// The try is let finish and is kept.
				f.runner.expectNoStart(t)
				try.end(passes())
				saved = 1
			}
			assertBlockStopped(t, f, f.drainNothing(t, run), saved)
		})
	}
}

func TestBlockActions_FinishRunningDuringATryThatFails_TriesNoFurther(t *testing.T) {
	f := newBlockFixture(t, 2)
	run := f.start(t, context.Background(), 4)
	f.enterBlock(t)
	f.time.advance(t, time.Minute)
	try := f.runner.next(t)

	f.control.FinishRunning()
	try.end(launchFails())

	assertBlockStopped(t, f, f.drainNothing(t, run), 0)
}

func TestBlockActions_TryNow_StartsTheTryAtOnceAndUsesItUp(t *testing.T) {
	f := newBlockFixture(t, 1)
	run := f.start(t, context.Background(), 2)
	f.enterBlock(t)
	now := f.time.clock.Now()

	request(t, f.control.TryNow)

	try := f.runner.expectOnly(t)
	trying := waitBlock(t, f.sink, "of a try with 14 left", func(b domain.BlockStatus) bool { return b.Trying && b.TriesLeft == 14 })
	if !trying.NextTry.Equal(now) {
		t.Errorf("NextTry while trying = %v, want the start of the try %v", trying.NextTry, now)
	}
	try.end(launchFails())
	f.time.advance(t, 5*time.Minute-time.Second)
	f.runner.expectNoStart(t)
	f.time.advance(t, time.Second)
	f.runner.next(t).end(passes())
	assertEndedComplete(t, f.suite, f.drain(t, run))
}

func TestBlockActions_TryNow_TheLastTryEndsTheSuite(t *testing.T) {
	f := newBlockFixture(t, 1, func(o *suite.Options) { o.Block.Tries = 2 })
	run := f.start(t, context.Background(), 2)
	f.enterBlock(t)

	request(t, f.control.TryNow)
	f.runner.next(t).end(launchFails())
	waitBlock(t, f.sink, "after the first try", func(b domain.BlockStatus) bool { return !b.Trying && b.TriesLeft == 1 })
	f.time.awaitSleeper(t)
	request(t, f.control.TryNow)
	f.runner.next(t).end(launchFails())

	f.drainNothing(t, run)
	if reason := endOf(t, f.suite).Reason; reason != suite.EndBlocked {
		t.Errorf("End().Reason = %q, want %q", reason, suite.EndBlocked)
	}
}

func TestBlockActions_TryNowDuringATry_HasNoEffect(t *testing.T) {
	f := newBlockFixture(t, 1)
	run := f.start(t, context.Background(), 2)
	f.enterBlock(t)
	f.time.advance(t, time.Minute)
	try := f.runner.next(t)

	request(t, f.control.TryNow)
	f.runner.expectNoStart(t)
	try.end(launchFails())

	f.time.awaitSleeper(t)
	f.runner.expectNoStart(t)
	f.time.advance(t, 5*time.Minute)
	f.runner.next(t).end(passes())
	assertEndedComplete(t, f.suite, f.drain(t, run))
}

func TestBlockActions_TryNowOutsideABlock_IsNotRemembered(t *testing.T) {
	f := newBlockFixture(t, 1)
	run := f.start(t, context.Background(), 2)
	first := f.runner.next(t)

	request(t, f.control.TryNow)
	f.runner.expectNoStart(t)
	first.end(launchFails())
	for range launchLimit - 1 {
		f.runner.next(t).end(launchFails())
	}

	f.time.awaitSleeper(t)
	f.runner.expectNoStart(t)
	f.time.advance(t, time.Minute)
	f.runner.next(t).end(passes())
	assertEndedComplete(t, f.suite, f.drain(t, run))
}

func TestBlockActions_Pause_NoTryStartsAndAnOverdueTryStartsOnResume(t *testing.T) {
	f := newBlockFixture(t, 1)
	run := f.start(t, context.Background(), 2)
	f.enterLongWait(t)
	f.pause.Pause()

	f.time.jump(time.Hour)
	f.runner.expectNoStart(t)
	request(t, f.control.TryNow)
	f.runner.expectNoStart(t)
	f.pause.Resume()

	f.runner.expectOnly(t).end(passes())
	assertEndedComplete(t, f.suite, f.drain(t, run))
}

func TestBlockActions_TryNowWhilePaused_DoesNotShortenTheWait(t *testing.T) {
	f := newBlockFixture(t, 1)
	run := f.start(t, context.Background(), 2)
	f.enterBlock(t)

	f.pause.Pause()
	request(t, f.control.TryNow)
	f.runner.expectNoStart(t)
	f.pause.Resume()

	f.runner.expectNoStart(t)
	f.time.advance(t, time.Minute)
	f.runner.next(t).end(passes())
	assertEndedComplete(t, f.suite, f.drain(t, run))
}

func TestBlockActions_PauseDuringATry_HoldsBackTheNextTry(t *testing.T) {
	f := newBlockFixture(t, 1)
	run := f.start(t, context.Background(), 2)
	f.enterBlock(t)
	f.time.advance(t, time.Minute)
	try := f.runner.next(t)

	f.pause.Pause()
	try.end(launchFails())
	waitBlock(t, f.sink, "after the try", func(b domain.BlockStatus) bool { return !b.Trying && b.TriesLeft == 14 })
	f.time.jump(time.Hour)
	f.runner.expectNoStart(t)
	f.pause.Resume()

	f.runner.expectOnly(t).end(passes())
	assertEndedComplete(t, f.suite, f.drain(t, run))
}

func TestBlockActions_TheSubjectIsCheckedBeforeEveryTry(t *testing.T) {
	var checks atomic.Int32
	f := newBlockFixture(t, 1, func(o *suite.Options) {
		o.CheckSubject = func(context.Context) error { checks.Add(1); return nil }
	})
	run := f.start(t, context.Background(), 2)
	f.enterBlock(t)
	before := checks.Load()

	for i, wait := range []time.Duration{time.Minute, 5 * time.Minute} {
		f.time.advance(t, wait)
		try := f.runner.next(t)
		if got := checks.Load() - before; got != int32(i+1) {
			t.Errorf("subject checked %d times up to try %d, want %d", got, i+1, i+1)
		}
		try.end(launchFails())
		f.time.awaitSleeper(t)
	}
	f.control.FinishRunning()
	f.drainNothing(t, run)
}

func TestBlockActions_ASubjectCheckThatFailsBeforeATry_EndsTheSuite(t *testing.T) {
	cause := errors.New("agent changed")
	var changed atomic.Bool
	f := newBlockFixture(t, 1, func(o *suite.Options) {
		o.CheckSubject = func(context.Context) error {
			if changed.Load() {
				return cause
			}
			return nil
		}
	})
	run := f.start(t, context.Background(), 2)
	f.enterBlock(t)

	changed.Store(true)
	f.time.advance(t, time.Minute)

	sr := f.drainNothing(t, run)
	if end := endOf(t, f.suite); end.Reason != suite.EndSubjectChanged || !errors.Is(sr.err, cause) {
		t.Errorf("End() = %+v, Run error = %v, want %q caused by %v", end, sr.err, suite.EndSubjectChanged, cause)
	}
}
