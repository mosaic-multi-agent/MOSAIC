package suitesession_test

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"mosaic-agent-test/internal/preflight"
	"mosaic-agent-test/internal/savedsuite"
	"mosaic-agent-test/internal/suitecheck"
	"mosaic-agent-test/internal/suitesession"
)

func refusalKinds(refusals []suitecheck.Refusal) []suitecheck.RefusalKind {
	var out []suitecheck.RefusalKind
	for _, r := range refusals {
		out = append(out, r.Kind)
	}
	return out
}

// assertUntouched fails when the saved suite differs from before, a run has
// started since, or the suite was left in use.
func assertUntouched(t *testing.T, f *fixture, id string, before savedsuite.Suite, runs int) {
	t.Helper()
	if !reflect.DeepEqual(f.saved(t, id), before) {
		t.Error("the saved suite changed")
	}
	if f.world.runCount() != runs {
		t.Errorf("runs started: %v", f.world.runNames(runs))
	}
	for _, s := range f.list(t) {
		if s.ID == id && s.InUse {
			t.Error("the saved suite was left in use")
		}
	}
}

// assertRefused checks and continues the suite and expects exactly the kinds.
func assertRefused(t *testing.T, f *fixture, id string, sel suitesession.Selection, want ...suitecheck.RefusalKind) suitecheck.Refusal {
	t.Helper()
	before, runs := f.saved(t, id), f.world.runCount()

	check, err := f.check(t, id, sel)
	if err != nil {
		t.Fatalf("Check: %v", err)
	}
	if got := refusalKinds(check.Refusals); !slices.Equal(got, want) {
		t.Fatalf("Check refusals = %v, want %v", got, want)
	}
	q, err := f.resume(t, id, sel)
	var refused *suitesession.RefusedError
	if !errors.As(err, &refused) {
		t.Fatalf("Continue = %v, %v; want a refusal", q, err)
	}
	if got := refusalKinds(refused.Refusals); !slices.Equal(got, want) {
		t.Errorf("Continue refusals = %v, want %v", got, want)
	}
	if check.Refusals[0].Detail == "" {
		t.Error("the refusal names nothing")
	}
	assertUntouched(t, f, id, before, runs)
	return check.Refusals[0]
}

func TestContinue_RefusesWithTheReason(t *testing.T) {
	cases := []struct {
		name   string
		change func(*world)
		sel    suitesession.Selection
		want   []suitecheck.RefusalKind
	}{
		{name: "orchestrator changed",
			change: func(w *world) { w.orchestrator = "orchestrator-fp2" },
			want:   []suitecheck.RefusalKind{suitecheck.RefusalOrchestrator}},
		{name: "other model selected",
			sel:  suitesession.Selection{SubjectModel: "model-b"},
			want: []suitecheck.RefusalKind{suitecheck.RefusalModel}},
		{name: "other harness selected",
			sel:  suitesession.Selection{HarnessID: harnessB},
			want: []suitecheck.RefusalKind{suitecheck.RefusalHarness}},
		{name: "test added",
			change: func(w *world) {
				w.suites["main.suite.yaml"] = append(slices.Clone(w.suites["main.suite.yaml"]), newTestDef("delta", 2))
			},
			want: []suitecheck.RefusalKind{suitecheck.RefusalTestAdded}},
		{name: "test removed",
			change: func(w *world) { w.suites["main.suite.yaml"] = w.suites["main.suite.yaml"][:1] },
			want:   []suitecheck.RefusalKind{suitecheck.RefusalTestRemoved}},
		{name: "repetition count changed",
			change: func(w *world) {
				tests := slices.Clone(w.suites["main.suite.yaml"])
				tests[1].reps = 3
				w.suites["main.suite.yaml"] = tests
			},
			want: []suitecheck.RefusalKind{suitecheck.RefusalRepetitions}},
		{name: "several reasons at once",
			change: func(w *world) { w.orchestrator = "orchestrator-fp2" },
			sel:    suitesession.Selection{SubjectModel: "model-b"},
			want:   []suitecheck.RefusalKind{suitecheck.RefusalOrchestrator, suitecheck.RefusalModel}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := newFixture(t)
			id := f.savedAfter(t, 1)
			if c.change != nil {
				f.world.change(func() { c.change(f.world) })
			}

			assertRefused(t, f, id, c.sel, c.want...)
		})
	}
}

func TestContinue_RefusesASuiteThatCannotRunNow(t *testing.T) {
	cases := []struct {
		name    string
		change  func(*world)
		message string
	}{
		{"files cannot be validated", func(w *world) { w.invalid = "definition is broken" }, "definition is broken"},
		{"harness no longer available", func(w *world) { w.harnesses[harnessA] = false }, harnessA},
		{"harness unknown to the factory", func(w *world) { w.factoryErr = errors.New("no such harness") }, "no such harness"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := newFixture(t)
			id := f.savedAfter(t, 1)
			f.world.change(func() { c.change(f.world) })
			before, runs := f.saved(t, id), f.world.runCount()

			check, err := f.check(t, id, suitesession.Selection{})
			if err != nil {
				t.Fatalf("Check: %v", err)
			}
			i := slices.IndexFunc(check.Refusals, func(r suitecheck.Refusal) bool { return r.Kind == suitecheck.RefusalNotRunnable })
			if i < 0 || !strings.Contains(check.Refusals[i].Detail, c.message) {
				t.Errorf("refusals = %+v, want not_runnable with %q", check.Refusals, c.message)
			}
			_, err = f.resume(t, id, suitesession.Selection{})
			var refused *suitesession.RefusedError
			if !errors.As(err, &refused) {
				t.Errorf("Continue error = %v, want a refusal", err)
			}
			assertUntouched(t, f, id, before, runs)
		})
	}
}

// A suite that cannot run now is still refused for every other reason that can
// be determined.
func TestContinue_NamesOtherReasonsOfASuiteThatCannotRunNow(t *testing.T) {
	cases := []struct {
		name   string
		change func(*world)
		sel    suitesession.Selection
		other  suitecheck.RefusalKind
	}{
		{name: "other model selected",
			change: func(w *world) { w.invalid = "definition is broken" },
			sel:    suitesession.Selection{SubjectModel: "model-b"},
			other:  suitecheck.RefusalModel},
		{name: "other harness selected",
			change: func(w *world) { w.invalid = "definition is broken" },
			sel:    suitesession.Selection{HarnessID: harnessB},
			other:  suitecheck.RefusalHarness},
		{name: "test removed",
			change: func(w *world) {
				w.suites["main.suite.yaml"] = w.suites["main.suite.yaml"][:1]
				w.partialInvalid = "definition is broken"
			},
			other: suitecheck.RefusalTestRemoved},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := newFixture(t)
			id := f.savedAfter(t, 1)
			f.world.change(func() { c.change(f.world) })
			before, runs := f.saved(t, id), f.world.runCount()

			check, err := f.check(t, id, c.sel)
			if err != nil {
				t.Fatalf("Check: %v", err)
			}
			assertContainsKinds(t, check.Refusals, c.other, suitecheck.RefusalNotRunnable)
			_, err = f.resume(t, id, c.sel)
			var refused *suitesession.RefusedError
			if !errors.As(err, &refused) {
				t.Fatalf("Continue error = %v, want a refusal", err)
			}
			assertContainsKinds(t, refused.Refusals, c.other, suitecheck.RefusalNotRunnable)
			assertUntouched(t, f, id, before, runs)
		})
	}
}

func assertContainsKinds(t *testing.T, refusals []suitecheck.Refusal, want ...suitecheck.RefusalKind) {
	t.Helper()
	got := refusalKinds(refusals)
	for _, k := range want {
		if !slices.Contains(got, k) {
			t.Errorf("refusals = %v, want them to include %s", got, k)
		}
	}
}

func TestContinue_AcceptsTheSavedHarnessAndModelSelectedExplicitly(t *testing.T) {
	f := newFixture(t)
	id := f.savedAfter(t, 1)
	sel := suitesession.Selection{HarnessID: harnessA, SubjectModel: modelA}

	check, err := f.check(t, id, sel)

	if err != nil || len(check.Refusals) != 0 {
		t.Fatalf("Check = %+v, %v; want no refusal", check.Refusals, err)
	}
	if _, err := f.resume(t, id, sel); err != nil {
		t.Errorf("Continue: %v", err)
	}
}

func TestContinue_SelectedTestsIgnoreTestsAddedToTheSuiteFile(t *testing.T) {
	f := newFixture(t)
	id := f.savedAfter(t, 1, withOverrides(preflight.Overrides{TestIDs: []string{"alpha"}}))
	f.world.change(func() {
		f.world.suites["main.suite.yaml"] = append(slices.Clone(f.world.suites["main.suite.yaml"]), newTestDef("delta", 2))
	})
	before := f.world.runCount()

	f.finishSuite(t, id)

	if got := f.world.runNames(before); !slices.Equal(got, []string{"alpha/2"}) {
		t.Errorf("continued runs = %v, want only alpha/2", got)
	}
}

func TestContinue_ReportsARemovedSelectedTest(t *testing.T) {
	f := newFixture(t)
	id := f.savedAfter(t, 1, withOverrides(preflight.Overrides{TestIDs: []string{"alpha"}}))
	f.world.change(func() { f.world.suites["main.suite.yaml"] = []testDef{newTestDef("beta", 2)} })

	assertRefused(t, f, id, suitesession.Selection{}, suitecheck.RefusalTestRemoved)
}

func TestContinue_ChangedTestsNeedConfirmationForEveryOne(t *testing.T) {
	f := newFixture(t)
	id := f.savedAfter(t, 3)
	f.world.changeTest("main.suite.yaml", "alpha")
	f.world.changeTest("main.suite.yaml", "beta")
	before, runs := f.saved(t, id), f.world.runCount()
	want := []suitecheck.ChangedTest{{ID: "alpha", Finished: 2}, {ID: "beta", Finished: 1}}

	check, err := f.check(t, id, suitesession.Selection{})
	if err != nil {
		t.Fatalf("Check: %v", err)
	}
	if len(check.Refusals) != 0 || !slices.Equal(check.Changed, want) || check.Remaining != 4 {
		t.Errorf("check = %+v remaining %d, want both tests changed and 4 to run", check.Outcome, check.Remaining)
	}
	if check.Summary.ID != id || check.Summary.Done != 3 {
		t.Errorf("summary = %+v", check.Summary)
	}
	for _, confirmed := range [][]string{nil, {"alpha"}} {
		_, err := f.resume(t, id, suitesession.Selection{}, confirmed...)
		var need *suitesession.ConfirmationError
		if !errors.As(err, &need) || !slices.Equal(need.Changed, want) {
			t.Errorf("Continue(%v) = %v, want a confirmation error naming both tests", confirmed, err)
		}
	}
	assertUntouched(t, f, id, before, runs)

	f.finishSuite(t, id, "alpha", "beta", "unrelated")
}

func TestContinue_FailsWhenAFingerprintCannotBeComputed(t *testing.T) {
	f := newFixture(t)
	id := f.savedAfter(t, 1)
	before, runs := f.saved(t, id), f.world.runCount()
	f.world.change(func() { f.world.testPrintErr = "beta" })

	if _, err := f.check(t, id, suitesession.Selection{}); err == nil {
		t.Error("Check succeeded")
	}
	_, err := f.resume(t, id, suitesession.Selection{})
	var refused *suitesession.RefusedError
	var need *suitesession.ConfirmationError
	if err == nil || errors.As(err, &refused) || errors.As(err, &need) || errors.Is(err, suitesession.ErrNothingToRun) {
		t.Errorf("Continue error = %v, want the fingerprint failure", err)
	}
	assertUntouched(t, f, id, before, runs)
}

// actionErrors returns the error of every action on the saved suite id.
func actionErrors(t *testing.T, f *fixture, id string) map[string]error {
	t.Helper()
	_, checkErr := f.check(t, id, suitesession.Selection{})
	_, continueErr := f.resume(t, id, suitesession.Selection{})
	_, reportErr := f.report(t, id)
	return map[string]error{"Check": checkErr, "Continue": continueErr, "Report": reportErr}
}

func TestSessions_UnknownSavedSuite(t *testing.T) {
	f := newFixture(t)
	errs := actionErrors(t, f, "no-such-suite")
	errs["Delete"] = f.delete(t, "no-such-suite")

	for action, err := range errs {
		if !errors.Is(err, savedsuite.ErrNotFound) {
			t.Errorf("%s = %v, want ErrNotFound", action, err)
		}
	}
}

func TestSessions_SavedSuiteUsedByARunningSession(t *testing.T) {
	f := newFixture(t)
	q := f.start(t, f.newSuite(t, "main.suite.yaml"))
	id := f.suites(t, q)[0].SavedSuiteID

	_, checkErr := f.check(t, id, suitesession.Selection{})
	_, continueErr := f.resume(t, id, suitesession.Selection{})
	deleteErr := f.delete(t, id)

	for action, err := range map[string]error{"Check": checkErr, "Continue": continueErr, "Delete": deleteErr} {
		if !errors.Is(err, savedsuite.ErrInUse) {
			t.Errorf("%s = %v, want ErrInUse", action, err)
		}
	}
}

func TestSessions_DamagedSavedSuite(t *testing.T) {
	f := newFixture(t)
	id := f.savedAfter(t, 1)
	entries, err := os.ReadDir(filepath.Join(f.root, id))
	if err != nil {
		t.Fatalf("reading the saved suite folder: %v", err)
	}
	for _, e := range entries {
		if !e.IsDir() {
			if err := os.WriteFile(filepath.Join(f.root, id, e.Name()), []byte("{garbage"), 0o644); err != nil {
				t.Fatalf("damaging %s: %v", e.Name(), err)
			}
		}
	}

	for action, err := range actionErrors(t, f, id) {
		if !errors.Is(err, savedsuite.ErrDamaged) {
			t.Errorf("%s = %v, want ErrDamaged", action, err)
		}
	}
	list := f.list(t)
	if len(list) != 1 || list[0].Problem == "" {
		t.Errorf("list = %+v, want the damaged suite with its problem", list)
	}
	if err := f.delete(t, id); err != nil || len(f.list(t)) != 0 {
		t.Errorf("Delete = %v, want the damaged suite removed", err)
	}
}
