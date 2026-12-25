package main

// A saved suite is pre-flighted and compared with the fixture root saved with
// it, whatever fixture root the present process was wired with.

import (
	"context"
	"testing"

	"mosaic-agent-test/internal/preflight"
	"mosaic-agent-test/internal/suitesession"
)

// seedingSave is a suite saved with its own fixture root.
type seedingSave struct {
	savedFolder string
	fixtureRoot string
	id          string
}

// newTestSeedingSave saves a seeding suite, without running it, from a process
// wired with another fixture root.
func newTestSeedingSave(t *testing.T) seedingSave {
	t.Helper()
	s := seedingSave{savedFolder: t.TempDir(), fixtureRoot: t.TempDir()}
	d := newTestRunnableDeps(t, s.savedFolder, writeStandinCostTool(t), MockDeployTool)
	writeSeedFixture(t, s.fixtureRoot, "of the saved root")
	catalogFolder := writeSubjectCatalogue(t)
	in := newTestRunnableInput(t, d)
	in.SuitePath = writeSeedingSuite(t)
	in.FixtureRoot = s.fixtureRoot
	in.Overrides.CatalogFolder = &catalogFolder
	plan, diagnostics, err := d.Sessions.Preflight(in)
	if err != nil || diagnostics.HasErrors() {
		t.Fatalf("Preflight: %v, %+v", err, diagnostics.Diagnostics)
	}
	queue, err := d.Sessions.Start(context.Background(), []suitesession.NewSuite{{
		Input: in, Plan: plan, WorkspaceRoot: t.TempDir(),
	}})
	if err != nil {
		t.Fatalf("Start: %v", err)
	}
	s.id = queue.Suites()[0].SavedSuiteID
	if err := queue.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	return s
}

// checkFromAnotherProcess checks the saved suite with a wiring whose own
// fixture root holds a file of the same name with other content.
func (s seedingSave) checkFromAnotherProcess(t *testing.T) suitesession.Check {
	t.Helper()
	d := newTestRunnableDeps(t, s.savedFolder, writeStandinCostTool(t), MockDeployTool)
	writeSeedFixture(t, d.FixtureRoot, "of another wired root")
	check, err := d.Sessions.Check(context.Background(), s.id, suitesession.Selection{})
	if err != nil {
		t.Fatalf("Check: %v", err)
	}
	return check
}

func TestSessionsCheck_UsesTheSavedFixtureRootForFingerprints(t *testing.T) {
	s := newTestSeedingSave(t)

	check := s.checkFromAnotherProcess(t)

	if len(check.Refusals) != 0 || len(check.Changed) != 0 {
		t.Errorf("refusals %+v, changed %+v; want none for unchanged files", check.Refusals, check.Changed)
	}
}

func TestSessionsCheck_ReportsAChangeInTheSavedFixtureRoot(t *testing.T) {
	s := newTestSeedingSave(t)
	writeSeedFixture(t, s.fixtureRoot, "of the saved root, edited")

	check := s.checkFromAnotherProcess(t)

	if len(check.Refusals) != 0 || len(check.Changed) != 1 || check.Changed[0].ID != "greet" {
		t.Errorf("refusals %+v, changed %+v; want only greet changed", check.Refusals, check.Changed)
	}
}

func TestSessionsPreflight_AnEmptyFixtureRootMeansNoSharedRoot(t *testing.T) {
	d := newTestRunnableDeps(t, t.TempDir(), writeStandinCostTool(t), MockDeployTool)
	writeSeedFixture(t, d.FixtureRoot, "of the wired root")
	catalogFolder := writeSubjectCatalogue(t)
	in := preflight.Input{
		SuitePath:     writeSeedingSuite(t),
		HarnessID:     d.HarnessID,
		CatalogFolder: catalogFolder,
		Overrides:     newTestRunnableInput(t, d).Overrides,
	}

	_, diagnostics, err := d.Sessions.Preflight(in)

	if err != nil {
		t.Fatalf("Preflight: %v", err)
	}
	if !diagnostics.HasErrors() {
		t.Error("a fixture found only in the wired root was resolved for a suite without a fixture root")
	}
}
