package screens_test

// The detail page of one agent type: sizes, statuses with their spread over the
// single runs, and models.

import (
	"slices"
	"strings"
	"testing"
	"unicode/utf8"

	"mosaic-log-analyzer/internal/domain"
	"mosaic-log-analyzer/internal/tui/screens"
)

func gcsRatio(num, den int64) domain.Ratio { return domain.Ratio{Numerator: num, Denominator: den} }

func gcsSpreadOf(runs int, low, median, high int64) domain.StatusSpread {
	return domain.StatusSpread{Runs: runs, Lowest: gcsRatio(low, 100), Median: gcsRatio(median, 100), Highest: gcsRatio(high, 100)}
}

// gcsDetailCase is one type in two groups. Only the second group returned
// BLOCKED.
func gcsDetailCase() domain.GroupComparison {
	codes := gcsSuccessBlocked
	first := gcsIn(codes, 3, gcsOutcomes{codes: []domain.StatusCount{returned("SUCCESS", 40)}, noStatus: 2, open: 4})
	first.Spreads = []domain.StatusSpread{gcsSpreadOf(3, 50, 70, 90), gcsSpreadOf(3, 0, 0, 0)}
	first.Models = []domain.ModelID{"opus-alpha"}
	second := gcsIn(codes, 2, gcsOutcomes{
		codes: []domain.StatusCount{returned("SUCCESS", 12), returned("BLOCKED", 8)}, noStatus: 1, open: 3,
	})
	second.Spreads = []domain.StatusSpread{gcsSpreadOf(2, 20, 55, 80), gcsSpreadOf(2, 15, 45, 85)}
	second.Models = []domain.ModelID{"haiku-gamma", "sonnet-beta"}

	cmp := gcsComparison([]string{"Alpha", "Bravo"}, gcsType("coder", codes, first, second))
	cmp.Groups[0].Runs, cmp.Groups[1].Runs = 7, 9
	return cmp
}

func TestGroupCompareDetail_ShowsRunsOfTheGroupAndDispatches(t *testing.T) {
	colourOff(t)
	view := gcsDetail(gcsDetailCase())

	gcsLineWithValues(t, view, "3", "7", "2", "9")
	gcsLineWithValues(t, view, "46", "24")
}

func TestGroupCompareDetail_EachStatusHasCountAndShareOfReturnsPerGroup(t *testing.T) {
	colourOff(t)
	view := gcsDetail(gcsDetailCase())

	_, success := gcsLabelled(t, view, "SUCCESS")
	assertCells(t, success, cell("40", "100%"), cell("12", "60%"))
	_, blocked := gcsLabelled(t, view, "BLOCKED")
	assertCells(t, blocked, cell("0", "0%"), cell("8", "40%"))
}

func TestGroupCompareDetail_TheSpreadIsOnItsOwnLineBelowTheStatus(t *testing.T) {
	colourOff(t)
	view := gcsDetail(gcsDetailCase())

	cases := map[string][]string{
		"SUCCESS": {"50", "70", "90", "3", "20", "55", "80", "2"},
		"BLOCKED": {"0", "0", "0", "3", "15", "45", "85", "2"},
	}
	for code, want := range cases {
		at, _ := gcsLabelled(t, view, code)
		lines := viewLines(view)
		if at+1 >= len(lines) {
			t.Fatalf("no line below %s\n%s", code, view)
		}
		var got []string
		for _, v := range gcsValues(lines[at+1]) {
			got = append(got, strings.TrimSuffix(v, "%"))
		}
		if strings.Join(got, " ") != strings.Join(want, " ") {
			t.Errorf("line below %s holds %v, want lowest, median, highest and runs per group %v: %q",
				code, got, want, lines[at+1])
		}
	}
}

func TestGroupCompareDetail_TheSpreadIsExplained(t *testing.T) {
	colourOff(t)
	s := gcsOpen(gcsDetailCase(), 0, wideW, gcsHigh)

	page := gcsView(s, wideW, gcsHigh)
	press(s, screens.KeyHelp)
	text := strings.ToLower(page + gcsView(s, wideW, gcsHigh))

	assertContains(t, text, "lowest", "median", "highest")
}

func TestGroupCompareDetail_DispatchesWithoutAStatusAreListedSeparately(t *testing.T) {
	colourOff(t)
	view := gcsDetail(gcsDetailCase())

	_, noStatus := gcsLabelled(t, view, screens.NoStatusLabel)
	assertCells(t, noStatus, cell("2"), cell("1"))
	_, open := gcsLabelled(t, view, screens.OpenLabel)
	assertCells(t, open, cell("4"), cell("3"))
}

// gcsColumnOf is the column at which text starts in the view.
func gcsColumnOf(t *testing.T, view, text string) int {
	t.Helper()
	line := rowFor(t, view, text)
	return utf8.RuneCountInString(line[:strings.Index(line, text)])
}

// The group names and the first models have equal lengths, so their distance is
// that of the two columns whatever the cells' alignment.
func TestGroupCompareDetail_ShowsEachGroupsModelsInItsColumn(t *testing.T) {
	colourOff(t)
	cmp := gcsDetailCase()
	cmp.Types[0].Groups[1].Models = []domain.ModelID{"haiku-beta", "sonnet-beta"}

	view := gcsDetail(cmp)

	heading := rowFor(t, view, "Bravo")
	apart := gcsColumnOf(t, heading, "Bravo") - gcsColumnOf(t, heading, "Alpha")
	first := gcsColumnOf(t, view, "opus-alpha")
	// One column of slack for an uneven division of the width.
	if at := gcsColumnOf(t, view, "haiku-beta"); at < first+apart-1 || at > first+apart+1 {
		t.Errorf("haiku-beta is at column %d, want it in the second group's column at %d\n%s", at, first+apart, view)
	}
	if at := gcsColumnOf(t, view, "sonnet-beta"); at < first+apart-1 {
		t.Errorf("sonnet-beta is at column %d, left of the second group's column at %d\n%s", at, first+apart, view)
	}
}

// gcsAssertNoZero checks that nothing on the line reads as a zero figure.
func gcsAssertNoZero(t *testing.T, line string) {
	t.Helper()
	for _, v := range gcsValues(line) {
		if v == "0" || v == "0%" || v == "$0" || v == "$0.00" {
			t.Errorf("a missing type must show no zero figure: %q", line)
		}
	}
}

func TestGroupCompareDetail_AMissingTypeIsShownAsMissing(t *testing.T) {
	colourOff(t)
	cmp := gcsDetailCase()
	cmp.Types[0].Groups[0].Figures.Figures.Totals = acrossTotals(1200, true)
	cmp.Types[0].Groups[1] = domain.AgentTypeInGroup{}

	view := gcsDetail(cmp)

	_, success := gcsLabelled(t, view, "SUCCESS")
	assertCells(t, success, cell("40", "100%"), cell("missing"))
	gcsAssertNoZero(t, gcsLineWithValues(t, view, "46"))
	gcsAssertNoZero(t, gcsLineWithValues(t, view, "$12.00"))
}

// gcsFractionCase is one type in four groups whose SUCCESS shares are no whole
// percentages.
func gcsFractionCase() domain.GroupComparison {
	returns := [][2]int{{1, 199}, {1, 2}, {2, 1}, {1, 7}}
	var groups []domain.AgentTypeInGroup
	for _, r := range returns {
		in := gcsIn(gcsSuccessBlocked, 3, gcsEnded(returned("SUCCESS", r[0]), returned("BLOCKED", r[1])))
		in.Spreads[0] = domain.StatusSpread{Runs: 3, Lowest: gcsRatio(1, 200), Median: gcsRatio(1, 8), Highest: gcsRatio(2, 3)}
		groups = append(groups, in)
	}
	return gcsComparison(gcsNames[:4], gcsType("coder", gcsSuccessBlocked, groups...))
}

func TestGroupCompareDetail_SharesAreWholePercentages(t *testing.T) {
	colourOff(t)
	view := gcsDetail(gcsFractionCase())

	at, success := gcsLabelled(t, view, "SUCCESS")
	assertCells(t, success, cell("1", "<1%"), cell("1", "33%"), cell("2", "67%"), cell("1", "13%"))

	lines := viewLines(view)
	if at+1 >= len(lines) {
		t.Fatalf("no line below SUCCESS\n%s", view)
	}
	var got, want []string
	for _, v := range gcsValues(lines[at+1]) {
		got = append(got, strings.TrimSuffix(v, "%"))
	}
	for range 4 {
		want = append(want, "<1", "13", "67", "3")
	}
	if !slices.Equal(got, want) {
		t.Errorf("spread line holds %v, want %v: %q", got, want, lines[at+1])
	}
}

func TestGroupCompareDetail_ATypeThatReturnedNothingHasNoPercentage(t *testing.T) {
	colourOff(t)
	cmp := gcsDetailCase()
	codes := cmp.Types[0].StatusCodes
	cmp.Types[0].Groups[1] = gcsIn(codes, 2, gcsOutcomes{noStatus: 5})

	view := gcsDetail(cmp)

	assertNotContains(t, view, "missing")
	at, success := gcsLabelled(t, view, "SUCCESS")
	values := gcsValues(success)
	if len(values) == 0 || values[len(values)-1] != screens.AbsentMarker {
		t.Errorf("the second group's share must be absent: %q", success)
	}
	assertNotContains(t, success, " 0%")

	lines := viewLines(view)
	if at+1 >= len(lines) {
		t.Fatalf("no line below SUCCESS\n%s", view)
	}
	// The first four values are the first group's spread.
	spread := gcsValues(lines[at+1])
	if len(spread) <= 4 || spread[4] != screens.AbsentMarker || slices.Contains(spread[4:], "0%") {
		t.Errorf("the second group's spread must be absent, not zero: %q", lines[at+1])
	}
}
