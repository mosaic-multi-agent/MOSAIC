package screens_test

// The table of dispatches, in the Dispatches view and in the drill-down of By
// type, shows no reason codes.

import (
	"testing"

	"mosaic-log-analyzer/internal/domain"
	"mosaic-log-analyzer/internal/tui/screens"
)

// codesW is wide enough for every column of a table.
const codesW = 320

// tableWidths run from every column shown down to most of them dropped.
var tableWidths = []int{codesW, 240, 200, 160, 140, 120, 100, 80, 60, 50}

func TestDispatchReasonCodes_NoColumnOrCodeTextOnDispatches(t *testing.T) {
	colourOff(t)
	for _, c := range absenceCases() {
		t.Run(c.name, func(t *testing.T) {
			run := withDispatchCodes(dispatchRun(), "builder#1", c.codes)

			view := dispatchesView(run, codesW, tallH)

			assertContains(t, rowFor(t, view, "builder#1"), "SUCCESS", "$3.17")
			assertNoReasonText(t, view, c.text)
			if titles := headerTitles(view, "instance"); hasTitle(titles, reasonColumn) {
				t.Errorf("the table must have no %q column: %q", reasonColumn, titles)
			}
		})
	}
}

func TestDispatchReasonCodes_DispatchesLookTheSameAsWithoutCodesAtAnyWidth(t *testing.T) {
	colourOff(t)
	for _, c := range absenceCases() {
		t.Run(c.name, func(t *testing.T) {
			for _, width := range tableWidths {
				plain := dispatchesView(dispatchRun(), width, tallH)
				run := withDispatchCodes(dispatchRun(), "builder#1", c.codes)

				view := dispatchesView(run, width, tallH)

				if view != plain {
					t.Errorf("width %d: the codes change the view\nwith codes:\n%s\nwithout:\n%s", width, view, plain)
				}
			}
		})
	}
}

func TestDispatchReasonCodes_DrillDownLooksTheSameAsWithoutCodes(t *testing.T) {
	colourOff(t)
	for _, c := range absenceCases() {
		t.Run(c.name, func(t *testing.T) {
			for _, width := range tableWidths {
				plain := drillDownView(dispatchRun(), width)
				run := withDispatchCodes(dispatchRun(), "builder#1", c.codes)

				view := drillDownView(run, width)

				assertNoReasonText(t, view, c.text)
				if view != plain {
					t.Errorf("width %d: the codes change the view\nwith codes:\n%s\nwithout:\n%s", width, view, plain)
				}
			}
		})
	}
}

func TestDispatchReasonCodes_DispatchesLegendHasNoEntry(t *testing.T) {
	colourOff(t)
	run := withDispatchCodes(dispatchRun(), "builder#1", codesOf("tests.false_green"))
	s := screens.NewRunDetailScreen(run, headerW, legendOverlayH, paletteStyles())

	overlay := openOverlay(s, headerW, legendOverlayH)

	assertNoReasonLegend(t, overlay)
}

func TestDispatchReasonCodes_DrillDownLegendHasNoEntry(t *testing.T) {
	colourOff(t)
	run := withDispatchCodes(dispatchRun(), "builder#1", codesOf("tests.false_green"))
	s := screens.NewAgentTypesScreen(run, headerW, legendOverlayH, paletteStyles())
	press(s, "enter")

	overlay := openOverlay(s, headerW, legendOverlayH)

	assertNoReasonLegend(t, overlay)
}

// drillDownView is the drill-down of the most expensive type, builder.
func drillDownView(run domain.RunReport, width int) string {
	s := screens.NewAgentTypesScreen(run, width, tallH, paletteStyles())
	press(s, "enter")
	return s.View(width, tallH)
}

// assertNoReasonText fails when the view holds the column title, the text of the
// codes or any other fragment that only reason codes would put there.
func assertNoReasonText(t *testing.T, view, text string) {
	t.Helper()
	assertNotContains(t, view, reasonColumn, text)
	assertNotContains(t, view, reasonTexts...)
}

// assertNoReasonLegend fails when a column group of the overlay has an entry for
// reason codes, or when the overlay has no column entries to look through.
func assertNoReasonLegend(t *testing.T, overlay string) {
	t.Helper()
	entries := 0
	for _, g := range columnGroups(overlayGroupsOf(overlay)) {
		for _, e := range g.entries {
			entries++
			if e.key == reasonColumn {
				t.Errorf("the legend must have no %q entry\n%s", reasonColumn, stripStyling(overlay))
			}
		}
	}
	if entries == 0 {
		t.Errorf("the overlay has no column legend\n%s", stripStyling(overlay))
	}
}
