package suitesession_test

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"mosaic-agent-test/internal/domain"
	"mosaic-agent-test/internal/suite"
	"mosaic-agent-test/internal/suitecheck"
	"mosaic-agent-test/internal/suitesession"
)

func (f *fixture) changeOrchestrator() {
	f.world.change(func() { f.world.orchestrator = "orchestrator-fp2" })
}

// assertStoppedForSubject expects the outcome of a session that ended because
// the orchestrator changed, with the queue over and the suite still saved.
func assertStoppedForSubject(t *testing.T, f *fixture, q suitesession.Queue, out suitesession.Outcome, done int) {
	t.Helper()
	if out.End.Reason != suite.EndSubjectChanged {
		t.Fatalf("end = %+v, want subject_changed", out.End)
	}
	var refused *suitesession.RefusedError
	if !errors.As(out.End.Err, &refused) {
		t.Fatalf("end error = %v, want a refusal", out.End.Err)
	}
	if got := refusalKinds(refused.Refusals); !slices.Equal(got, []suitecheck.RefusalKind{suitecheck.RefusalOrchestrator}) {
		t.Errorf("refusals = %v, want orchestrator", got)
	}
	if _, ok := f.next(t, q, suitesession.RunOptions{}); ok {
		t.Error("Next ran a suite after the session stopped")
	}
	if got := len(f.saved(t, out.Suite.SavedSuiteID).Repetitions); got != done {
		t.Errorf("%d saved repetitions, want %d", got, done)
	}
}

func TestSubject_ChangedBeforeTheFirstRunStartsNoRun(t *testing.T) {
	f := newFixture(t)
	q := f.start(t, f.newSuite(t, "main.suite.yaml"))
	f.changeOrchestrator()

	out := f.mustNext(t, q, suitesession.RunOptions{})

	if f.world.runCount() != 0 {
		t.Errorf("runs = %v, want none", f.world.runNames(0))
	}
	assertStoppedForSubject(t, f, q, out, 0)
}

func TestSubject_ChangedBeforeAQueuedSuiteStarts(t *testing.T) {
	f := newFixture(t)
	q := f.start(t, f.newSuite(t, "main.suite.yaml"), f.newSuite(t, "other.suite.yaml"))
	f.world.onRun = func(_ context.Context, _ domain.RunKey, nth int) runOutcome {
		if nth == 4 {
			f.changeOrchestrator()
		}
		return runPasses
	}
	first := f.mustNext(t, q, suitesession.RunOptions{})
	if first.End.Reason != suite.EndComplete {
		t.Fatalf("first suite end = %+v, want complete", first.End)
	}

	out := f.mustNext(t, q, suitesession.RunOptions{})

	if f.world.runCount() != 4 {
		t.Errorf("runs = %v, want none of the queued suite", f.world.runNames(4))
	}
	assertStoppedForSubject(t, f, q, out, 0)
	closeQueue(t, q)
	f.world.change(func() { f.world.orchestrator = "orchestrator-fp1" })
	f.finishSuite(t, out.Suite.SavedSuiteID)
}

func TestSubject_ChangedDuringAPause(t *testing.T) {
	f := newFixture(t)
	q := f.start(t, f.newSuite(t, "main.suite.yaml"))
	pause := suite.NewPauseControl()
	f.world.onRun = func(_ context.Context, _ domain.RunKey, nth int) runOutcome {
		if nth == 1 {
			pause.Pause()
			// The delay lets the scheduler see the pause before it ends.
			go func() {
				time.Sleep(300 * time.Millisecond)
				f.changeOrchestrator()
				pause.Resume()
			}()
		}
		return runPasses
	}

	out := f.mustNext(t, q, suitesession.RunOptions{Pause: pause})

	if f.world.runCount() != 1 {
		t.Errorf("runs = %v, want none after the pause", f.world.runNames(1))
	}
	assertStoppedForSubject(t, f, q, out, 1)
}

func TestSubject_ChangedDuringABlock(t *testing.T) {
	f := newFixture(t)
	q := f.start(t, f.newSuite(t, "main.suite.yaml", withBlock(domain.BlockSettings{FailedLaunches: 1, Tries: 3})))
	f.onWait = f.changeOrchestrator
	f.world.onRun = func(context.Context, domain.RunKey, int) runOutcome { return runFailsToLaunch }

	out := f.mustNext(t, q, suitesession.RunOptions{})

	if f.world.runCount() != 1 {
		t.Errorf("runs = %v, want no try after the change", f.world.runNames(1))
	}
	assertStoppedForSubject(t, f, q, out, 0)
}

func TestSubject_FailingComparisonEndsTheSession(t *testing.T) {
	f := newFixture(t)
	q := f.start(t, f.newSuite(t, "main.suite.yaml"))
	cause := errors.New("deployment tool is gone")
	f.world.change(func() { f.world.printErr = cause })

	out := f.mustNext(t, q, suitesession.RunOptions{})

	if out.End.Reason != suite.EndSubjectChanged || !errors.Is(out.End.Err, cause) || f.world.runCount() != 0 {
		t.Errorf("end = %+v with %d runs, want subject_changed with the cause and no run", out.End, f.world.runCount())
	}
	if _, ok := f.next(t, q, suitesession.RunOptions{}); ok {
		t.Error("Next ran a suite after the session stopped")
	}
}

// A session that ends for the subject ends the whole queue, also when the
// subject compares equal again before the next call.
func TestSubject_StopInTheFirstSuiteEndsTheWholeQueue(t *testing.T) {
	cases := []struct {
		name    string
		block   domain.BlockSettings
		arrange func(*fixture, *suite.PauseControl)
	}{
		{name: "changed during a pause", arrange: func(f *fixture, pause *suite.PauseControl) {
			f.world.onRun = func(_ context.Context, _ domain.RunKey, nth int) runOutcome {
				if nth == 1 {
					pause.Pause()
					// The delay lets the scheduler see the pause before it ends.
					go func() {
						time.Sleep(300 * time.Millisecond)
						f.changeOrchestrator()
						pause.Resume()
					}()
				}
				return runPasses
			}
		}},
		{name: "changed during a block",
			block: domain.BlockSettings{FailedLaunches: 1, Tries: 3},
			arrange: func(f *fixture, _ *suite.PauseControl) {
				f.onWait = f.changeOrchestrator
				f.world.onRun = func(context.Context, domain.RunKey, int) runOutcome { return runFailsToLaunch }
			}},
		{name: "comparison fails", arrange: func(f *fixture, _ *suite.PauseControl) {
			f.world.change(func() { f.world.printErr = errors.New("deployment tool is gone") })
		}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := newFixture(t)
			q := f.start(t,
				f.newSuite(t, "main.suite.yaml", withBlock(c.block)),
				f.newSuite(t, "other.suite.yaml"))
			queued := f.suites(t, q)
			pause := suite.NewPauseControl()
			c.arrange(f, pause)
			out := f.mustNext(t, q, suitesession.RunOptions{Pause: pause})
			if out.End.Reason != suite.EndSubjectChanged {
				t.Fatalf("end = %+v, want subject_changed", out.End)
			}
			f.onWait = nil
			f.world.change(func() {
				f.world.orchestrator, f.world.printErr, f.world.onRun = "orchestrator-fp1", nil, nil
			})
			runs := f.world.runCount()

			_, ok := f.next(t, q, suitesession.RunOptions{})

			if ok || f.world.runCount() != runs {
				t.Errorf("next = %v, further runs = %v; want the queue over", ok, f.world.runNames(runs))
			}
			closeQueue(t, q)
			f.finishSuite(t, queued[1].SavedSuiteID)
		})
	}
}
