package tui

// navigation_export_name_test.go verifies entering a run's display name in the
// export: the new name is shown and used from then on, every outcome that writes
// nothing keeps the old one, and a digest with several runs is updated.

import (
	"errors"
	"regexp"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"mosaic-log-analyzer/internal/app"
	"mosaic-log-analyzer/internal/domain"
	"mosaic-log-analyzer/internal/tui/screens"
)

const (
	oldName = "old name"
	newName = "fresh label"
)

// namedStore is a store whose second run carries oldName.
func namedStore() *tuiFakeDigestStore {
	store := newTestDigestStore(false)
	store.digest.Aggregate.Runs[1].DisplayName = oldName
	return store
}

// onSecondRun is the runs list with exportRunB highlighted.
func onSecondRun(t *testing.T, store *tuiFakeDigestStore) Model {
	t.Helper()
	m := press(newExportModel(t, store), "j")
	if got := m.runsScreen.SelectedRunID(); got != exportRunB {
		t.Fatalf("setup: highlighted run = %q, want %q", got, exportRunB)
	}
	return m
}

// enterName moves to the name entry of the open export prompt and replaces its
// content of length n with name.
func enterName(m Model, n int, name string) Model {
	m = pressType(m, tea.KeyTab)
	for i := 0; i < n; i++ {
		m = pressType(m, tea.KeyBackspace)
	}
	if name != "" {
		m = press(m, name)
	}
	return m
}

// renameSecondRun exports exportRunB from the current screen under name.
func renameSecondRun(t *testing.T, m Model, name string) Model {
	t.Helper()
	m = press(m, "e")
	requireExportScreen(t, m)
	return submitExport(t, enterName(m, len(oldName), name))
}

func lastWrittenName(t *testing.T, store *tuiFakeDigestStore, runID string) string {
	t.Helper()
	if len(store.writes) == 0 {
		t.Fatal("nothing was written")
	}
	for _, r := range store.writes[len(store.writes)-1].d.Aggregate.Runs {
		if r.Run.ID == runID {
			return r.DisplayName
		}
	}
	t.Fatalf("run %s is not in the written digest", runID)
	return ""
}

func assertShows(t *testing.T, m Model, want, gone string) {
	t.Helper()
	view := m.View()
	if !strings.Contains(view, want) || strings.Contains(view, gone) {
		t.Errorf("view must show %q and not %q; got:\n%s", want, gone, view)
	}
}

func nameHeader(m Model) string { return strings.SplitN(m.View(), "\n", 2)[0] }

func assertHeaderShows(t *testing.T, m Model, want, gone string) {
	t.Helper()
	header := nameHeader(m)
	if !strings.Contains(header, want) || strings.Contains(header, gone) {
		t.Errorf("header must show %q and not %q: %q", want, gone, header)
	}
}

func TestExportName_FromTheRunsList_TheNewNameIsWrittenAndShown(t *testing.T) {
	store := namedStore()

	m := renameSecondRun(t, onSecondRun(t, store), newName)

	if got := lastWrittenName(t, store, exportRunB); got != newName {
		t.Errorf("written name = %q, want %q", got, newName)
	}
	assertOnScreen(t, m, screenRuns)
	assertShows(t, m, newName, oldName)
	if got := m.runsScreen.SelectedRunID(); got != exportRunB {
		t.Errorf("highlighted run = %q, want %q", got, exportRunB)
	}
}

func TestExportName_Unchanged_WritesAndKeepsTheCurrentName(t *testing.T) {
	store := namedStore()
	m := press(onSecondRun(t, store), "e")
	m = enterName(m, 0, "")

	m = submitExport(t, m)

	if got := lastWrittenName(t, store, exportRunB); got != oldName {
		t.Errorf("written name = %q, want %q", got, oldName)
	}
	assertShows(t, m, oldName, newName)
}

func TestExportName_Emptied_RemovesTheNameAndShowsTheID(t *testing.T) {
	store := namedStore()

	m := renameSecondRun(t, onSecondRun(t, store), "")

	if got := lastWrittenName(t, store, exportRunB); got != "" {
		t.Errorf("written name = %q, want none", got)
	}
	assertShows(t, m, exportRunB, oldName)
}

func TestExportName_OnlyASingleRunDigestExportAsksForAName(t *testing.T) {
	cases := map[string]func(t *testing.T) Model{
		"all runs": func(t *testing.T) Model { return press(onSecondRun(t, namedStore()), "E") },
		"findings": func(t *testing.T) Model {
			m := newFindingsFlowModel(t, namedStore(), &tuiFakeFindingsWriter{})
			return press(inRunWithOverlay(t, m, screens.ScreenRunDetail), "e")
		},
	}
	for title, open := range cases {
		t.Run(title, func(t *testing.T) {
			m := open(t)
			requireExportScreen(t, m)

			m = press(pressType(m, tea.KeyTab), "zzz")

			if name, changed := m.export.screen.DisplayName(); changed {
				t.Errorf("no name must be asked for, got %q", name)
			}
		})
	}
}

func TestExportName_FromAPerRunView_ShowsTheNewNameOnThatViewAndTheList(t *testing.T) {
	for title, id := range perRunScreens() {
		t.Run(title, func(t *testing.T) {
			m := newExportModel(t, namedStore()).openRunView(exportRunB, id)

			m = renameSecondRun(t, m, newName)

			assertOn(t, m, id)
			assertHeaderShows(t, m, newName, oldName)
			m = pressType(m, tea.KeyEsc)
			assertOnScreen(t, m, screenRuns)
			assertShows(t, m, newName, oldName)
		})
	}
}

func TestExportName_FromTheSessionScreen_AlsoRenamesTheViewItWasOpenedFrom(t *testing.T) {
	m := newExportModel(t, namedStore()).openRunView(exportRunB, screens.ScreenRunDetail)
	m = pressType(m, tea.KeyEnter)
	assertOn(t, m, screens.ScreenSession)

	m = renameSecondRun(t, m, newName)

	assertOn(t, m, screens.ScreenSession)
	assertHeaderShows(t, m, newName, oldName)
	m = pressType(m, tea.KeyEsc)
	assertOn(t, m, screens.ScreenRunDetail)
	assertHeaderShows(t, m, newName, oldName)
}

func TestExportName_TheSortAndComparisonMarksOfTheListAreKept(t *testing.T) {
	m := onSecondRun(t, namedStore())
	m = press(m, screens.KeyMarkRun)
	m = press(press(m, "k"), screens.KeyMarkRun)
	m = press(m, "j")
	for i := 0; i < 3; i++ {
		m = press(m, screens.KeySort) // by name
	}
	if got := m.runsScreen.SelectedRunID(); got != exportRunB {
		t.Fatalf("setup: highlighted run = %q, want %q", got, exportRunB)
	}

	// The new name sorts before the other run's ID, so the renamed row moves.
	m = renameSecondRun(t, m, "0 renamed")

	if got := m.runsScreen.SelectedRunID(); got != exportRunB {
		t.Errorf("highlighted run = %q, want %q", got, exportRunB)
	}
	view := m.View()
	if renamed, other := strings.Index(view, "0 renamed"), strings.Index(view, exportRunA); renamed < 0 || other < renamed {
		t.Errorf("the list must stay sorted by name, the renamed run first; got:\n%s", view)
	}
	m = press(m, screens.KeyCompare)
	assertOn(t, m, screens.ScreenCompare)
}

func TestExportName_IsKeptAfterRepricing(t *testing.T) {
	m := renameSecondRun(t, onSecondRun(t, namedStore()), newName)

	updated, _ := m.Update(pricingEditDoneMsg{result: app.PricingEditResult{Report: m.session.Reprice()}})

	assertShows(t, asModel(updated), newName, oldName)
}

func TestExportName_IsUsedByAFollowingExportOfAllRuns(t *testing.T) {
	store := namedStore()
	m := renameSecondRun(t, onSecondRun(t, store), newName)

	m = submitExport(t, press(m, "E"))

	if len(store.writes) != 2 {
		t.Fatalf("writes = %d, want 2", len(store.writes))
	}
	if got := lastWrittenName(t, store, exportRunB); got != newName {
		t.Errorf("name written by the export of all runs = %q, want %q", got, newName)
	}
}

// reload analyses the scripted source again, as after choosing a new source.
func reload(t *testing.T, m Model) Model {
	t.Helper()
	m.analysisPath = exportSource
	return runCmd(t, m, m.buildAnalysisCmd())
}

func TestExportName_StillAppliesAfterAnotherSourceIsLoaded(t *testing.T) {
	m := renameSecondRun(t, onSecondRun(t, namedStore()), newName)

	m = reload(t, m)

	assertOnScreen(t, m, screenRuns)
	assertShows(t, m, newName, oldName)
}

func TestExportName_IsKeptAcrossASourceWithoutData(t *testing.T) {
	m := renameSecondRun(t, onSecondRun(t, namedStore()), newName)
	updated, _ := m.Update(analysisDoneMsg{result: app.Result{Outcome: app.OutcomeNoData}})

	m = reload(t, asModel(updated))

	assertShows(t, m, newName, oldName)
}

func TestExportName_ARemovalStillAppliesAfterAnotherSourceIsLoaded(t *testing.T) {
	m := renameSecondRun(t, onSecondRun(t, namedStore()), "")

	m = reload(t, m)

	assertShows(t, m, exportRunB, oldName)
}

func TestExportName_AnExportThatWritesNothingKeepsTheOldName(t *testing.T) {
	cases := []struct {
		title   string
		prepare func(*tuiFakeDigestStore)
		finish  func(t *testing.T, m Model) Model
	}{
		{"cancel", func(*tuiFakeDigestStore) {},
			func(_ *testing.T, m Model) Model { return pressType(m, tea.KeyEsc) }},
		{"declined overwrite", func(s *tuiFakeDigestStore) { s.allExist = true },
			func(t *testing.T, m Model) Model { return press(submitExport(t, m), "n") }},
		{"failed write", func(s *tuiFakeDigestStore) { s.writeErr = errors.New("disk is full") }, submitExport},
	}
	for _, c := range cases {
		t.Run(c.title, func(t *testing.T) {
			store := namedStore()
			c.prepare(store)
			m := press(onSecondRun(t, store), "e")

			m = c.finish(t, enterName(m, len(oldName), newName))

			assertOnScreen(t, m, screenRuns)
			assertShows(t, m, oldName, newName)
			assertShows(t, reload(t, m), oldName, newName)
		})
	}
}

func TestExportName_ConfirmingTheOverwriteWritesAndShowsTheEnteredName(t *testing.T) {
	store := namedStore()
	store.allExist = true
	m := press(onSecondRun(t, store), "e")
	m = submitExport(t, enterName(m, len(oldName), newName))

	updated, cmd := pressKey(m, "y")
	m = runCmd(t, asModel(updated), cmd)

	if got := lastWrittenName(t, store, exportRunB); got != newName {
		t.Errorf("written name = %q, want %q", got, newName)
	}
	assertShows(t, m, newName, oldName)
}

// severalRunsTarget puts a digest holding the exported run and three others at
// the path pre-filled for exportRunB.
func severalRunsTarget(store *tuiFakeDigestStore) {
	runs := []domain.RunAggregate{
		exportTestRun(exportRunA), exportTestRun(exportRunB),
		exportTestRun("20260105T000000Z-eeee"), exportTestRun("20260106T000000Z-ffff"),
	}
	store.targets = map[string]domain.Digest{
		exportRunB + ".digest.json": {
			Header:    domain.DigestHeader{Version: "1.0.0"},
			Aggregate: domain.Aggregate{Runs: runs},
		},
	}
}

func TestExportName_ADigestWithSeveralRunsIsAskedAsAnUpdate(t *testing.T) {
	store := namedStore()
	store.allExist = true
	severalRunsTarget(store)
	m := press(onSecondRun(t, store), "e")

	m = submitExport(t, enterName(m, len(oldName), newName))

	requireExportScreen(t, m)
	view := m.View()
	if !strings.Contains(strings.ToLower(view), "update") || !regexp.MustCompile(`\b3\b`).MatchString(view) {
		t.Errorf("the question must say the run is updated and 3 other runs stay; got:\n%s", view)
	}
	if len(store.writes) != 0 {
		t.Fatalf("nothing may be written before confirmation; writes = %d", len(store.writes))
	}

	updated, cmd := pressKey(m, "y")
	m = runCmd(t, asModel(updated), cmd)

	if ids := runIDsOf(store.writes[0].d); len(ids) != 4 {
		t.Errorf("written runs = %v, want all 4", ids)
	}
	if got := lastWrittenName(t, store, exportRunB); got != newName {
		t.Errorf("written name = %q, want %q", got, newName)
	}
	assertShows(t, m, newName, oldName)
}

func TestExportName_DecliningTheUpdateKeepsTheOldName(t *testing.T) {
	store := namedStore()
	store.allExist = true
	severalRunsTarget(store)
	m := press(onSecondRun(t, store), "e")
	m = submitExport(t, enterName(m, len(oldName), newName))

	m = press(m, "n")

	if len(store.writes) != 0 {
		t.Errorf("declined update wrote %d file(s)", len(store.writes))
	}
	assertShows(t, m, oldName, newName)
}
