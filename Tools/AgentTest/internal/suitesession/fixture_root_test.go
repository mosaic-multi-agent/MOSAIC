package suitesession_test

// Fingerprints and runs of a suite use the fixture root saved with it.

import (
	"path/filepath"
	"slices"
	"testing"

	"mosaic-agent-test/internal/suitesession"
)

// printRootsFrom returns the fixture roots test fingerprints were asked for,
// from call index from on.
func (w *world) printRootsFrom(from int) []string {
	w.mu.Lock()
	defer w.mu.Unlock()
	return slices.Clone(w.printRoots[from:])
}

func assertAllRoots(t *testing.T, got []string, want string) {
	t.Helper()
	if len(got) == 0 {
		t.Fatal("no test fingerprint was computed")
	}
	for _, root := range got {
		if root != want {
			t.Errorf("fingerprint computed with fixture root %q, want %q", root, want)
		}
	}
}

func withFixtureRoot(root string) func(*suitesession.NewSuite) {
	return func(ns *suitesession.NewSuite) { ns.Input.FixtureRoot = root }
}

func TestFixtureRoot_StartFingerprintsWithTheRootItSaves(t *testing.T) {
	f := newFixture(t)
	ns := f.newSuite(t, "main.suite.yaml", withFixtureRoot("shared-relative"))

	q := f.start(t, ns)

	want, err := filepath.Abs("shared-relative")
	if err != nil {
		t.Fatal(err)
	}
	header := f.saved(t, f.suites(t, q)[0].SavedSuiteID).Header
	if header.Inputs.FixtureRoot != want {
		t.Errorf("saved fixture root = %q, want %q", header.Inputs.FixtureRoot, want)
	}
	assertAllRoots(t, f.world.printRootsFrom(0), want)
}

func TestFixtureRoot_CheckFingerprintsWithTheSavedRoot(t *testing.T) {
	f := newFixture(t)
	root := filepath.Join(f.dir, "own-fixtures")
	id := f.savedAfter(t, 1, withFixtureRoot(root))
	before := len(f.world.printRootsFrom(0))

	if _, err := f.check(t, id, suitesession.Selection{}); err != nil {
		t.Fatalf("Check: %v", err)
	}

	assertAllRoots(t, f.world.printRootsFrom(before), root)
}

func TestFixtureRoot_ContinueAndRestartUseTheSavedRoot(t *testing.T) {
	f := newFixture(t)
	root := filepath.Join(f.dir, "own-fixtures")
	id := f.savedAfter(t, 0, withFixtureRoot(root))
	f.world.changeTest("main.suite.yaml", "beta")
	printsBefore, runsBefore := len(f.world.printRootsFrom(0)), f.world.runCount()

	f.finishSuite(t, id, "beta")

	assertAllRoots(t, f.world.printRootsFrom(printsBefore), root)
	runs := f.world.allRuns()[runsBefore:]
	if len(runs) == 0 {
		t.Fatal("the restarted test did not run")
	}
	for _, r := range runs {
		if r.config.FixtureRoot != root {
			t.Errorf("run of %s bound to fixture root %q, want %q", r.key.TestName, r.config.FixtureRoot, root)
		}
	}
}

func TestFixtureRoot_AnEmptyRootIsSavedAndUsedAsNone(t *testing.T) {
	f := newFixture(t)

	id := f.savedAfter(t, 1, withFixtureRoot(""))
	f.finishSuite(t, id)

	if got := f.saved(t, id).Header.Inputs.FixtureRoot; got != "" {
		t.Errorf("saved fixture root = %q, want none", got)
	}
	assertAllRoots(t, f.world.printRootsFrom(0), "")
	for _, r := range f.world.allRuns() {
		if r.config.FixtureRoot != "" {
			t.Errorf("run of %s bound to fixture root %q, want none", r.key.TestName, r.config.FixtureRoot)
		}
	}
}
