package screens_test

// Showing a name entered while the tool is open: the runs list takes the new
// report without losing its place, and a per-run view changes only the name.

import (
	"strings"
	"testing"

	"mosaic-log-analyzer/internal/domain"
	"mosaic-log-analyzer/internal/tui/screens"
)

const (
	renameIDOne = "20260101T000000Z-aaaa"
	renameIDTwo = "20260102T000000Z-bbbb"
	renameIDThr = "20260103T000000Z-cccc"
)

// renameReport is a report of runs with the given IDs and display names.
func renameReport(idsAndNames ...string) domain.Report {
	var r domain.Report
	for i := 0; i+1 < len(idsAndNames); i += 2 {
		r.Runs = append(r.Runs, domain.RunReport{Run: domain.NamedRun(idsAndNames[i]), DisplayName: idsAndNames[i+1]})
	}
	return r
}

// byName is a runs list of three named runs sorted by name, the middle one
// highlighted.
func byName(t *testing.T) *screens.RunsScreen {
	t.Helper()
	r := renameReport(renameIDOne, "alpha", renameIDTwo, "bravo", renameIDThr, "charlie")
	s := screens.NewRunsScreen(r, tableW, tallH, paletteStyles())
	press(s, screens.KeySort, screens.KeySort, screens.KeySort, "down")
	if got := s.SelectedRunID(); got != renameIDTwo {
		t.Fatalf("setup: highlighted run = %q, want %q", got, renameIDTwo)
	}
	return s
}

func TestReplaceReport_KeepsTheHighlightedRunAndTheSortWhenARenameMovesIt(t *testing.T) {
	colourOff(t)
	s := byName(t)

	s.ReplaceReport(renameReport(renameIDOne, "alpha", renameIDTwo, "zulu", renameIDThr, "charlie"))

	if got := s.SelectedRunID(); got != renameIDTwo {
		t.Errorf("highlighted run = %q, want %q", got, renameIDTwo)
	}
	view := stripStyling(s.View(tableW, tallH))
	assertNotContains(t, view, "bravo")
	a, c, z := strings.Index(view, "alpha"), strings.Index(view, "charlie"), strings.Index(view, "zulu")
	if a < 0 || c < a || z < c {
		t.Errorf("the list must stay sorted by name (alpha, charlie, zulu)\n%s", view)
	}
}

func TestReplaceReport_KeepsTheComparisonMarks(t *testing.T) {
	colourOff(t)
	s := byName(t)
	press(s, screens.KeyMarkRun, "down", screens.KeyMarkRun)

	s.ReplaceReport(renameReport(renameIDOne, "alpha", renameIDTwo, "zulu", renameIDThr, "charlie"))
	press(s, screens.KeyCompare)

	a, b, ok := s.CompareRequested()
	if !ok || a != renameIDTwo || b != renameIDThr {
		t.Errorf("CompareRequested() = %q, %q, %v, want %q then %q", a, b, ok, renameIDTwo, renameIDThr)
	}
}

func TestReplaceReport_DropsMarksOfRunsThatAreGone(t *testing.T) {
	s := byName(t)
	press(s, screens.KeyMarkRun, "down", screens.KeyMarkRun)

	s.ReplaceReport(renameReport(renameIDOne, "alpha", renameIDTwo, "bravo"))
	press(s, screens.KeyCompare)

	if a, b, ok := s.CompareRequested(); ok {
		t.Errorf("a mark of a run that is gone must be dropped, got %q and %q", a, b)
	}
}

// renamable is a per-run view whose shown name can be changed.
type renamable interface{ SetRunDisplayName(string) }

func renamed(t *testing.T, v runNameView, from, to string) string {
	t.Helper()
	view := v.make(v.named(from), tableW, narrowH)
	r, ok := view.(renamable)
	if !ok {
		t.Fatalf("the %s view must allow its shown name to be changed", v.title)
	}
	r.SetRunDisplayName(to)
	return stripStyling(view.View(tableW, narrowH))
}

func TestSetRunDisplayName_EveryPerRunViewShowsOnlyTheNewName(t *testing.T) {
	for _, v := range runNameViews() {
		t.Run(v.title, func(t *testing.T) {
			colourOff(t)
			want := stripStyling(v.make(v.named("fresh label"), tableW, narrowH).View(tableW, narrowH))

			got := renamed(t, v, "stale label", "fresh label")

			if got != want {
				t.Errorf("a renamed view must look as one built with the new name\ngot:\n%s\nwant:\n%s", got, want)
			}
		})
	}
}

func TestSetRunDisplayName_RemovingTheNameShowsTheRunAsUnnamed(t *testing.T) {
	for _, v := range runNameViews() {
		t.Run(v.title, func(t *testing.T) {
			colourOff(t)
			want := stripStyling(v.make(v.named(""), tableW, narrowH).View(tableW, narrowH))

			got := renamed(t, v, "stale label", "")

			if got != want {
				t.Errorf("a view without the name must look as an unnamed one\ngot:\n%s\nwant:\n%s", got, want)
			}
		})
	}
}
