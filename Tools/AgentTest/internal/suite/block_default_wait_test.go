package suite_test

// Tests for a block with the default wait, which takes real time. The waits are
// kept to fractions of a second, or ended by stopping.

import (
	"context"
	"testing"
	"time"

	"mosaic-agent-test/internal/domain"
	"mosaic-agent-test/internal/suite"
)

type realClock struct{}

func (realClock) Now() time.Time { return time.Now() }

func withDefaultWait(o *suite.Options) {
	o.Clock = realClock{}
	o.Wait = nil
}

func TestBlockDefaultWait_TriesAreTheLongestWaitApart(t *testing.T) {
	const longest = 100 * time.Millisecond
	// The system timer is coarse, so a wait may be measured slightly short.
	const atLeast = longest - 20*time.Millisecond
	f := newBlockFixture(t, 1, withDefaultWait, func(o *suite.Options) {
		o.Block = domain.BlockSettings{LongestWait: longest, Tries: 2}
	})
	run := f.start(t, context.Background(), 2)
	for range launchLimit - 1 {
		f.runner.next(t).end(launchFails())
	}
	last := f.runner.next(t)

	for try := 1; try <= 2; try++ {
		ended := time.Now()
		last.end(launchFails())
		last = f.runner.next(t)
		if waited := time.Since(ended); waited < atLeast {
			t.Errorf("try %d started after %v, want about %v", try, waited, longest)
		}
	}
	last.end(launchFails())

	f.drainNothing(t, run)
	if reason := endOf(t, f.suite).Reason; reason != suite.EndBlocked {
		t.Errorf("End().Reason = %q, want %q", reason, suite.EndBlocked)
	}
}

func TestBlockDefaultWait_StoppingEndsALongWaitAtOnce(t *testing.T) {
	for _, name := range []string{"stop now", "cancel"} {
		t.Run(name, func(t *testing.T) {
			// The default settings: the first wait is a minute.
			f := newBlockFixture(t, 1, withDefaultWait)
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			run := f.start(t, ctx, 2)
			for range launchLimit {
				f.runner.next(t).end(launchFails())
			}
			waitBlock(t, f.sink, "at all", anyStatus)

			stopActions()[name](f, cancel)

			assertBlockStopped(t, f, f.drainNothing(t, run), 0)
		})
	}
}
