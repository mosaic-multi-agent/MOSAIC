package suitesession_test

import (
	"context"
	"fmt"
	"path/filepath"
	"slices"
	"sync"
	"testing"
	"time"

	"mosaic-agent-test/internal/domain"
	"mosaic-agent-test/internal/preflight"
	"mosaic-agent-test/internal/suite"
	"mosaic-agent-test/internal/suitesession"
)

type eventSink struct {
	mu     sync.Mutex
	events []domain.ProgressEvent
}

func (s *eventSink) Emit(ev domain.ProgressEvent) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.events = append(s.events, ev)
}

func (s *eventSink) ofKind(kind domain.ProgressKind) []domain.ProgressEvent {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []domain.ProgressEvent
	for _, ev := range s.events {
		if ev.Kind == kind {
			out = append(out, ev)
		}
	}
	return out
}

func TestContinue_RunsOnlyTheMissingRepetitions(t *testing.T) {
	for stopAfter := 1; stopAfter <= 3; stopAfter++ {
		t.Run(fmt.Sprintf("interrupted after %d runs", stopAfter), func(t *testing.T) {
			f := newFixture(t)
			id := f.savedAfter(t, stopAfter)
			before := f.world.runCount()

			out := f.finishSuite(t, id)

			if got := f.world.runNames(before); !slices.Equal(got, allMainRuns[stopAfter:]) {
				t.Errorf("continued runs = %v, want %v", got, allMainRuns[stopAfter:])
			}
			if got := reportRuns(out.Report); !slices.Equal(got, allMainRuns) || out.Report.Partial {
				t.Errorf("report runs = %v partial = %v, want every repetition once", got, out.Report.Partial)
			}
		})
	}
}

func TestContinue_OverSeveralSessionsEndsInOneCompleteReport(t *testing.T) {
	f := newFixture(t)
	id := f.savedAfter(t, 1)
	for session := 2; session <= 3; session++ {
		q, err := f.resume(t, id, suitesession.Selection{})
		if err != nil {
			t.Fatalf("Continue in session %d: %v", session, err)
		}
		queued := f.suites(t, q)
		if len(queued) != 1 || queued[0].Done != session-1 || queued[0].Planned != 4 {
			t.Fatalf("session %d queue = %+v, want %d of 4 done", session, queued, session-1)
		}
		out := f.runSession(t, q, 1)
		if out.End.Reason != suite.EndStopped {
			t.Fatalf("session %d end = %+v, want stopped", session, out.End)
		}
		closeQueue(t, q)
	}

	out := f.finishSuite(t, id)

	if got := f.world.runNames(0); !slices.Equal(got, allMainRuns) {
		t.Errorf("runs over all sessions = %v, want each repetition once", got)
	}
	if got := reportRuns(out.Report); !slices.Equal(got, allMainRuns) {
		t.Errorf("report runs = %v", got)
	}
	ids := map[string]bool{}
	for _, r := range f.world.allRuns() {
		ids[r.key.RunID] = true
	}
	if len(ids) != 4 {
		t.Errorf("%d different run IDs for 4 runs", len(ids))
	}
}

func TestContinue_AnnouncesTheRepetitionsOfEarlierSessions(t *testing.T) {
	f := newFixture(t)
	id := f.savedAfter(t, 3)
	q, err := f.resume(t, id, suitesession.Selection{})
	if err != nil {
		t.Fatalf("Continue: %v", err)
	}
	sink := &eventSink{}

	f.mustNext(t, q, suitesession.RunOptions{Progress: sink})

	started := sink.ofKind(domain.ProgressSuiteStarted)
	if len(started) != 1 || started[0].DoneRuns != 3 || started[0].TotalRuns != 4 {
		t.Errorf("suite started events = %+v, want 3 of 4 done", started)
	}
}

// The files the suite file holds may change without any test changing; the
// saved suite keeps what it was started with.
func TestContinue_UsesTheSettingsSavedWithTheSuite(t *testing.T) {
	f := newFixture(t)
	turns := 7
	id := f.savedAfter(t, 1, withOverrides(preflight.Overrides{TurnLimit: &turns}))
	for _, name := range []string{"alpha", "beta"} {
		f.world.editTest("main.suite.yaml", name, func(d *testDef) { d.timeout, d.passRate = time.Hour, 1.0 })
	}

	f.finishSuite(t, id)

	for _, r := range f.world.allRuns() {
		if *r.settings.Timeout != time.Minute || *r.settings.PassRate != 0.5 || *r.settings.TurnLimit != 7 {
			t.Errorf("settings of %s/%d = %v %v, want the saved ones", r.key.TestName, r.key.RunNumber, *r.settings.Timeout, *r.settings.PassRate)
		}
		assertSavedFolders(t, f, r.config)
		if r.config.Retention != domain.RetainOnFailure {
			t.Errorf("config = %+v, want the saved retention", r.config)
		}
		if r.config.HarnessID != harnessA || r.model != modelA {
			t.Errorf("harness %q model %q, want the saved ones", r.config.HarnessID, r.model)
		}
	}
}

// assertSavedFolders expects the harness to be bound to the folders the suite
// was started with.
func assertSavedFolders(t *testing.T, f *fixture, cfg suitesession.HarnessConfig) {
	t.Helper()
	got := [3]string{cfg.WorkspaceRoot, cfg.FixtureRoot, cfg.CatalogFolder}
	want := [3]string{filepath.Join(f.dir, "ws"), filepath.Join(f.dir, "fixtures"), filepath.Join(f.dir, "catalog")}
	if got != want {
		t.Errorf("workspace, fixture and catalog folder = %v, want %v", got, want)
	}
}

func TestContinue_KeepsASavedRepetitionOverride(t *testing.T) {
	f := newFixture(t)
	reps := 3
	id := f.savedAfter(t, 2, withOverrides(preflight.Overrides{Repetitions: &reps}))

	out := f.finishSuite(t, id)

	if got := f.world.runCount(); got != 6 || out.Report.PlannedRepetitions != 6 {
		t.Errorf("runs = %d, planned = %d, want 6", got, out.Report.PlannedRepetitions)
	}
}

func TestContinue_UsesTheSavedBlockSettings(t *testing.T) {
	f := newFixture(t)
	id := f.savedAfter(t, 1, withBlock(domain.BlockSettings{FailedLaunches: 2, Tries: 1}))
	q, err := f.resume(t, id, suitesession.Selection{})
	if err != nil {
		t.Fatalf("Continue: %v", err)
	}
	before := f.world.runCount()
	f.world.onRun = func(context.Context, domain.RunKey, int) runOutcome { return runFailsToLaunch }

	out := f.mustNext(t, q, suitesession.RunOptions{})

	if out.End.Reason != suite.EndBlocked || f.world.runCount()-before != 3 {
		t.Errorf("end = %+v after %d launches, want blocked after 3", out.End, f.world.runCount()-before)
	}
}

func TestContinue_KeepsTheSavedConcurrencyBound(t *testing.T) {
	f := newFixture(t)
	for _, name := range []string{"alpha", "beta"} {
		f.world.editTest("main.suite.yaml", name, func(d *testDef) { d.reps = 4 })
	}
	id := f.savedAfter(t, 1)
	var mu sync.Mutex
	active, peak := 0, 0
	f.world.onRun = func(context.Context, domain.RunKey, int) runOutcome {
		mu.Lock()
		active++
		peak = max(peak, active)
		mu.Unlock()
		time.Sleep(20 * time.Millisecond)
		mu.Lock()
		active--
		mu.Unlock()
		return runPasses
	}
	q, err := f.resume(t, id, suitesession.Selection{})
	if err != nil {
		t.Fatalf("Continue: %v", err)
	}

	f.mustNext(t, q, suitesession.RunOptions{})

	if peak != 1 {
		t.Errorf("peak of concurrent runs = %d, want the saved bound 1", peak)
	}
}
