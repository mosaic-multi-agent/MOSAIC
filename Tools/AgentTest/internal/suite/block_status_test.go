package suite_test

// Tests for what the frontends are told during a block.

import (
	"context"
	"testing"
	"time"

	"mosaic-agent-test/internal/domain"
	"mosaic-agent-test/internal/suite"
)

func assertStatus(t *testing.T, when string, got, want domain.BlockStatus) {
	t.Helper()
	if got.Message != want.Message || !got.NextTry.Equal(want.NextTry) ||
		got.TriesLeft != want.TriesLeft || got.Trying != want.Trying {
		t.Errorf("status %s = %+v, want %+v", when, got, want)
	}
}

func anyStatus(domain.BlockStatus) bool { return true }

func TestBlockStatus_ShowsTheMessageNextTryAndTriesLeft_ChangingWithEveryTry(t *testing.T) {
	f := newBlockFixture(t, 1)
	run := f.start(t, context.Background(), 2)
	for range launchLimit {
		f.runner.next(t).end(launchFailsWith("quota exceeded"))
	}
	f.time.awaitSleeper(t)
	start := f.time.clock.Now()

	assertStatus(t, "at the start of the block", waitBlock(t, f.sink, "at all", anyStatus),
		domain.BlockStatus{Message: "quota exceeded", NextTry: start.Add(time.Minute), TriesLeft: 15})

	f.time.advance(t, time.Minute)
	try := f.runner.next(t)
	trying := waitBlock(t, f.sink, "of a try", func(b domain.BlockStatus) bool { return b.Trying })
	assertStatus(t, "during the try", trying,
		domain.BlockStatus{Message: "quota exceeded", NextTry: start.Add(time.Minute), TriesLeft: 14, Trying: true})

	f.time.clock.Advance(30 * time.Second)
	try.end(launchFailsWith("service unavailable"))
	after := waitBlock(t, f.sink, "after the try", func(b domain.BlockStatus) bool { return !b.Trying && b.TriesLeft == 14 })
	assertStatus(t, "after the try", after, domain.BlockStatus{
		Message:   "service unavailable",
		NextTry:   start.Add(time.Minute + 30*time.Second + 5*time.Minute),
		TriesLeft: 14,
	})

	f.control.FinishRunning()
	f.drainNothing(t, run)
}

func TestBlockStatus_IsSentAtLeastOnceAMinuteDuringAWait(t *testing.T) {
	f := newBlockFixture(t, 1)
	run := f.start(t, context.Background(), 2)
	f.enterLongWait(t)

	f.time.advance(t, 14*time.Minute)

	// The wait in progress began with the second failed try.
	var last time.Time
	for _, ev := range f.sink.all() {
		if ev.Block == nil {
			continue
		}
		if !last.IsZero() && ev.At.Sub(last) > time.Minute {
			t.Errorf("no status between %v and %v", last, ev.At)
		}
		last = ev.At
	}
	if last.IsZero() || f.time.clock.Now().Sub(last) > time.Minute {
		t.Errorf("latest status at %v, now %v, want at most a minute ago", last, f.time.clock.Now())
	}
	f.control.FinishRunning()
	f.drainNothing(t, run)
}

func TestBlockStatus_EndsWithTheBlock(t *testing.T) {
	f := newBlockFixture(t, 2)
	run := f.start(t, context.Background(), 3)
	f.enterBlock(t)
	for _, ev := range f.sink.all() {
		if ev.Kind == domain.ProgressTestStarted && ev.Block != nil {
			t.Errorf("a run before the block carries %+v, want no block", ev.Block)
		}
	}
	f.time.advance(t, time.Minute)

	f.runner.next(t).end(passes())
	sr := f.drain(t, run)

	assertEndedComplete(t, f.suite, sr)
	finished := eventsOfKind(f.sink, domain.ProgressTestFinished)
	if len(finished) == 0 {
		t.Fatal("no repetition was shown as finished")
	}
	for _, ev := range append(finished, eventsOfKind(f.sink, domain.ProgressSuiteFinished)...) {
		if ev.Block != nil {
			t.Errorf("%s carries %+v after the block, want none", ev.Kind, ev.Block)
		}
	}
	if b := latestBlock(f.sink); b != nil {
		t.Errorf("latest block = %+v, want none", b)
	}
}

func TestBlockStatus_EventsOfRunsStillInProgress_CarryTheBlock(t *testing.T) {
	const bound = 6
	f := newBlockFixture(t, bound)
	run := f.start(t, context.Background(), 12)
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
	waitBlock(t, f.sink, "at all", anyStatus)

	inFlight[0].end(passes())
	waitEvents(t, f.sink, domain.ProgressTestFinished, 2)

	finished := eventsOfKind(f.sink, domain.ProgressTestFinished)
	if finished[1].Block == nil {
		t.Error("a run finishing during the block carries no block")
	}
	f.control.StopNow()
	f.drainNothing(t, run)
}

func TestBlockStatus_GivingUp_TheFinishedSuiteIsNotBlocked(t *testing.T) {
	f := newBlockFixture(t, 1, func(o *suite.Options) { o.Block.Tries = 1 })
	run := f.start(t, context.Background(), 2)
	f.enterBlock(t)
	f.time.advance(t, time.Minute)

	f.runner.next(t).end(launchFails())
	f.drainNothing(t, run)

	if reason := endOf(t, f.suite).Reason; reason != suite.EndBlocked {
		t.Errorf("End().Reason = %q, want %q", reason, suite.EndBlocked)
	}
	finished := eventsOfKind(f.sink, domain.ProgressSuiteFinished)
	if len(finished) != 1 || finished[0].Block != nil {
		t.Errorf("suite finished events = %+v, want one without a block", finished)
	}
}
