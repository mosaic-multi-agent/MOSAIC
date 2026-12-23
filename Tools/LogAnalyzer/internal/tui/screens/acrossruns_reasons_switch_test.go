package screens_test

// Switching between the across-runs tables and the reasons page: default page,
// footer and help entries, enter, sorting and leaving from each page.

import (
	"regexp"
	"strings"
	"testing"

	"mosaic-log-analyzer/internal/tui/screens"
)

func TestAcrossReasons_TablesAreTheDefaultPage(t *testing.T) {
	colourOff(t)

	view := stripStyling(acrossScreen(acrossReasonsReport(), wideW, tallH).View(wideW, tallH))

	assertContains(t, view, acrossRunA, "coder", "$16.00")
	assertNotContains(t, view, "guideline_violation", reporterNote)
}

func TestAcrossReasons_VSwitchesToTheReasonsPage(t *testing.T) {
	colourOff(t)

	view := acrossReasonsView(acrossReasonsReport(), wideW, tallH)

	assertContains(t, view, "guideline_violation", "false_green", "$21.01")
	assertNotContains(t, view, acrossRunA, "$16.00", "Agent types across runs")
}

func TestAcrossReasons_VAgainShowsTheTablesUnchanged(t *testing.T) {
	colourOff(t)
	s := acrossScreen(acrossReasonsReport(), wideW, tallH)
	before := s.View(wideW, tallH)

	press(s, screens.KeyToggleView)
	onReasons := s.View(wideW, tallH)
	press(s, screens.KeySort, "down", screens.KeyToggleView)
	after := s.View(wideW, tallH)

	if onReasons == before {
		t.Fatalf("v must switch away from the tables\n%s", onReasons)
	}
	if after != before {
		t.Errorf("tables changed after a round trip\nbefore:\n%s\nafter:\n%s", before, after)
	}
}

func TestAcrossReasons_VOnTheDetailReturnsToTheTables(t *testing.T) {
	colourOff(t)
	s := acrossReasonsScreen(acrossReasonsReport(), wideW, tallH)
	openDetail(s, rowsAboveDeepCode)
	assertContains(t, stripStyling(s.View(wideW, tallH)), deepCode)

	press(s, screens.KeyToggleView)

	assertContains(t, stripStyling(s.View(wideW, tallH)), acrossRunA, "$16.00")
}

func TestAcrossReasons_FooterNamesTheOtherPageOfV(t *testing.T) {
	colourOff(t)
	s := acrossScreen(acrossReasonsReport(), wideW, tallH)

	tables := footerLine(s.View(wideW, tallH))
	press(s, screens.KeyToggleView)
	tree := footerLine(s.View(wideW, tallH))
	press(s, "enter")
	detail := footerLine(s.View(wideW, tallH))

	if !hasEntry(tables, "v reasons") {
		t.Errorf("footer of the tables %q must list %q", tables, "v reasons")
	}
	for name, line := range map[string]string{"tree": tree, "detail": detail} {
		if !hasEntry(line, "v tables") {
			t.Errorf("footer of the %s %q must list %q", name, line, "v tables")
		}
		// Findings and export are not offered across runs.
		for _, absent := range []string{"e export", "f findings"} {
			if hasEntry(line, absent) {
				t.Errorf("footer of the %s %q must not list %q", name, line, absent)
			}
		}
	}
}

func TestAcrossReasons_ShortHelpNamesTheOtherPage(t *testing.T) {
	s := acrossScreen(acrossReasonsReport(), wideW, tallH)
	tables := s.Help()
	press(s, screens.KeyToggleView)
	tree := s.Help()

	if !strings.Contains(tables, "reasons") {
		t.Errorf("help of the tables %q must name the reasons", tables)
	}
	if !strings.Contains(tree, "tables") {
		t.Errorf("help of the reasons page %q must name the tables", tree)
	}
}

func TestAcrossReasons_HelpOverlayOfTheTablesListsV(t *testing.T) {
	colourOff(t)

	overlay := stripStyling(openOverlay(acrossScreen(acrossReasonsReport(), wideW, tallH), wideW, legendOverlayH))

	if !regexp.MustCompile(`(?mi)^\s*v\s+.*reason`).MatchString(overlay) {
		t.Errorf("help must say that v leads to the reasons\n%s", overlay)
	}
}

func TestAcrossReasons_HelpOverlayOfTheTreeListsVEnterAndSort(t *testing.T) {
	colourOff(t)

	overlay := stripStyling(openOverlay(acrossReasonsScreen(acrossReasonsReport(), wideW, tallH), wideW, legendOverlayH))

	for _, k := range []string{screens.KeyToggleView, "enter", screens.KeySort} {
		if !regexp.MustCompile(`(?m)^\s*` + regexp.QuoteMeta(k) + `\s+\S`).MatchString(overlay) {
			t.Errorf("help of the reasons page must list %q\n%s", k, overlay)
		}
	}
}

func TestAcrossReasons_EveryTreeColumnHasALegendEntry(t *testing.T) {
	colourOff(t)

	overlay := openOverlay(acrossReasonsScreen(acrossReasonsReport(), wideW, tallH), wideW, legendOverlayH)

	described := map[string]bool{}
	for _, g := range columnGroups(overlayGroupsOf(overlay)) {
		for _, e := range g.entries {
			described[e.key] = e.desc != ""
		}
	}
	for _, col := range []string{"reason", "returns", "runs", "cost", "likely rework cost", "flags"} {
		if !described[col] {
			t.Errorf("no legend entry with a description for column %q\n%s", col, stripStyling(overlay))
		}
	}
}

func TestAcrossReasons_EnterOnTheTablesDoesNothing(t *testing.T) {
	colourOff(t)
	s := acrossScreen(acrossReasonsReport(), wideW, tallH)
	before := s.View(wideW, tallH)

	press(s, "enter")

	if after := s.View(wideW, tallH); after != before {
		t.Errorf("enter changed the tables\n%s", after)
	}
}

func TestAcrossReasons_EnterOpensTheSelectedLevel(t *testing.T) {
	colourOff(t)
	s := acrossReasonsScreen(acrossReasonsReport(), wideW, tallH)

	openDetail(s, rowsAboveDeepCode)

	view := stripStyling(s.View(wideW, tallH))
	assertContains(t, view, deepCode, "Reported by agent type")
	assertNotContains(t, view, "false_green")
}

func TestAcrossReasons_EscAndQOnTheDetailReturnToTheSameRow(t *testing.T) {
	colourOff(t)
	for _, key := range []string{"esc", "q"} {
		s := acrossReasonsScreen(acrossReasonsReport(), wideW, tallH)
		openDetail(s, rowsAboveDeepCode)
		assertContains(t, stripStyling(s.View(wideW, tallH)), deepCode)

		press(s, key)

		if s.Back() {
			t.Errorf("%q on the detail must not leave the view", key)
		}
		view := s.View(wideW, tallH)
		assertContains(t, stripStyling(view), "false_green")
		assertSelected(t, view, "file_size")
	}
}

func TestAcrossReasons_EscAndQLeaveTheViewFromTheTree(t *testing.T) {
	colourOff(t)
	for _, key := range []string{"esc", "q"} {
		s := acrossReasonsScreen(acrossReasonsReport(), wideW, tallH)
		assertContains(t, stripStyling(s.View(wideW, tallH)), "false_green")

		press(s, key)

		if !s.Back() {
			t.Errorf("%q on the tree must leave the view", key)
		}
	}
}

func TestAcrossReasons_OSortsTheTreeAndShowsTheSortInTheHeader(t *testing.T) {
	colourOff(t)
	s := acrossReasonsScreen(acrossReasonsReport(), wideW, tallH)

	for _, c := range rowOrders() {
		view := s.View(wideW, tallH)

		if key, desc := activeSort(t, view); key != c.key || desc != c.desc {
			t.Fatalf("sort = %q desc=%v, want %q desc=%v", key, desc, c.key, c.desc)
		}
		assertAppearInOrder(t, view, c.order, true)
		press(s, screens.KeySort)
	}
}
