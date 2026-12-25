package suite_test

// Tests for the end of a block: the successful try is a repetition and the
// warm-up run, and parallel runs follow only then.

import (
	"context"
	"fmt"
	"maps"
	"testing"
	"time"

	"mosaic-agent-test/internal/domain"
	"mosaic-agent-test/internal/suite"
)

func TestBlock_TheSuccessfulTry_GoesAloneAndParallelRunsFollow(t *testing.T) {
	const bound = 4
	f := newBlockFixture(t, bound)
	run := f.start(t, context.Background(), 8)
	f.enterBlock(t)

	f.time.advance(t, time.Minute)
	try := f.runner.expectOnly(t)
	if try.key.RunNumber != 1 {
		t.Errorf("tried repetition %d, want 1", try.key.RunNumber)
	}
	try.end(passes())

	parallel := f.runner.nextN(t, bound)
	f.runner.expectNoStart(t)
	endAll(parallel, passes())
	sr := f.drain(t, run)

	assertEndedComplete(t, f.suite, sr)
	if got := len(repetitionNumbers(sr.result)); got != 8 {
		t.Errorf("report holds %d repetitions, want 8 with the try among them", got)
	}
	if got := f.recorder.savedKeys()["test-a/1"]; got != 1 {
		t.Errorf("repetition of the try was saved %d times, want 1", got)
	}
}

func TestBlock_ABlockFromTheParallelPhase_IsFollowedByOneSingleRun(t *testing.T) {
	const bound = 3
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
	endAll(inFlight, passes())

	f.time.advance(t, time.Minute)
	f.runner.expectOnly(t).end(passes())

	parallel := f.runner.nextN(t, bound)
	endAll(parallel, passes())
	sr := f.drain(t, run)

	assertEndedComplete(t, f.suite, sr)
	assertSavedOnce(t, f.recorder, 12)
	if got := len(repetitionNumbers(sr.result)); got != 12 {
		t.Errorf("report holds %d repetitions, want 12", got)
	}
	aggregate := sr.result.Tests[0].Aggregate
	if aggregate.Excluded != 0 || aggregate.Counted != 12 {
		t.Errorf("Excluded/Counted = %d/%d, want no failed launch: 0/12", aggregate.Excluded, aggregate.Counted)
	}
}

// assertSavedOnce checks that repetitions 1 to n of test-a were each saved once.
func assertSavedOnce(t *testing.T, recorder *mockRecorder, n int) {
	t.Helper()
	want := map[string]int{}
	for i := 1; i <= n; i++ {
		want[fmt.Sprintf("test-a/%d", i)] = 1
	}
	if got := recorder.savedKeys(); !maps.Equal(got, want) {
		t.Errorf("saved repetitions = %v, want %v", got, want)
	}
}

func TestBlock_ATryThatIsNoFailedLaunch_EndsTheBlock(t *testing.T) {
	// launches are the failed ones, the 6 repetitions and the repeat of a fault.
	cases := map[string]struct {
		outcome  scriptedOutcome
		launches int
	}{
		"failing verdict":  {scriptedOutcome{evidence: failingEvidence()}, launchLimit + 6},
		"wrong model":      {scriptedOutcome{evidence: withObservedModel(passingEvidence(), "model-b")}, launchLimit + 6},
		"fault during run": {faults(), launchLimit + 7},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			const bound = 3
			f := newBlockFixture(t, bound)
			run := f.start(t, context.Background(), 6)
			f.enterBlock(t)
			f.time.advance(t, time.Minute)

			f.runner.expectOnly(t).end(c.outcome)

			endAll(f.runner.nextN(t, bound), passes())
			f.drain(t, run)
			assertSavedOnce(t, f.recorder, 6)
			if calls, _ := f.runner.counts(); calls != c.launches {
				t.Errorf("runner was called %d times, want %d", calls, c.launches)
			}
			if reason := endOf(t, f.suite).Reason; reason != suite.EndComplete {
				t.Errorf("End().Reason = %q, want %q", reason, suite.EndComplete)
			}
		})
	}
}
