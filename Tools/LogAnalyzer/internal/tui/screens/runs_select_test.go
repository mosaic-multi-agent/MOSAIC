package screens_test

// Selecting runs on the runs list: select, unselect and clear, the visible mark
// and the count, and how the selection behaves beside sorting, comparison marks
// and a replaced report. The default sort lists runIDOne, runIDFour and
// runIDTwo (cost descending) as the first three rows.

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
	"testing"
	"unicode"

	"mosaic-log-analyzer/internal/domain"
	"mosaic-log-analyzer/internal/tui/screens"
)

var selectedCountRE = regexp.MustCompile(`\b(\d+) selected\b`)

// allListedIDs are the five runs in the order of runsReport.
func allListedIDs() []string { return []string{runIDLong, runIDThree, runIDTwo, runIDFour, runIDOne} }

func assertSelection(t *testing.T, s *screens.RunsScreen, want ...string) {
	t.Helper()
	if got := s.SelectionIDs(); !slices.Equal(got, want) {
		t.Errorf("selected runs = %v, want %v", got, want)
	}
}

// assertStatedCount checks the "N selected" statement; 0 means there is none.
func assertStatedCount(t *testing.T, view string, want int) {
	t.Helper()
	m := selectedCountRE.FindStringSubmatch(stripStyling(view))
	switch {
	case want == 0 && m != nil:
		t.Errorf("no selection, but the view states %q\n%s", m[0], view)
	case want > 0 && (m == nil || m[1] != fmt.Sprint(want)):
		t.Errorf("view must state %d selected, got %v\n%s", want, m, view)
	}
}

// assertMarkedRow compares two screens with the same number of selected runs and
// the same cursor, one with the run selected and one with another run selected:
// only the selection mark can make the run's row differ.
func assertMarkedRow(t *testing.T, with, without *screens.RunsScreen, id string, width int) {
	t.Helper()
	a := rowFor(t, stripStyling(with.View(width, tallH)), id)
	b := rowFor(t, stripStyling(without.View(width, tallH)), id)
	if a == b {
		t.Errorf("a selected run must be visibly marked without colour, row is %q either way", a)
	}
}

func TestRunsSelect_NothingIsSelectedInitially(t *testing.T) {
	colourOff(t)
	s := newRuns(tableW, tallH)

	assertSelection(t, s)
	assertStatedCount(t, s.View(tableW, tallH), 0)
}

func TestRunsSelect_SelectKeyTogglesTheHighlightedRun(t *testing.T) {
	colourOff(t)
	s := newRuns(tableW, tallH)

	press(s, screens.KeySelectRun)
	assertSelection(t, s, runIDOne)
	assertStatedCount(t, s.View(tableW, tallH), 1)

	press(s, screens.KeySelectRun)
	assertSelection(t, s)
	assertStatedCount(t, s.View(tableW, tallH), 0)
}

func TestRunsSelect_EveryRunCanBeSelectedAndOneUnselectedAgain(t *testing.T) {
	colourOff(t)
	s := newRuns(tableW, tallH)

	for range allListedIDs() {
		press(s, screens.KeySelectRun, "down")
	}
	assertSelection(t, s, allListedIDs()...)
	assertStatedCount(t, s.View(tableW, tallH), 5)

	press(s, "up", "up", "up", "up", screens.KeySelectRun) // the first row
	assertSelection(t, s, runIDLong, runIDThree, runIDTwo, runIDFour)
	assertStatedCount(t, s.View(tableW, tallH), 4)
}

func TestRunsSelect_ClearKeyUnselectsAllAndKeepsTheComparisonMarks(t *testing.T) {
	colourOff(t)
	s := newRuns(tableW, tallH)
	press(s, screens.KeyMarkRun, screens.KeySelectRun, "down", screens.KeySelectRun)
	assertStatedCount(t, s.View(tableW, tallH), 2)

	press(s, screens.KeyClearSelection)

	assertSelection(t, s)
	assertStatedCount(t, s.View(tableW, tallH), 0)
	assertMarks(t, s, runIDOne, true, false)
}

func TestRunsSelect_SelectedRunIsMarkedWithoutColour(t *testing.T) {
	colourOff(t)
	with, without := newRuns(tableW, tallH), newRuns(tableW, tallH)

	press(with, screens.KeySelectRun, "down", "down")
	press(without, "down", screens.KeySelectRun, "down")

	assertMarkedRow(t, with, without, runIDOne, tableW)
	assertMarkedRow(t, without, with, runIDFour, tableW)
}

func TestRunsSelect_SelectedRunIsMarkedInASCIIMode(t *testing.T) {
	asciiOn(t)
	with, without := newRuns(tableW, tallH), newRuns(tableW, tallH)

	press(with, screens.KeySelectRun, "down", "down")
	press(without, "down", screens.KeySelectRun, "down")

	assertMarkedRow(t, with, without, runIDOne, tableW)
	row := rowFor(t, stripStyling(with.View(tableW, tallH)), runIDOne)
	if strings.ContainsFunc(row, func(r rune) bool { return r > unicode.MaxASCII }) {
		t.Errorf("the marked row must be ASCII: %q", row)
	}
}

func TestRunsSelect_TheColumnLegendExplainsTheSelection(t *testing.T) {
	colourOff(t)
	s := newRuns(headerW, legendOverlayH)

	overlay := openOverlay(s, headerW, legendOverlayH)

	for _, g := range columnGroups(overlayGroupsOf(overlay)) {
		for _, e := range g.entries {
			if strings.Contains(strings.ToLower(e.key+" "+e.desc), "select") {
				return
			}
		}
	}
	t.Errorf("no column legend entry explains the selection\n%s", stripStyling(overlay))
}

func TestRunsSelect_SelectionStaysWithItsRunWhenTheSortChanges(t *testing.T) {
	colourOff(t)
	with, without := newRuns(tableW, tallH), newRuns(tableW, tallH)
	press(with, screens.KeySelectRun)
	press(without, "down", screens.KeySelectRun, "up")

	for range 3 { // every other order
		press(with, screens.KeySort)
		press(without, screens.KeySort)

		assertSelection(t, with, runIDOne)
		assertMarkedRow(t, with, without, runIDOne, tableW)
	}
}

func TestRunsSelect_SelectionAndComparisonMarksAreIndependent(t *testing.T) {
	colourOff(t)
	s := newRuns(tableW, tallH)

	press(s, screens.KeySelectRun)
	assertMarks(t, s, runIDOne, false, false)

	press(s, "down", screens.KeyMarkRun, "down", screens.KeyMarkRun)
	assertSelection(t, s, runIDOne)

	press(s, screens.KeyCompare)
	a, b, ok := s.CompareRequested()
	if !ok || a != runIDFour || b != runIDTwo {
		t.Errorf("comparison = %q, %q, %v; want the marked runs %q, %q", a, b, ok, runIDFour, runIDTwo)
	}
	assertSelection(t, s, runIDOne)
}

func TestRunsSelect_NamedRunsAreSelectedByID(t *testing.T) {
	colourOff(t)
	report := runsReport()
	for i := range report.Runs {
		if report.Runs[i].Run.ID == runIDOne {
			report.Runs[i].DisplayName = "nightly baseline"
		}
	}
	s := screens.NewRunsScreen(report, tableW, tallH, paletteStyles())

	press(s, screens.KeySelectRun)

	assertSelection(t, s, runIDOne)
	rowFor(t, stripStyling(s.View(tableW, tallH)), "nightly baseline")
}

func TestRunsSelect_RunsWithEqualNamesAreSelectedOneByOne(t *testing.T) {
	colourOff(t)
	report := runsReport()
	for i := range report.Runs {
		if id := report.Runs[i].Run.ID; id == runIDOne || id == runIDFour {
			report.Runs[i].DisplayName = "same name"
		}
	}
	s := screens.NewRunsScreen(report, tableW, tallH, paletteStyles())

	press(s, screens.KeySelectRun)
	assertSelection(t, s, runIDOne)
	assertStatedCount(t, s.View(tableW, tallH), 1)

	press(s, screens.KeySort, screens.KeySort, screens.KeySort) // by name
	assertSelection(t, s, runIDOne)
}

func manyListedRuns(n int) domain.Report {
	report := domain.Report{Currency: domain.Currency, Quality: domain.NewQualitySummary(nil)}
	for i := 1; i <= n; i++ {
		report.Runs = append(report.Runs, listedRun(fmt.Sprintf("run-%02d", i), completeMoney(int64(1000-i)), i, i))
	}
	return report
}

func TestRunsSelect_RunsFarApartInALongListStaySelected(t *testing.T) {
	colourOff(t)
	const height = 15
	s := screens.NewRunsScreen(manyListedRuns(40), tableW, height, paletteStyles())
	s.View(tableW, height)

	press(s, screens.KeySelectRun)
	press(s, repeat("down", 30)...)
	press(s, screens.KeySelectRun)

	view := s.View(tableW, height)
	assertSelection(t, s, "run-01", "run-31")
	assertStatedCount(t, view, 2)
	assertFits(t, view, height)
}

func TestRunsSelect_AtEightyColumnsMarkComparisonRunAndCostAreShown(t *testing.T) {
	colourOff(t)
	with, without := newRuns(80, tallH), newRuns(80, tallH)

	press(with, screens.KeyMarkRun, screens.KeySelectRun, "down", "down")
	press(without, screens.KeyMarkRun, "down", screens.KeySelectRun, "down")

	view := with.View(80, tallH)
	row := rowFor(t, stripStyling(view), runIDOne)
	assertContains(t, row, "$12.34")
	if !markerA.MatchString(row) {
		t.Errorf("the comparison mark must stay on the row: %q", row)
	}
	assertMarkedRow(t, with, without, runIDOne, 80)
	assertStatedCount(t, view, 1)
	assertFitsWidth(t, view, 80)
}

func TestRunsSelect_HelpListsTheSelectAndClearKeys(t *testing.T) {
	colourOff(t)

	help := tailOf(viewLines(newRuns(200, tallH).View(200, tallH)))
	for _, re := range []string{`space\s+\S*select`, `(^|\s)u\s+\S*(clear|unselect)`} {
		if !regexp.MustCompile(re).MatchString(help) {
			t.Errorf("short help must match %q: %q", re, help)
		}
	}

	overlay := strings.ToLower(runsOverlay(newRuns(120, 40), 120, 40))
	for _, re := range []string{`space\s.*select`, `(^|\s)u\s.*(clear|unselect)`} {
		if !regexp.MustCompile(`(?m)` + re).MatchString(overlay) {
			t.Errorf("help overlay must match %q\n%s", re, overlay)
		}
	}
}

func TestRunsSelect_TheOpenHelpOverlayTakesTheSelectKey(t *testing.T) {
	colourOff(t)
	s := newRuns(tableW, tallH)

	press(s, screens.KeyHelp, screens.KeySelectRun, screens.KeyHelp)

	assertSelection(t, s)
}

func TestRunsSelect_KeysDoNothingOnAnEmptyList(t *testing.T) {
	colourOff(t)
	s := screens.NewRunsScreen(domain.Report{Quality: domain.NewQualitySummary(nil)}, tableW, tallH, paletteStyles())

	press(s, screens.KeySelectRun, screens.KeyClearSelection)

	assertSelection(t, s)
	assertStatedCount(t, s.View(tableW, tallH), 0)
}

func TestRunsSelect_SetReportKeepsTheSelectionAndDropsTheComparisonMarks(t *testing.T) {
	colourOff(t)
	s := newRuns(tableW, tallH)
	press(s, screens.KeyMarkRun, screens.KeySelectRun, "down", screens.KeySelectRun)

	s.SetReport(runsReport())

	assertSelection(t, s, runIDFour, runIDOne)
	assertStatedCount(t, s.View(tableW, tallH), 2)
	assertMarks(t, s, runIDOne, false, false)
}

func TestRunsSelect_ReplaceReportKeepsTheSelection(t *testing.T) {
	colourOff(t)
	s := newRuns(tableW, tallH)
	press(s, screens.KeySelectRun, "down", screens.KeySelectRun)

	s.ReplaceReport(runsReport())

	assertSelection(t, s, runIDFour, runIDOne)
	assertStatedCount(t, s.View(tableW, tallH), 2)
}

func TestRunsSelect_ReplaceReportDropsSelectedRunsTheNewReportDoesNotHold(t *testing.T) {
	colourOff(t)
	s := newRuns(tableW, tallH)
	press(s, screens.KeySelectRun, "down", screens.KeySelectRun)
	smaller := runsReport()
	smaller.Runs = slices.DeleteFunc(smaller.Runs, func(r domain.RunReport) bool { return r.Run.ID == runIDOne })

	s.ReplaceReport(smaller)

	assertSelection(t, s, runIDFour)
	assertStatedCount(t, s.View(tableW, tallH), 1)

	s.ReplaceReport(runsReport()) // the run comes back unselected
	assertSelection(t, s, runIDFour)
}
