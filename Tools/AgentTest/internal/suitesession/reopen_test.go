package suitesession_test

import (
	"errors"
	"reflect"
	"slices"
	"testing"
	"time"

	"mosaic-agent-test/internal/report"
	"mosaic-agent-test/internal/suitecheck"
	"mosaic-agent-test/internal/suitesession"
)

// runIDs returns the run ID of every run of one test in a report.
func runIDs(r report.Result, test string) []string {
	var out []string
	for _, tr := range r.Tests {
		if tr.TestName == test {
			for _, run := range tr.Runs {
				out = append(out, run.Key.RunID)
			}
		}
	}
	return out
}

func TestReopen_OnlyTheChangedTestRunsAgain(t *testing.T) {
	f := newFixture(t)
	id := f.savedAfter(t, 0)
	old := f.mustReport(t, id)
	f.world.changeTest("main.suite.yaml", "beta")

	check, err := f.check(t, id, suitesession.Selection{})
	if err != nil {
		t.Fatalf("Check: %v", err)
	}
	want := []suitecheck.ChangedTest{{ID: "beta", Finished: 2}}
	if len(check.Refusals) != 0 || !slices.Equal(check.Changed, want) || check.Remaining != 2 {
		t.Fatalf("check = %+v remaining %d, want beta changed and 2 to run", check.Outcome, check.Remaining)
	}
	before := f.world.runCount()

	out := f.finishSuite(t, id, "beta")

	if got := f.world.runNames(before); !slices.Equal(got, []string{"beta/1", "beta/2"}) {
		t.Errorf("runs after reopening = %v, want only beta", got)
	}
	if got := reportRuns(out.Report); !slices.Equal(got, allMainRuns) || out.Report.Partial {
		t.Errorf("new report runs = %v partial = %v", got, out.Report.Partial)
	}
	if !slices.Equal(runIDs(out.Report, "alpha"), runIDs(old, "alpha")) {
		t.Error("results of the unchanged test were not kept")
	}
	if slices.Equal(runIDs(out.Report, "beta"), runIDs(old, "beta")) {
		t.Error("the report still shows the dropped results")
	}
	again, err := f.check(t, id, suitesession.Selection{})
	if err != nil || len(again.Changed) != 0 {
		t.Errorf("Check after the restart = %+v, %v; want no changed test", again.Changed, err)
	}
}

func TestReopen_NotConfirmingDropsNothing(t *testing.T) {
	f := newFixture(t)
	id := f.savedAfter(t, 0)
	old := f.mustReport(t, id)
	saved, runs := f.saved(t, id), f.world.runCount()
	f.world.changeTest("main.suite.yaml", "beta")

	if _, err := f.check(t, id, suitesession.Selection{}); err != nil {
		t.Fatalf("Check: %v", err)
	}
	_, err := f.resume(t, id, suitesession.Selection{})

	var need *suitesession.ConfirmationError
	if !errors.As(err, &need) {
		t.Fatalf("Continue = %v, want a confirmation error", err)
	}
	assertUntouched(t, f, id, saved, runs)
	if !reflect.DeepEqual(f.mustReport(t, id), old) {
		t.Error("the report changed although nothing was confirmed")
	}
}

func TestReopen_UnchangedFinishedSuiteHasNothingToRun(t *testing.T) {
	f := newFixture(t)
	id := f.savedAfter(t, 0)
	saved, runs := f.saved(t, id), f.world.runCount()

	_, err := f.resume(t, id, suitesession.Selection{})

	if !errors.Is(err, suitesession.ErrNothingToRun) {
		t.Fatalf("Continue = %v, want ErrNothingToRun", err)
	}
	assertUntouched(t, f, id, saved, runs)
	if got := f.list(t); len(got) != 1 || got[0].Done != 4 || got[0].Planned != 4 {
		t.Errorf("list = %+v, want the finished suite kept", got)
	}
}

func TestReopen_IsRefusedWhenTheOrchestratorChanged(t *testing.T) {
	f := newFixture(t)
	id := f.savedAfter(t, 0)
	f.world.changeTest("main.suite.yaml", "beta")
	f.world.change(func() { f.world.orchestrator = "orchestrator-fp2" })
	saved, runs := f.saved(t, id), f.world.runCount()

	_, err := f.resume(t, id, suitesession.Selection{}, "beta")

	var refused *suitesession.RefusedError
	if !errors.As(err, &refused) {
		t.Fatalf("Continue = %v, want a refusal", err)
	}
	assertUntouched(t, f, id, saved, runs)
}

func TestContinue_RestartedTestUsesItsCurrentSettings(t *testing.T) {
	f := newFixture(t)
	id := f.savedAfter(t, 1)
	for _, name := range []string{"alpha", "beta"} {
		f.world.editTest("main.suite.yaml", name, func(d *testDef) { d.timeout = time.Hour })
	}
	f.world.changeTest("main.suite.yaml", "beta")
	before := f.world.runCount()

	f.finishSuite(t, id, "beta")

	for _, r := range f.world.allRuns()[before:] {
		want := time.Minute
		if r.key.TestName == "beta" {
			want = time.Hour
		}
		if *r.settings.Timeout != want {
			t.Errorf("timeout of %s/%d = %v, want %v", r.key.TestName, r.key.RunNumber, *r.settings.Timeout, want)
		}
	}
}
