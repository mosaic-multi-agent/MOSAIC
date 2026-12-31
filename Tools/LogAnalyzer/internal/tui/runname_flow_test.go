package tui

// runname_flow_test.go verifies that the model hands a run's display name to the
// export prompts, and that opening, comparing and exporting act on the run ID
// also when two runs share a name.

import (
	"strings"
	"testing"

	"mosaic-log-analyzer/internal/domain"
	"mosaic-log-analyzer/internal/tui/screens"
)

const sharedName = "nightly rehearsal"

// newNamedExportModel is a model loaded from a digest whose two runs carry the
// same display name.
func newNamedExportModel(t *testing.T) Model {
	t.Helper()
	store := newTestDigestStore(false)
	for i := range store.digest.Aggregate.Runs {
		store.digest.Aggregate.Runs[i].DisplayName = sharedName
	}
	return newExportModel(t, store)
}

func assertViewContains(t *testing.T, m Model, wants ...string) {
	t.Helper()
	view := m.View()
	for _, want := range wants {
		if !strings.Contains(view, want) {
			t.Errorf("view missing %q; got:\n%s", want, view)
		}
	}
}

func TestRunName_ExportFromRunsListShowsNameAndPrefillsRunID(t *testing.T) {
	m := press(press(newNamedExportModel(t), "j"), "e")

	requireExportScreen(t, m)
	assertViewContains(t, m, sharedName, exportRunB+".digest.json")
}

func TestRunName_ExportFromAPerRunViewShowsNameAndPrefillsRunID(t *testing.T) {
	m := press(openRunDetailOfSecondRun(newNamedExportModel(t)), "e")

	requireExportScreen(t, m)
	assertViewContains(t, m, sharedName, exportRunB+".digest.json")
}

func TestRunName_FindingsExportShowsNameAndPrefillsRunID(t *testing.T) {
	for name, id := range perRunScreens() {
		t.Run(name, func(t *testing.T) {
			m := newFindingsFlowModel(t, newTestDigestStore(false), &tuiFakeFindingsWriter{})
			m.report.Runs[1].DisplayName = sharedName

			m = press(inRunWithOverlay(t, m, id), "e")

			requireExportScreen(t, m)
			assertViewContains(t, m, sharedName, "findings-"+exportRunB+".json")
		})
	}
}

// twinReport has two runs that share a name and differ in cost.
func twinReport() domain.Report {
	a, b := navViewsRun(runA, 700), navViewsRun(runB, 300)
	a.DisplayName, b.DisplayName = sharedName, sharedName
	return navViewsReport(a, b)
}

func TestRunName_OpeningARunOfASharedNameOpensThatRun(t *testing.T) {
	m := send(onRunsList(twinReport()), "down", "enter")

	assertOn(t, m, screens.ScreenRunDetail)
	view := m.View()
	header := strings.SplitN(view, "\n", 2)[0]
	if !strings.Contains(header, sharedName) || !strings.Contains(header, runB) || strings.Contains(header, runA) {
		t.Errorf("header must show %q and only run %s: %q", sharedName, runB, header)
	}
}

func TestRunName_ComparingTwoRunsOfASharedNameComparesBoth(t *testing.T) {
	m := send(markBoth(onRunsList(twinReport())), screens.KeyCompare)

	assertOn(t, m, screens.ScreenCompare)
	assertViewContains(t, m, "A "+sharedName, "B "+sharedName, "$7.00", "$3.00")
}
