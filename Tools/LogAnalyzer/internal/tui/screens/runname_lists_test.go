package screens_test

// Display names on the screens that list or compare several runs: the runs list,
// Across runs and the two-run comparison.

import (
	"strings"
	"testing"

	"mosaic-log-analyzer/internal/domain"
	"mosaic-log-analyzer/internal/tui/screens"
)

const (
	nameAlpha = "alpha rollout"
	nameZulu  = "zulu cleanup"
	nameTwin  = "twin rehearsal"
)

// namedListReport lists three runs: run one is "zulu cleanup" ($12.34), run two
// has no name ($5.67), run three is "alpha rollout" ($7.89).
func namedListReport() domain.Report {
	one := listedRun(runIDOne, completeMoney(1234), 58, 90)
	one.DisplayName = nameZulu
	two := listedRun(runIDTwo, completeMoney(567), 86, 30)
	three := listedRun(runIDThree, completeMoney(789), 31, 180)
	three.DisplayName = nameAlpha
	return domain.Report{
		Runs:     []domain.RunReport{one, two, three},
		Currency: domain.Currency,
		Quality:  domain.NewQualitySummary(nil),
	}
}

// twinListReport has two runs of the same name, listed against run-ID order.
func twinListReport() domain.Report {
	later := listedRun(runIDTwo, completeMoney(567), 86, 30)
	earlier := listedRun(runIDOne, completeMoney(1234), 58, 90)
	later.DisplayName, earlier.DisplayName = nameTwin, nameTwin
	return domain.Report{
		Runs:     []domain.RunReport{later, earlier},
		Currency: domain.Currency,
		Quality:  domain.NewQualitySummary(nil),
	}
}

// sortByName presses the sort key until the view is sorted by name.
func sortByName(t *testing.T, s screens.Screen, width, height int) string {
	t.Helper()
	view := s.View(width, height)
	for i := 0; i < 10; i++ {
		if strings.Contains(stripStyling(view), "sort: name") {
			return stripStyling(view)
		}
		view = press(s, screens.KeySort).View(width, height)
	}
	t.Fatalf("the sort key never sorted by name\n%s", stripStyling(view))
	return ""
}

// assertNameOrder checks the rows appear in ascending name order, or reversed
// when the view says the sort is descending.
func assertNameOrder(t *testing.T, view string, ascending ...string) {
	t.Helper()
	descending := strings.Contains(view, "sort: name \u2193") || strings.Contains(view, "sort: name v")
	last := -1
	for i := range ascending {
		needle := ascending[i]
		if descending {
			needle = ascending[len(ascending)-1-i]
		}
		at := lineIndex(view, needle)
		if at < 0 || at <= last {
			t.Errorf("row %q out of name order (line %d after %d)\n%s", needle, at, last, view)
		}
		last = at
	}
}

func TestRunText(t *testing.T) {
	run := domain.NamedRun(runIDOne)
	cases := []struct {
		label string
		run   domain.RunRef
		name  string
		want  string
	}{
		{"named run", run, nameAlpha, nameAlpha},
		{"unnamed run", run, "", run.Label()},
		{"blank name", run, " \n\t ", run.Label()},
		{"line breaks and tabs", run, "one\ntwo\r\nthree\tfour", "one two three four"},
		{"unattributable bucket", domain.UnattributableRun(), "", domain.UnattributableRun().Label()},
		{"quotes and non-ASCII are kept", run, "\"caf\u00e9\", v2", "\"caf\u00e9\", v2"},
	}
	for _, c := range cases {
		t.Run(c.label, func(t *testing.T) {
			if got := screens.RunText(c.run, c.name); got != c.want {
				t.Errorf("RunText(%q) = %q, want %q", c.name, got, c.want)
			}
		})
	}
}

func TestRunText_ControlCharactersNeverReachTheTerminal(t *testing.T) {
	got := screens.RunText(domain.NamedRun(runIDOne), "a\x1b[31mb\x07c\x00d")

	if want := "a [31mb c d"; got != want {
		t.Errorf("RunText = %q, want %q", got, want)
	}
}

// withoutCostSummary drops the per-run cost summary above the runs table. Its
// median is the cost of one of the listed runs, so a row lookup by cost would
// otherwise hit the summary instead of the row.
func withoutCostSummary(t *testing.T, view string) string {
	t.Helper()
	var kept []string
	lines := strings.Split(view, "\n")
	for _, line := range lines {
		if !strings.Contains(line, "median $") {
			kept = append(kept, line)
		}
	}
	if len(kept) == len(lines) {
		t.Fatalf("no per-run cost summary line to drop\n%s", view)
	}
	return strings.Join(kept, "\n")
}

func TestRunsList_NamedRunsShowTheirNameAndUnnamedRunsTheirID(t *testing.T) {
	view := stripStyling(runsView(namedListReport(), tableW, tallH))

	rows := withoutCostSummary(t, view)
	for row, cost := range map[string]string{nameZulu: "$12.34", nameAlpha: "$7.89", runIDTwo: "$5.67"} {
		assertContains(t, rowFor(t, rows, cost), row)
	}
	assertNotContains(t, view, runIDOne, runIDThree)
}

func TestRunsList_SortByNameFollowsTheShownText(t *testing.T) {
	s := screens.NewRunsScreen(namedListReport(), tableW, tallH, paletteStyles())

	view := sortByName(t, s, tableW, tallH)

	assertNameOrder(t, withoutCostSummary(t, view), "$5.67", "$7.89", "$12.34")
}

func TestRunsList_RunsWithEqualNamesKeepRunIDOrderAndStaySeparatelySelectable(t *testing.T) {
	s := screens.NewRunsScreen(twinListReport(), tableW, tallH, paletteStyles())

	view := sortByName(t, s, tableW, tallH)

	assertNameOrder(t, view, "$12.34", "$5.67")
	// Two rows: up reaches the first whatever the sort left highlighted.
	press(s, "up")
	first := s.SelectedRunID()
	press(s, "down")
	second := s.SelectedRunID()
	got := map[string]bool{first: true, second: true}
	if !got[runIDOne] || !got[runIDTwo] {
		t.Errorf("highlighting must give both run IDs, got %q and %q", first, second)
	}
}

func TestRunsList_TwoRunsWithEqualNamesCanBothBeMarkedForComparison(t *testing.T) {
	s := screens.NewRunsScreen(twinListReport(), tableW, tallH, paletteStyles())

	press(s, screens.KeyMarkRun, "down", screens.KeyMarkRun, screens.KeyCompare)

	a, b, ok := s.CompareRequested()
	if !ok || a == b || (a != runIDOne && a != runIDTwo) || (b != runIDOne && b != runIDTwo) {
		t.Errorf("CompareRequested = %q, %q, %v; want the two run IDs", a, b, ok)
	}
	view := stripStyling(s.View(tableW, tallH))
	if n := strings.Count(view, nameTwin); n != 2 {
		t.Errorf("both rows must show the shared name, found %d\n%s", n, view)
	}
}

// namedAcrossReport names run aaaa and run cccc; run bbbb stays unnamed.
func namedAcrossReport() domain.Report {
	r := acrossReport()
	r.AcrossRuns.Runs[0].DisplayName = nameZulu
	r.AcrossRuns.Runs[2].DisplayName = nameAlpha
	return r
}

func TestAcrossRuns_NamedRunsShowTheirNameAndUnnamedRunsTheirID(t *testing.T) {
	view := acrossView(t, namedAcrossReport(), tableW, tallH)
	view = stripStyling(view)

	assertContains(t, rowFor(t, view, nameZulu), "$10.00")
	assertContains(t, rowFor(t, view, nameAlpha), "$3.21")
	assertContains(t, rowFor(t, view, acrossRunB), "$6.00")
	assertNotContains(t, view, acrossRunA, acrossRunC)
}

func TestAcrossRuns_SortByNameFollowsTheShownText(t *testing.T) {
	s := newAcross(namedAcrossReport(), tableW, tallH)

	view := sortByName(t, s, tableW, tallH)

	assertNameOrder(t, view, "$6.00", "$3.21", "$10.00")
}

func TestAcrossRuns_RunsWithEqualNamesKeepRunIDOrder(t *testing.T) {
	r := acrossReport()
	runs := r.AcrossRuns.Runs
	runs[0].DisplayName, runs[1].DisplayName = nameTwin, nameTwin
	runs[0], runs[1] = runs[1], runs[0]
	s := newAcross(r, tableW, tallH)

	view := sortByName(t, s, tableW, tallH)

	// The unnamed run's ID sorts before the shared name.
	assertNameOrder(t, view, "$3.21", "$10.00", "$6.00")
}

func namedComparison(a, b string) domain.RunComparison {
	cmp := compareFixture()
	cmp.DisplayNameA, cmp.DisplayNameB = a, b
	return cmp
}

func TestCompare_BothSidesShowTheirDisplayName(t *testing.T) {
	view := stripStyling(newCompare(namedComparison(nameZulu, nameAlpha), tableW, tallH).View(tableW, tallH))

	assertContains(t, view, "A "+nameZulu, "B "+nameAlpha)
	assertNotContains(t, view, compareRunA, compareRunB)
}

func TestCompare_AnUnnamedSideShowsItsRunID(t *testing.T) {
	view := stripStyling(newCompare(namedComparison(nameZulu, ""), tableW, tallH).View(tableW, tallH))

	assertContains(t, view, "A "+nameZulu, "B "+compareRunB)
}

func TestCompare_ARunInProgressShowsNameAndInProgressMark(t *testing.T) {
	cmp := namedComparison(nameZulu, nameAlpha)
	cmp.ProvisionalB = true

	view := stripStyling(newCompare(cmp, tableW, tallH).View(tableW, tallH))

	assertContains(t, view, "B "+nameAlpha+" "+screens.ProvisionalLabel)
}
