package screens_test

// The reason code breakdown under the status rows of the by-status tables: what
// is listed under which status, in which order and style, and how the help
// overlay explains it.

import (
	"regexp"
	"strings"
	"testing"

	tuicommon "mosaic-common/tui"

	"mosaic-log-analyzer/internal/domain"
	"mosaic-log-analyzer/internal/tui/screens"
)

const reasonGroupTitle = "Reason codes under a status"

func TestStatusReasons_EveryTableListsTheCountsOfItsOwnStatuses(t *testing.T) {
	colourOff(t)

	view := statusView(reasonedStatusRun(), wideW, tallH)

	assertBreakdowns(t, view, reasonedRows())
}

func TestStatusReasons_ProblemCountsOfZeroAreNotListed(t *testing.T) {
	colourOff(t)
	run := statusRun()
	run.ByStatus.Run[0].Reasons = reasonCounts(0, 0, codeCount("plan.unclear", 1))

	view := statusView(run, wideW, tallH)

	assertBreakdowns(t, view, map[string][]string{"$12.34": {"1 plan.unclear"}, "$2.50": nil, "$7.07": nil})
	assertNotContains(t, view, "badly formatted", "codes unknown")
}

func TestStatusReasons_CountsStartAtLeastFourCellsInAndAreRightAligned(t *testing.T) {
	colourOff(t)
	view := stripStyling(statusView(reasonedStatusRun(), wideW, tallH))

	short := firstLineMatching(view, `tests\.false_green`)
	long := firstLineMatching(view, `1,204`)

	form := regexp.MustCompile(`^ {4,}(\d[\d,]*)  \S`)
	a, b := form.FindStringSubmatchIndex(short), form.FindStringSubmatchIndex(long)
	if a == nil || b == nil {
		t.Fatalf("breakdown lines must read indent, count, two blanks, label: %q and %q", short, long)
	}
	if a[3] != b[3] {
		t.Errorf("counts of one status must end in one column: %q and %q", short, long)
	}
}

func TestStatusReasons_LinesStayUnderTheirStatusInEverySortOrder(t *testing.T) {
	colourOff(t)
	s := screens.NewStatusScreen(reasonedStatusRun(), tableW, tallH, paletteStyles())

	for range 3 {
		view := s.View(tableW, tallH)
		key, _ := activeSort(t, view)
		t.Run(string(key), func(t *testing.T) {
			assertBreakdowns(t, view, reasonedRows())
		})
		press(s, screens.KeySort)
	}
}

// assertLabelInRole fails unless label sits inside a span opened with role. The
// span may cover the whole line, so other text may stand before the label in it.
func assertLabelInRole(t *testing.T, rawLine, label string, role tuicommon.StyleRole) {
	t.Helper()
	re := regexp.MustCompile(regexp.QuoteMeta(rolePrefix(role)) + `[^\x1b]*` + regexp.QuoteMeta(label))
	if !re.MatchString(rawLine) {
		t.Errorf("%q must be drawn in role %q: %q", label, role, rawLine)
	}
}

func TestStatusReasons_ProblemLinesAreDrawnAsWarningAndMuted(t *testing.T) {
	colourOn(t)

	view := statusView(reasonedStatusRun(), wideW, tallH)

	assertLabelInRole(t, rawLineWith(t, view, "(badly formatted)"), "(badly formatted)", tuicommon.RoleSignalWarning)
	assertLabelInRole(t, rawLineWith(t, view, "(codes unknown)"), "(codes unknown)", tuicommon.RoleSignalMuted)
}

func TestStatusReasons_CodeLinesAreNotDrawnAsWarningOrMuted(t *testing.T) {
	colourOn(t)

	view := statusView(reasonedStatusRun(), wideW, tallH)

	line := rawLineWith(t, view, "tests.false_green")
	for _, role := range []tuicommon.StyleRole{tuicommon.RoleSignalWarning, tuicommon.RoleSignalMuted} {
		if strings.Contains(line, rolePrefix(role)) {
			t.Errorf("a code line must not be drawn in role %q: %q", role, line)
		}
	}
}

// reasonLegend is the reason code group of the overlay, with the positions of it,
// the screen's own keys and the column group among the overlay groups.
func reasonLegend(t *testing.T, overlay string) (entries map[string]string, screen, reasons, columns int) {
	t.Helper()
	screen, reasons, columns = -1, -1, -1
	entries = map[string]string{}
	for i, g := range overlayGroupsOf(overlay) {
		switch g.title {
		case "This screen":
			screen = i
		case "Columns":
			columns = i
		case reasonGroupTitle:
			reasons = i
			last := ""
			for _, e := range g.entries {
				if e.desc == "" { // a description wrapped onto a further line
					entries[last] += " " + strings.ToLower(e.key)
					continue
				}
				last = e.key
				entries[last] = strings.ToLower(e.desc)
			}
		}
	}
	if reasons < 0 {
		t.Fatalf("the overlay has no %q group\n%s", reasonGroupTitle, stripStyling(overlay))
	}
	return entries, screen, reasons, columns
}

func statusOverlay(t *testing.T, run domain.RunReport) string {
	t.Helper()
	colourOff(t)
	return openOverlay(screens.NewStatusScreen(run, headerW, legendOverlayH, paletteStyles()), headerW, legendOverlayH)
}

func TestStatusReasons_HelpExplainsTheNumbersAndBothProblemLabels(t *testing.T) {
	entries, _, _, _ := reasonLegend(t, statusOverlay(t, reasonedStatusRun()))

	wants := map[string][]string{
		"number":            {`dispatch`, `more than|several`},
		"(badly formatted)": {`dispatch`, `format`},
		"(codes unknown)":   {`dispatch`, `log|cannot`, `no code|without (a )?code`},
	}
	for key, patterns := range wants {
		for _, p := range patterns {
			if !regexp.MustCompile(p).MatchString(entries[key]) {
				t.Errorf("entry %q must say something matching %q, got %q", key, p, entries[key])
			}
		}
	}
}

func TestStatusReasons_HelpPutsTheBreakdownBetweenTheScreenKeysAndTheColumns(t *testing.T) {
	overlay := statusOverlay(t, reasonedStatusRun())

	_, screen, reasons, columns := reasonLegend(t, overlay)

	if !(screen >= 0 && screen < reasons && reasons < columns) {
		t.Errorf("group order is this screen %d, reason codes %d, columns %d\n%s", screen, reasons, columns, stripStyling(overlay))
	}
}

func TestStatusReasons_HelpOfTheColumnsHasNoFlagsEntry(t *testing.T) {
	overlay := statusOverlay(t, statusRun())

	keys := []string{}
	for _, g := range columnGroups(overlayGroupsOf(overlay)) {
		for _, e := range g.entries {
			if e.key != "" {
				keys = append(keys, e.key)
			}
		}
	}

	want := "status|dispatches|dispatch share|cost|cost share"
	if got := strings.Join(keys, "|"); got != want {
		t.Errorf("column legend lists %q, want %q", got, want)
	}
}

func TestStatusReasons_HelpOfTheReasonsPageHasNoBreakdownGroup(t *testing.T) {
	colourOff(t)
	s := reasonsScreen(reasonsRun(), headerW, legendOverlayH)

	overlay := openOverlay(s, headerW, legendOverlayH)

	assertNotContains(t, stripStyling(overlay), reasonGroupTitle)
}
