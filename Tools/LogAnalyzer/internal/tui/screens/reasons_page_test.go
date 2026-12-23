package screens_test

// Switching between the status tables and the reasons page: default page, the
// footer and help entries, legends, other view keys and leaving the view.

import (
	"regexp"
	"strings"
	"testing"

	"mosaic-log-analyzer/internal/tui/screens"
)

func TestReasonsPage_StatusTablesAreTheDefaultPage(t *testing.T) {
	colourOff(t)

	view := statusView(reasonsRun(), wideW, tallH)

	assertContains(t, view, "$12.34", "SUCCESS")
	assertNotContains(t, view, "guideline_violation", reporterNote)
}

func TestReasonsPage_VSwitchesToTheReasonsPage(t *testing.T) {
	colourOff(t)

	view := reasonsView(reasonsRun(), wideW, tallH)

	assertContains(t, view, "guideline_violation", "false_green", "$21.01")
	assertNotContains(t, view, "$12.34", "WEIRD_CODE")
}

func TestReasonsPage_VAgainShowsTheStatusTablesUnchanged(t *testing.T) {
	colourOff(t)
	s := screens.NewStatusScreen(reasonsRun(), wideW, tallH, paletteStyles())
	before := s.View(wideW, tallH)

	press(s, screens.KeyToggleView)
	onReasons := s.View(wideW, tallH)
	press(s, screens.KeyToggleView)
	after := s.View(wideW, tallH)

	if onReasons == before {
		t.Fatalf("v must switch away from the status tables\n%s", onReasons)
	}
	if after != before {
		t.Errorf("status tables changed after a round trip\nbefore:\n%s\nafter:\n%s", before, after)
	}
}

func TestReasonsPage_FooterNamesTheOtherPageOfV(t *testing.T) {
	colourOff(t)
	s := screens.NewStatusScreen(reasonsRun(), wideW, tallH, paletteStyles())

	tables := footerLine(s.View(wideW, tallH))
	press(s, screens.KeyToggleView)
	reasons := footerLine(s.View(wideW, tallH))

	if !hasEntry(tables, "v reasons") {
		t.Errorf("footer of the tables %q must list %q", tables, "v reasons")
	}
	if !hasEntry(reasons, "v statuses") {
		t.Errorf("footer of the reasons page %q must list %q", reasons, "v statuses")
	}
}

func reasonsOverlay(s screens.Screen) string {
	return strings.Join(overlayLines(openOverlay(s, wideW, legendOverlayH)), "\n")
}

func TestReasonsPage_HelpOfTheTablesListsV(t *testing.T) {
	colourOff(t)
	s := screens.NewStatusScreen(reasonsRun(), wideW, tallH, paletteStyles())

	overlay := reasonsOverlay(s)

	if !regexp.MustCompile(`(?mi)^\s+v\s+.*reason`).MatchString(overlay) {
		t.Errorf("help must say that v leads to the reasons\n%s", overlay)
	}
}

func TestReasonsPage_HelpOfTheTreeListsVEnterAndSort(t *testing.T) {
	colourOff(t)

	overlay := reasonsOverlay(reasonsScreen(reasonsRun(), wideW, tallH))

	for _, k := range []string{screens.KeyToggleView, "enter", screens.KeySort} {
		if !regexp.MustCompile(`(?m)^\s+` + regexp.QuoteMeta(k) + `\s+\S`).MatchString(overlay) {
			t.Errorf("help of the reasons page must list %q\n%s", k, overlay)
		}
	}
}

func TestReasonsPage_EveryTreeColumnHasALegendEntry(t *testing.T) {
	colourOff(t)
	s := reasonsScreen(reasonsRun(), wideW, tallH)

	overlay := openOverlay(s, wideW, legendOverlayH)

	described := map[string]bool{}
	for _, g := range columnGroups(overlayGroupsOf(overlay)) {
		for _, e := range g.entries {
			described[e.key] = e.desc != ""
		}
	}
	for _, col := range []string{"reason", "returns", "cost", "likely rework cost", "flags"} {
		if !described[col] {
			t.Errorf("no legend entry with a description for column %q\n%s", col, stripStyling(overlay))
		}
	}
}

func TestReasonsPage_EscAndQLeaveTheViewFromTheTree(t *testing.T) {
	colourOff(t)
	for _, key := range []string{"esc", "q"} {
		s := reasonsScreen(reasonsRun(), wideW, tallH)
		assertContains(t, stripStyling(s.View(wideW, tallH)), "false_green")

		press(s, key)

		if !s.Back() {
			t.Errorf("%q on the tree must leave the view", key)
		}
	}
}

func TestReasonsPage_ViewKeysRequestTheOtherViews(t *testing.T) {
	colourOff(t)
	s := reasonsScreen(reasonsRun(), wideW, tallH)
	assertContains(t, stripStyling(s.View(wideW, tallH)), "false_green")

	press(s, screens.KeyViewAgentTypes)

	if id, ok := s.Requested(); !ok || id != screens.ScreenAgentTypes {
		t.Errorf("Requested() = %q, %v, want the by-type view", id, ok)
	}
}

func TestReasonsPage_RunWithoutInvocationsShowsTheSameLineAsTheTables(t *testing.T) {
	colourOff(t)
	s := reasonsScreen(overviewRun(), wideW, tallH)

	view := s.View(wideW, tallH)

	assertContains(t, view, "No subagent invocations in this run.")
	if line := footerLine(view); !hasEntry(line, "v statuses") {
		t.Errorf("footer %q must show that the reasons page is open", line)
	}
}
