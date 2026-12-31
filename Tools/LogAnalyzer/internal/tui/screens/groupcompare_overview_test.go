package screens_test

// The overview page of the group comparison: one row per agent type, the SUCCESS
// percentage and number of dispatches per group, and opening a type.

import (
	"fmt"
	"testing"

	"mosaic-log-analyzer/internal/domain"
	"mosaic-log-analyzer/internal/tui/screens"
)

var (
	gcsSuccessOnly    = []string{"SUCCESS"}
	gcsSuccessBlocked = []string{"SUCCESS", "BLOCKED"}
)

// gcsOverviewCase holds two groups. "coder" has dispatches without a status, so
// its share of returns differs from its share of all dispatches. "planner" is
// missing from the second group, "reviewer" returned nothing in the second and
// never SUCCESS in the first.
func gcsOverviewCase() domain.GroupComparison {
	codes := gcsSuccessBlocked
	return gcsComparison([]string{"Alpha", "Bravo"},
		gcsType("coder", codes,
			gcsIn(codes, 3, gcsOutcomes{codes: []domain.StatusCount{returned("SUCCESS", 30), returned("BLOCKED", 10)}, noStatus: 2}),
			gcsIn(codes, 2, gcsEnded(returned("SUCCESS", 12), returned("BLOCKED", 8)))),
		gcsType("planner", gcsSuccessOnly,
			gcsIn(gcsSuccessOnly, 1, gcsEnded(returned("SUCCESS", 5))),
			domain.AgentTypeInGroup{}),
		gcsType("reviewer", []string{"BLOCKED"},
			gcsIn([]string{"BLOCKED"}, 1, gcsEnded(returned("BLOCKED", 7))),
			gcsIn([]string{"BLOCKED"}, 1, gcsOutcomes{noStatus: 4, open: 2})),
		gcsType("", gcsSuccessOnly,
			gcsIn(gcsSuccessOnly, 1, gcsEnded(returned("SUCCESS", 1), returned("BLOCKED", 199))),
			gcsIn(gcsSuccessOnly, 1, gcsEnded(returned("SUCCESS", 3)))),
	)
}

func gcsOverview() string {
	return gcsView(gcsScreen(gcsOverviewCase(), wideW, tallH), wideW, tallH)
}

func TestGroupCompare_HasItsIDAndDoesNotAskToLeaveAtFirst(t *testing.T) {
	s := gcsScreen(gcsOverviewCase(), wideW, tallH)

	if s.ID() != screens.ScreenGroupCompare {
		t.Errorf("ID = %q, want %q", s.ID(), screens.ScreenGroupCompare)
	}
	if s.Back() {
		t.Error("a new screen must not ask to leave")
	}
	if id, ok := s.Requested(); ok {
		t.Errorf("requested view %q, want none", id)
	}
}

func TestGroupCompareOverview_EachTypeHasOneCellPerGroupWithShareAndDispatches(t *testing.T) {
	colourOff(t)
	view := gcsOverview()

	cases := map[string][][]string{
		"coder":                  {cell("75%", "42"), cell("60%", "20")},
		"planner":                {cell("100%", "5"), cell("missing")},
		"reviewer":               {cell("0%", "7"), cell(screens.AbsentMarker, "6")},
		screens.UnknownTypeLabel: {cell("<1%", "200"), cell("100%", "3")},
	}
	for agentType, cells := range cases {
		t.Run(agentType, func(t *testing.T) {
			assertCells(t, rowFor(t, view, agentType), cells...)
		})
	}
}

func TestGroupCompareOverview_HasOneColumnHeadingPerGroupAndNoOtherFigures(t *testing.T) {
	colourOff(t)
	view := gcsOverview()

	heading := rowFor(t, view, "Alpha")
	assertContains(t, heading, "1", "Alpha", "2", "Bravo")
	assertNotContains(t, view, "BLOCKED", "$", "rework", "tokens")
}

func TestGroupCompare_EnterOpensTheHighlightedTypeAndEscReturnsToItsRow(t *testing.T) {
	colourOff(t)
	s := gcsScreen(gcsOverviewCase(), wideW, gcsHigh)
	s.View(wideW, gcsHigh)

	press(s, "down", "enter")
	detail := gcsView(s, wideW, gcsHigh)
	assertContains(t, detail, "planner")
	assertNotContains(t, detail, "coder", "reviewer")

	press(s, "esc")
	if s.Back() {
		t.Fatal("esc on the detail page must return to the overview, not leave")
	}
	overview := gcsView(s, wideW, gcsHigh)
	assertContains(t, overview, "coder", "planner", "reviewer")

	press(s, "enter")
	again := gcsView(s, wideW, gcsHigh)
	assertContains(t, again, "planner")
	assertNotContains(t, again, "coder", "reviewer")
}

func TestGroupCompare_EscOnTheOverviewAsksToLeaveAndResetClearsIt(t *testing.T) {
	s := gcsScreen(gcsOverviewCase(), wideW, tallH)

	press(s, "esc")
	if !s.Back() {
		t.Fatal("esc on the overview must ask to leave")
	}
	s.Reset()
	if s.Back() {
		t.Error("Reset must clear the request to leave")
	}
}

func TestGroupCompare_ReturningKeepsARowFarDownTheList(t *testing.T) {
	colourOff(t)
	s := gcsScreen(gcsManyTypes(40), 80, 14)
	s.View(80, 14)
	press(s, repeat("down", 30)...)
	s.View(80, 14)

	assertOpened := func() {
		t.Helper()
		detail := gcsView(s, 80, 14)
		assertContains(t, detail, gcsTypeName(30))
		assertNotContains(t, detail, gcsTypeName(29), gcsTypeName(31))
	}

	press(s, "enter")
	assertOpened()
	press(s, "esc")

	if s.Back() {
		t.Fatal("esc on the detail page must return to the overview, not leave")
	}
	assertContains(t, gcsView(s, 80, 14), gcsTypeName(30))
	press(s, "enter")
	assertOpened()
}

func gcsTypeName(i int) string { return fmt.Sprintf("kind-%c%c", 'a'+i/26, 'a'+i%26) }

func gcsManyTypes(n int) domain.GroupComparison {
	var types []domain.ComparedAgentType
	for i := range n {
		types = append(types, gcsType(gcsTypeName(i), gcsSuccessOnly,
			gcsIn(gcsSuccessOnly, 1, gcsEnded(returned("SUCCESS", 2))),
			gcsIn(gcsSuccessOnly, 1, gcsEnded(returned("SUCCESS", 3)))))
	}
	return gcsComparison([]string{"Alpha", "Bravo"}, types...)
}

func TestGroupCompare_GroupsWithoutAnyTypeDrawAndIgnoreEnter(t *testing.T) {
	colourOff(t)
	s := gcsScreen(gcsComparison([]string{"Alpha", "Bravo"}), wideW, tallH)
	s.View(wideW, tallH)

	press(s, "down", "enter")

	view := gcsView(s, wideW, tallH)
	assertContains(t, view, "Alpha", "Bravo")
	press(s, "esc")
	if !s.Back() {
		t.Error("esc must leave from the empty overview")
	}
}
