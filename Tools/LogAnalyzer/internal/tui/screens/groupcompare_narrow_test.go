package screens_test

// The figures of the detail page at the narrow required widths: every shown
// group's spread, incomplete cost total and likely rework stay complete.

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"mosaic-log-analyzer/internal/domain"
)

// gcsFigures are one group's figures, different from every other group's.
type gcsFigures struct {
	spread      []string // lowest, median, highest and runs
	total       string
	rework      string
	reworkShare string
}

func gcsNarrowFigures(i int) gcsFigures {
	return gcsFigures{
		spread:      []string{strconv.Itoa(51 + i), strconv.Itoa(71 + i), strconv.Itoa(91 + i), strconv.Itoa(3 + i)},
		total:       fmt.Sprintf("$%d2.00", i+1),
		rework:      fmt.Sprintf("$%d.50", i+3),
		reworkShare: fmt.Sprintf("%d7%%", i+1),
	}
}

// gcsNarrowCase is gcsWide with the figures above; every cost total is
// incomplete.
func gcsNarrowCase(groups int) domain.GroupComparison {
	cmp := gcsWide(gcsNames[:groups]...)
	for i := range cmp.Types[0].Groups {
		n := int64(i)
		in := &cmp.Types[0].Groups[i]
		in.Figures.Runs = 3 + i
		in.Spreads[0] = gcsSpreadOf(3+i, 51+n, 71+n, 91+n)
		in.Figures.Figures.Totals = acrossTotals((n+1)*1000+200, false)
		*in = gcsReworked(*in, (n+3)*100+50, gcsRatio((n+1)*10+7, 100))
	}
	return cmp
}

// assertNarrowFigures checks the figures of the groups first to first+count-1
// (from 0), in group order.
func assertNarrowFigures(t *testing.T, view string, first, count int) {
	t.Helper()
	var spread, totals, rework, shares []string
	for i := first; i < first+count; i++ {
		f := gcsNarrowFigures(i)
		spread = append(spread, f.spread...)
		totals = append(totals, f.total)
		rework = append(rework, f.rework)
		shares = append(shares, f.reworkShare)
	}

	at, _ := gcsLabelled(t, view, "SUCCESS")
	lines := viewLines(view)
	if at+1 >= len(lines) {
		t.Fatalf("no line below SUCCESS\n%s", view)
	}
	var got []string
	for _, v := range gcsValues(lines[at+1]) {
		got = append(got, strings.TrimSuffix(v, "%"))
	}
	if !slices.Equal(got, spread) {
		t.Errorf("spread line holds %v, want %v: %q", got, spread, lines[at+1])
	}

	total := gcsLineWithValues(t, view, totals...)
	if n := strings.Count(total, "partial"); total != "" && n != count {
		t.Errorf("total line has %d complete partial marks, want %d: %q", n, count, total)
	}
	gcsLineWithValues(t, view, rework...)
	gcsLineWithValues(t, view, shares...)
}

func TestGroupCompareDetail_FourGroupsKeepTheirFiguresAt100Columns(t *testing.T) {
	colourOff(t)
	view := gcsView(gcsOpen(gcsNarrowCase(4), 0, 100, gcsHigh), 100, gcsHigh)

	assertFitsWidth(t, view, 100)
	assertNarrowFigures(t, view, 0, 4)
}

func TestGroupCompareDetail_EveryReachableColumnKeepsItsFiguresAt80Columns(t *testing.T) {
	colourOff(t)
	page := gcsPages()[1]
	s := gcsOpen(gcsNarrowCase(4), 0, 80, gcsHigh)
	seen := map[string]bool{}

	for range 4 {
		view := gcsView(s, 80, gcsHigh)
		assertFitsWidth(t, view, 80)
		shown := assertShownColumns(t, page, view, 4)
		first := slices.Index(gcsShares(4), shown[0])
		assertNarrowFigures(t, view, first, len(shown))
		for _, v := range shown {
			seen[v] = true
		}
		gcsKey(s, tea.KeyRight, 1)
	}

	if len(seen) != 4 {
		t.Errorf("reached %d of 4 groups moving right", len(seen))
	}
}
