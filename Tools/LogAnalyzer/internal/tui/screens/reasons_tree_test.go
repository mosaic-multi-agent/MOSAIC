package screens_test

// The reason tree: levels, figures, both costs, partial costs, sort orders,
// cursor, scrolling and narrow terminals.

import (
	"reflect"
	"strings"
	"testing"

	"mosaic-log-analyzer/internal/domain"
	"mosaic-log-analyzer/internal/tui/screens"
)

func TestReasonTree_HasTheColumnsOfOneRun(t *testing.T) {
	colourOff(t)

	view := reasonsView(reasonsRun(), tableW, tallH)

	got := headerTitles(view, "reason")
	want := []string{"reason", "returns", "cost", "likely rework cost"}
	if len(got) < len(want) || !reflect.DeepEqual(got[:len(want)], want) {
		t.Errorf("column titles = %v, want them to start with %v and have no runs column\n%s", got, want, view)
	}
}

func TestReasonTree_EveryLevelShowsItsReturnsAndBothCosts(t *testing.T) {
	colourOff(t)
	view := reasonsView(reasonsRun(), wideW, tallH)

	rows := []struct{ name, returns, cost, rework string }{
		{"tests", "7", "$40.11", "$3.12"},
		{"false_green", "4", "$33.13", "$2.14"},
		{"missing_case", "5", "$11.15", "$0.99"},
		{"implementation", "5", "$21.01", "$31.02"},
		{"guideline_violation", "4", "$15.03", "$12.04"},
		{"file_size", "3", "$9.05", "$7.06"},
		{"naming", "1", "$2.07", "$1.08"},
		{"incorrect", "2", "$17.09", "$22.10"},
	}
	for _, r := range rows {
		got := reasonCells(t, view, r.name, "returns", "cost", "likely rework cost")
		if want := []string{r.returns, r.cost, r.rework}; !reflect.DeepEqual(got, want) {
			t.Errorf("row %s: returns, cost, likely rework cost = %q, want %q\n%s", r.name, got, want, view)
		}
	}
}

// reasonCells are the cells under the titled columns in the row of the reason.
func reasonCells(t *testing.T, view, name string, titles ...string) []string {
	t.Helper()
	block := readHeader(t, view, "reason")
	reason, _ := block.col("reason")
	for _, row := range block.rows {
		if strings.TrimSpace(fragment(runesOf(row), reason.start, reason.end)) != name {
			continue
		}
		cells := make([]string, len(titles))
		for i, title := range titles {
			col, ok := block.col(title)
			if !ok {
				t.Fatalf("no column %q in %q", title, block.titles())
			}
			cells[i] = strings.TrimSpace(fragment(runesOf(row), col.start, col.end))
		}
		return cells
	}
	t.Fatalf("no row of the reason %q\n%s", name, view)
	return nil
}

func TestReasonTree_LevelsAreIndentedTwoCellsPerLevel(t *testing.T) {
	colourOff(t)
	view := reasonsView(reasonsRun(), wideW, tallH)

	top := displayColumn(rowFor(t, view, "$21.01"), "implementation")
	second := displayColumn(rowFor(t, view, "$15.03"), "guideline_violation")
	third := displayColumn(rowFor(t, view, "$9.05"), "file_size")

	if top < 0 || second != top+2 || third != top+4 {
		t.Errorf("name columns = %d, %d, %d, want steps of 2\n%s", top, second, third, view)
	}
	assertNotContains(t, view, deepCode, "tests.false_green")
}

// rowOrders are the rows from top to bottom, named by their cost, per sort.
func rowOrders() []struct {
	key   screens.SortKey
	desc  bool
	order []string
} {
	return []struct {
		key   screens.SortKey
		desc  bool
		order []string
	}{
		{screens.SortReturns, true, []string{"$40.11", "$11.15", "$33.13", "$21.01", "$15.03", "$9.05", "$2.07", "$17.09"}},
		{screens.SortCost, true, []string{"$40.11", "$33.13", "$11.15", "$21.01", "$17.09", "$15.03", "$9.05", "$2.07"}},
		{screens.SortReworkCost, true, []string{"$21.01", "$17.09", "$15.03", "$9.05", "$2.07", "$40.11", "$33.13", "$11.15"}},
		{screens.SortName, false, []string{"$21.01", "$15.03", "$9.05", "$2.07", "$17.09", "$40.11", "$33.13", "$11.15"}},
	}
}

func TestReasonTree_EverySortReordersSiblingsAndKeepsChildrenUnderTheirParent(t *testing.T) {
	colourOff(t)
	s := reasonsScreen(reasonsRun(), wideW, tallH)

	for _, c := range rowOrders() {
		view := s.View(wideW, tallH)

		if key, desc := activeSort(t, view); key != c.key || desc != c.desc {
			t.Fatalf("sort = %q desc=%v, want %q desc=%v", key, desc, c.key, c.desc)
		}
		assertAppearInOrder(t, view, c.order, true)
		press(s, screens.KeySort)
	}
	if key, _ := activeSort(t, s.View(wideW, tallH)); key != screens.SortReturns {
		t.Errorf("the sort cycle must wrap to returns, got %q", key)
	}
}

func TestReasonTree_EqualFiguresAreOrderedByName(t *testing.T) {
	colourOff(t)
	run := statusRun()
	run.StatusReasons = domain.StatusReasonFigures{Returns: 4, Tree: []domain.StatusReason{
		reasonNode("alpha", 2, 500, 100),
		reasonNode("bravo", 2, 500, 100),
	}}
	s := reasonsScreen(run, wideW, tallH)

	for i := 0; i < 3; i++ {
		assertAppearInOrder(t, s.View(wideW, tallH), []string{"alpha", "bravo"}, true)
		press(s, screens.KeySort)
	}
}

func TestReasonTree_MarksPartialCostsAndListsIncompleteness(t *testing.T) {
	colourOff(t)
	run := reasonsRun()
	n := &run.StatusReasons.Tree[0]
	n.Returns.Totals.Money.Complete = false
	n.Returns.UnpricedModels = []domain.PricingKey{{Model: "model-q"}}
	n.LikelyRework.Totals.Money.Complete = false
	n.LikelyRework.MissingUsage = 1

	row := rowFor(t, reasonsView(run, tableW, tallH), "$21.01")

	for _, want := range []string{"$21.01 (partial)", "$31.02 (partial)", screens.UnpricedMarker, "model-q", screens.MissingUsageLabel} {
		if !strings.Contains(row, want) {
			t.Errorf("row %q must contain %q", row, want)
		}
	}
}

func TestReasonTree_CursorStartsOnTheFirstRowAndMovesWithTheArrowsAndJK(t *testing.T) {
	colourOff(t)
	s := reasonsScreen(reasonsRun(), wideW, tallH)
	assertSelected(t, s.View(wideW, tallH), "$40.11")

	press(s, "down", "j")
	assertSelected(t, s.View(wideW, tallH), "$33.13")

	press(s, "k")
	assertSelected(t, s.View(wideW, tallH), "$11.15")

	press(s, "up", "up")
	assertSelected(t, s.View(wideW, tallH), "$40.11")
}

func TestReasonTree_ScrollsToKeepTheCursorVisible(t *testing.T) {
	colourOff(t)
	const h = 14
	s := reasonsScreen(manyReasonsRun(40), wideW, h)
	assertNotContains(t, s.View(wideW, h), "c40")

	press(s, repeat("down", 40)...)
	view := s.View(wideW, h)

	assertSelected(t, view, "c40")
	assertWithinBounds(t, view, wideW, h)
	press(s, "enter")
	assertContains(t, stripStyling(s.View(wideW, h)), "area.c40")
}

func TestReasonTree_DownPastTheLastRowReachesTheRestOfThePageAndUpReturns(t *testing.T) {
	colourOff(t)
	const h = 14
	s := reasonsScreen(manyReasonsRun(40), wideW, h)

	press(s, repeat("down", 120)...)
	bottom := stripStyling(s.View(wideW, h))
	press(s, repeat("up", 200)...)
	top := stripStyling(s.View(wideW, h))

	assertContains(t, flatText(bottom), noCodesNote)
	assertContains(t, flatText(top), reporterNote)
	assertSelected(t, top, "area")
}

func TestReasonTree_AtEightyColumnsReasonReturnsAndCostStayVisible(t *testing.T) {
	colourOff(t)
	run := reasonsRun()
	run.StatusReasons.Tree[0].Returns.UnpricedModels = []domain.PricingKey{{Model: "a-model-with-a-rather-long-name"}}
	run.StatusReasons.Tree[0].Returns.Totals.Money.Complete = false

	view := reasonsView(run, 80, tallH)

	assertFitsWidth(t, view, 80)
	for _, r := range []struct{ name, returns, cost string }{
		{"implementation", "5", "$21.01"},
		{"guideline_violation", "4", "$15.03"},
		{"file_size", "3", "$9.05"},
		{"false_green", "4", "$33.13"},
	} {
		line := rowFor(t, view, r.cost)
		if !strings.Contains(line, r.name) || !hasToken(line, r.returns) {
			t.Errorf("row %q must show %s with %s returns", line, r.name, r.returns)
		}
	}
}

func TestReasonTree_AtEightyColumnsALongReasonNameIsShortened(t *testing.T) {
	colourOff(t)
	long := "area." + strings.Repeat("very_long_reason_", 8)
	run := statusRun()
	run.StatusReasons = domain.StatusReasonFigures{Returns: 3, Tree: []domain.StatusReason{
		reasonNode("area", 3, 700, 600, reasonNode(long, 3, 650, 550)),
	}}

	view := reasonsView(run, 80, tallH)

	assertFitsWidth(t, view, 80)
	row := rowFor(t, view, "$6.50")
	if !strings.Contains(row, "very_long_reason_") || !hasToken(row, "3") {
		t.Errorf("row %q must keep the start of the reason and its returns", row)
	}
}

func TestReasonTree_NeverExceedsTheTerminal(t *testing.T) {
	colourOff(t)
	for _, width := range []int{120, 80, 60, 40} {
		for _, height := range []int{8, 14, 40} {
			view := reasonsView(reasonsRun(), width, height)

			assertWithinBounds(t, view, width, height)
			if !strings.Contains(view, "v statuses") && width >= 120 {
				t.Errorf("width %d height %d: not on the reasons page\n%s", width, height, view)
			}
		}
	}
}
