package suitesession_test

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"mosaic-agent-test/internal/domain"
	"mosaic-agent-test/internal/savedsuite"
	"mosaic-agent-test/internal/suite"
	"mosaic-agent-test/internal/suitesession"
)

func TestStart_SavesTheSuiteBeforeAnyRun(t *testing.T) {
	f := newFixture(t)
	ns := f.newSuite(t, "main.suite.yaml", func(ns *suitesession.NewSuite) {
		ns.Input.SuitePath = "main.suite.yaml"
		ns.WorkspaceRoot = "ws"
	})

	q := f.start(t, ns)

	queued := f.suites(t, q)
	if len(queued) != 1 || queued[0].SuiteID != "main" || queued[0].Done != 0 || queued[0].Planned != 4 {
		t.Fatalf("queued suites = %+v, want suite main with 0 of 4 done", queued)
	}
	if f.world.runCount() != 0 {
		t.Fatalf("%d runs started by Start, want none", f.world.runCount())
	}
	h := f.saved(t, queued[0].SavedSuiteID).Header
	if h.SuiteID != "main" || !h.StartedAt.Equal(f.clock.Now()) {
		t.Errorf("header = %+v, want suite main started now", h)
	}
	if h.Subject.HarnessID != harnessA || h.Subject.Model != modelA || h.Subject.Agents["orchestrator"] != "orchestrator-fp1" {
		t.Errorf("subject = %+v, want harness, model and orchestrator fingerprint", h.Subject)
	}
	if len(h.Tests) != 2 || h.Tests[0].ID != "alpha" || h.Tests[0].Fingerprint != "alpha-fp1" ||
		h.Tests[0].Version != 1 || h.Tests[0].Repetitions != 2 || h.Tests[1].ID != "beta" {
		t.Errorf("saved tests = %+v, want alpha and beta in plan order", h.Tests)
	}
	assertSavedDefaults(t, h)
	for _, path := range []string{h.Inputs.SuitePath, h.Inputs.FixtureRoot, h.Inputs.CatalogFolder, h.WorkspaceRoot} {
		if !filepath.IsAbs(path) {
			t.Errorf("saved path %q is not absolute", path)
		}
	}
}

// assertSavedDefaults expects the run settings to be saved as resolved, so that
// a later change of a default does not reach a saved suite.
func assertSavedDefaults(t *testing.T, h savedsuite.Header) {
	t.Helper()
	if h.Retention != domain.RetainOnFailure || h.MaxConcurrentRuns != 1 || h.Block != domain.DefaultBlockSettings() {
		t.Errorf("retention %v, bound %d, block %+v; want the given ones and the default block", h.Retention, h.MaxConcurrentRuns, h.Block)
	}
	for i, p := range h.Tests {
		s := p.Settings
		if p.NumericID != i+1 || p.Description != "test "+p.ID || s.Repetitions == nil || *s.Repetitions != 2 ||
			s.PassRate == nil || *s.PassRate != 0.5 || s.Timeout == nil || *s.Timeout != time.Minute {
			t.Errorf("saved test = %+v, want its number, description and settings", p)
		}
	}
}

func TestStart_SavesTheDefaultConcurrencyBound(t *testing.T) {
	f := newFixture(t)
	ns := f.newSuite(t, "main.suite.yaml", func(ns *suitesession.NewSuite) { ns.MaxConcurrentRuns = 0 })

	q := f.start(t, ns)

	h := f.saved(t, f.suites(t, q)[0].SavedSuiteID).Header
	if h.MaxConcurrentRuns != suite.DefaultMaxConcurrentRuns {
		t.Errorf("saved bound = %d, want the default %d", h.MaxConcurrentRuns, suite.DefaultMaxConcurrentRuns)
	}
}

func TestStart_RunsASingleSuiteToTheEnd(t *testing.T) {
	f := newFixture(t)
	q := f.start(t, f.newSuite(t, "main.suite.yaml"))
	id := f.suites(t, q)[0].SavedSuiteID

	out := f.mustNext(t, q, suitesession.RunOptions{})

	if out.End.Reason != suite.EndComplete || out.Report.Partial {
		t.Errorf("end = %+v partial = %v, want a complete report", out.End, out.Report.Partial)
	}
	if got := reportRuns(out.Report); !slices.Equal(got, allMainRuns) {
		t.Errorf("report runs = %v, want %v", got, allMainRuns)
	}
	if out.Report.SavedSuiteID != id || out.Suite.SavedSuiteID != id {
		t.Errorf("saved suite ID of report %q and outcome %q, want %q", out.Report.SavedSuiteID, out.Suite.SavedSuiteID, id)
	}
	if got := len(f.saved(t, id).Repetitions); got != 4 {
		t.Errorf("%d saved repetitions, want 4", got)
	}
	if _, ok := f.next(t, q, suitesession.RunOptions{}); ok {
		t.Error("Next returned a suite after the last one")
	}
}

func TestStart_QueueIsSavedAsAWholeBeforeTheFirstRun(t *testing.T) {
	f := newFixture(t)

	q := f.start(t, f.newSuite(t, "main.suite.yaml"), f.newSuite(t, "other.suite.yaml"))

	queued := f.suites(t, q)
	if len(queued) != 2 || queued[0].SuiteID != "main" || queued[1].SuiteID != "other" {
		t.Fatalf("queued suites = %+v, want main then other", queued)
	}
	if got := len(f.list(t)); got != 2 || f.world.runCount() != 0 {
		t.Fatalf("saved suites = %d, runs = %d; want 2 and 0", got, f.world.runCount())
	}
	first := f.mustNext(t, q, suitesession.RunOptions{})
	second := f.mustNext(t, q, suitesession.RunOptions{})
	if first.Suite.SuiteID != "main" || second.Suite.SuiteID != "other" {
		t.Errorf("ran %q then %q, want main then other", first.Suite.SuiteID, second.Suite.SuiteID)
	}
	if got := reportRuns(second.Report); !slices.Equal(got, []string{"gamma/1", "gamma/2"}) {
		t.Errorf("second report runs = %v", got)
	}
}

func TestStart_FailingToSaveOneSuiteLeavesNoneSaved(t *testing.T) {
	f := newFixture(t)
	suites := []suitesession.NewSuite{f.newSuite(t, "main.suite.yaml"), f.newSuite(t, "other.suite.yaml")}
	f.world.change(func() { f.world.testPrintErr = "gamma" })

	q, err := f.tryStart(t, suites...)

	if err == nil {
		_ = q.Close()
		t.Fatal("Start succeeded although a fingerprint cannot be computed")
	}
	if got := f.list(t); len(got) != 0 {
		t.Errorf("saved suites = %+v, want none", got)
	}
}

func TestStart_SavesEachRepetitionWhileTheSuiteRuns(t *testing.T) {
	f := newFixture(t)
	q := f.start(t, f.newSuite(t, "main.suite.yaml"))
	id := f.suites(t, q)[0].SavedSuiteID
	var seen []int
	f.world.onRun = func(context.Context, domain.RunKey, int) runOutcome {
		s, err := f.store.Load(id)
		if err != nil {
			t.Errorf("Load while running: %v", err)
		}
		seen = append(seen, len(s.Repetitions))
		return runPasses
	}

	f.mustNext(t, q, suitesession.RunOptions{})

	if !slices.Equal(seen, []int{0, 1, 2, 3}) {
		t.Errorf("repetitions saved at the start of each run = %v, want 0 1 2 3", seen)
	}
}

func TestStart_SavesOutputOfFailedLaunchesAndTimeouts(t *testing.T) {
	f := newFixture(t)
	q := f.start(t, f.newSuite(t, "main.suite.yaml"))
	id := f.suites(t, q)[0].SavedSuiteID
	f.world.onRun = func(_ context.Context, _ domain.RunKey, nth int) runOutcome {
		switch nth {
		case 1:
			return runFailsToLaunch
		case 2:
			return runTimesOut
		}
		return runPasses
	}

	f.mustNext(t, q, suitesession.RunOptions{})

	outputs, err := f.store.Outputs(id)
	if err != nil || len(outputs) != 2 {
		t.Fatalf("outputs = %+v, err = %v; want 2", outputs, err)
	}
	if outputs[0].Kind != domain.OutputFailedLaunch || outputs[0].Message == "" || outputs[0].Stderr != "harness: exit status 1" {
		t.Errorf("first output = %+v, want the failed launch", outputs[0])
	}
	if outputs[1].Kind != domain.OutputTimeout || outputs[1].Stderr != "slow" || outputs[1].Key.TestName != "alpha" {
		t.Errorf("second output = %+v, want the timeout of alpha", outputs[1])
	}
}

func TestStart_StopsWithAnErrorWhenSavingFails(t *testing.T) {
	f := newFixture(t)
	q := f.start(t, f.newSuite(t, "main.suite.yaml"), f.newSuite(t, "other.suite.yaml"))
	id := f.suites(t, q)[0].SavedSuiteID
	// A file in the place of the output folder makes saving output fail.
	if err := os.WriteFile(filepath.Join(f.root, id, "output"), []byte("x"), 0o644); err != nil {
		t.Fatalf("blocking the output folder: %v", err)
	}
	f.world.onRun = func(_ context.Context, _ domain.RunKey, _ int) runOutcome { return runFailsToLaunch }

	out := f.mustNext(t, q, suitesession.RunOptions{})

	if out.End.Reason != suite.EndSaveFailed || out.End.Err == nil || !strings.Contains(out.End.Err.Error(), id) {
		t.Errorf("end = %+v, want a save failure naming saved suite %s", out.End, id)
	}
	if _, ok := f.next(t, q, suitesession.RunOptions{}); ok || f.world.runCount() != 1 {
		t.Errorf("session went on after saving failed: next = %v, runs = %d", ok, f.world.runCount())
	}
}

func TestStart_StopsWithAnErrorWhenSavingARepetitionFails(t *testing.T) {
	f := newFixture(t)
	q := f.start(t, f.newSuite(t, "main.suite.yaml"))
	id := f.suites(t, q)[0].SavedSuiteID
	// A folder in the place of the record file makes saving a repetition fail.
	records := filepath.Join(f.root, id, "records-0.log")
	if err := os.Remove(records); err != nil {
		t.Fatalf("removing the record file: %v", err)
	}
	if err := os.Mkdir(records, 0o755); err != nil {
		t.Fatalf("blocking the record file: %v", err)
	}

	out := f.mustNext(t, q, suitesession.RunOptions{})

	if out.End.Reason != suite.EndSaveFailed || out.End.Err == nil || !strings.Contains(out.End.Err.Error(), id) {
		t.Errorf("end = %+v, want a save failure naming saved suite %s", out.End, id)
	}
	if f.world.runCount() != 1 {
		t.Errorf("runs = %v, want none after saving failed", f.world.runNames(0))
	}
}

// Each way a session stops early ends the whole queue, and every suite of it,
// started or not, can be continued afterwards.
func TestStart_QueueEndingEarlyKeepsEverySuiteContinuable(t *testing.T) {
	cases := []struct {
		name  string
		block domain.BlockSettings
		onRun func(context.Context, *suite.RunControl) runOutcome
		want  suite.EndReason
	}{
		{
			name: "user lets running runs finish",
			onRun: func(_ context.Context, c *suite.RunControl) runOutcome {
				c.FinishRunning()
				return runPasses
			},
			want: suite.EndStopped,
		},
		{
			name: "user stops now",
			onRun: func(ctx context.Context, c *suite.RunControl) runOutcome {
				c.StopNow()
				<-ctx.Done()
				return runCancelled
			},
			want: suite.EndStopped,
		},
		{
			name:  "block used up its tries",
			block: domain.BlockSettings{FailedLaunches: 1, Tries: 1},
			onRun: func(context.Context, *suite.RunControl) runOutcome { return runFailsToLaunch },
			want:  suite.EndBlocked,
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := newFixture(t)
			q := f.start(t,
				f.newSuite(t, "main.suite.yaml", withBlock(c.block)),
				f.newSuite(t, "other.suite.yaml", withBlock(c.block)))
			queued := f.suites(t, q)
			control := suite.NewRunControl()
			f.world.onRun = func(ctx context.Context, _ domain.RunKey, _ int) runOutcome { return c.onRun(ctx, control) }

			out := f.mustNext(t, q, suitesession.RunOptions{Control: control})

			if out.End.Reason != c.want || !out.Report.Partial {
				t.Errorf("end = %+v partial = %v, want %s with a partial report", out.End, out.Report.Partial, c.want)
			}
			runs := f.world.runCount()
			if _, ok := f.next(t, q, suitesession.RunOptions{Control: control}); ok {
				t.Error("Next ran a later suite after the session ended")
			}
			if f.world.runCount() != runs {
				t.Errorf("runs started after the session ended: %v", f.world.runNames(runs))
			}
			closeQueue(t, q)
			f.world.change(func() { f.world.onRun = nil })
			for _, qs := range queued {
				final := f.finishSuite(t, qs.SavedSuiteID)
				if final.Report.Partial || final.Report.DoneRepetitions != qs.Planned {
					t.Errorf("continued %s: done %d of %d", qs.SuiteID, final.Report.DoneRepetitions, qs.Planned)
				}
			}
		})
	}
}
