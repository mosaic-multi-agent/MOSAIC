package suitesession_test

import (
	"errors"
	"reflect"
	"slices"
	"testing"
	"time"

	"mosaic-agent-test/internal/savedsuite"
	"mosaic-agent-test/internal/suitesession"
)

func TestReport_PartialBeforeAnyRepetitionIsDoneAlsoWhileInUse(t *testing.T) {
	f := newFixture(t)
	q := f.start(t, f.newSuite(t, "main.suite.yaml"))
	id := f.suites(t, q)[0].SavedSuiteID
	saved := f.saved(t, id)

	r := f.mustReport(t, id)

	if !r.Partial || r.DoneRepetitions != 0 || r.PlannedRepetitions != 4 || len(r.Tests) != 2 {
		t.Errorf("report = partial %v, %d of %d, %d tests; want 0 of 4 of both tests",
			r.Partial, r.DoneRepetitions, r.PlannedRepetitions, len(r.Tests))
	}
	if r.SavedSuiteID != id || r.SuiteID != "main" || r.ToolVersion != toolVersion {
		t.Errorf("report identity = %q %q %q", r.SavedSuiteID, r.SuiteID, r.ToolVersion)
	}
	if !reflect.DeepEqual(f.saved(t, id), saved) || f.world.runCount() != 0 {
		t.Error("reporting changed the saved suite or started a run")
	}
}

func TestReport_PartialOfAnUnfinishedSuiteChangesNothing(t *testing.T) {
	f := newFixture(t)
	id := f.savedAfter(t, 3)
	saved, runs := f.saved(t, id), f.world.runCount()

	first := f.mustReport(t, id)
	second := f.mustReport(t, id)

	if !first.Partial || first.DoneRepetitions != 3 || first.PlannedRepetitions != 4 {
		t.Errorf("report = partial %v, %d of %d; want 3 of 4", first.Partial, first.DoneRepetitions, first.PlannedRepetitions)
	}
	if got := reportRuns(first); !slices.Equal(got, allMainRuns[:3]) {
		t.Errorf("report runs = %v", got)
	}
	if !reflect.DeepEqual(first, second) {
		t.Error("two reports of an unchanged saved suite differ")
	}
	assertUntouched(t, f, id, saved, runs)
}

func TestReport_OneReportForAllSessionsWithAllHarnessVersions(t *testing.T) {
	f := newFixture(t)
	start := f.clock.Now()
	id := f.savedAfter(t, 1)
	f.clock.Advance(48 * time.Hour)
	f.world.change(func() { f.world.harnessVersion = "2.0" })

	final := f.finishSuite(t, id)
	r := f.mustReport(t, id)

	if r.Partial || !slices.Equal(reportRuns(r), allMainRuns) || !slices.Equal(reportRuns(final.Report), allMainRuns) {
		t.Errorf("reports = %v and %v, want every repetition once", reportRuns(r), reportRuns(final.Report))
	}
	if want := []string{"1.0", "2.0"}; !slices.Equal(r.HarnessVersions, want) || !slices.Equal(final.Report.HarnessVersions, want) {
		t.Errorf("harness versions = %v and %v, want %v", r.HarnessVersions, final.Report.HarnessVersions, want)
	}
	if !r.StartedAt.Equal(start) || !final.Report.StartedAt.Equal(start) {
		t.Errorf("start times = %v and %v, want that of the saved suite %v", r.StartedAt, final.Report.StartedAt, start)
	}
}

func TestReport_NeedsNoValidationOfTheCurrentFiles(t *testing.T) {
	f := newFixture(t)
	id := f.savedAfter(t, 1)
	f.world.change(func() {
		f.world.invalid = "definition is broken"
		f.world.harnesses = map[string]bool{}
		f.world.orchestrator = "orchestrator-fp2"
	})

	if r := f.mustReport(t, id); r.DoneRepetitions != 1 {
		t.Errorf("done = %d, want 1", r.DoneRepetitions)
	}
}

func TestDelete_DiscardsAnUnfinishedAndRemovesAFinishedSuite(t *testing.T) {
	for name, stopAfter := range map[string]int{"unfinished": 1, "finished": 0} {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)
			id := f.savedAfter(t, stopAfter)
			if got := f.list(t); len(got) != 1 || got[0].ID != id {
				t.Fatalf("list = %+v, want the saved suite kept", got)
			}

			if err := f.delete(t, id); err != nil {
				t.Fatalf("Delete: %v", err)
			}

			if got := f.list(t); len(got) != 0 {
				t.Errorf("list = %+v, want empty", got)
			}
			if _, err := f.report(t, id); !errors.Is(err, savedsuite.ErrNotFound) {
				t.Errorf("Report = %v, want ErrNotFound", err)
			}
		})
	}
}

func TestList_ShowsUnfinishedAndFinishedSuites(t *testing.T) {
	f := newFixture(t)
	unfinished := f.savedAfter(t, 1)
	f.clock.Advance(time.Hour)
	q := f.start(t, f.newSuite(t, "other.suite.yaml"))
	finished := f.suites(t, q)[0].SavedSuiteID
	f.mustNext(t, q, suitesession.RunOptions{})
	closeQueue(t, q)

	got := f.list(t)

	if len(got) != 2 || got[0].ID != finished || got[1].ID != unfinished {
		t.Fatalf("list = %+v, want newest first", got)
	}
	if got[0].Done != 2 || got[0].Planned != 2 || got[1].Done != 1 || got[1].Planned != 4 {
		t.Errorf("progress = %d/%d and %d/%d", got[0].Done, got[0].Planned, got[1].Done, got[1].Planned)
	}
}
