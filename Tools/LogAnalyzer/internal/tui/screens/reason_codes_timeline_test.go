package screens_test

// Reason codes in the Timeline: the fourth line of the Gantt's detail strip
// shows them, the list version does not.

import (
	"strings"
	"testing"

	"mosaic-log-analyzer/internal/tui/screens"
)

// stripFourth is the line below the three strip lines of the cursor's invocation.
func stripFourth(t *testing.T, view, id, typ string) string {
	t.Helper()
	block := stripBlock(t, view, id, typ, "", "")
	return strings.TrimSpace(lineAfter(view, block[2]))
}

func TestGanttReasonCodes_EachStateIsTheFourthStripLine(t *testing.T) {
	for _, c := range reasonCases() {
		t.Run(c.name, func(t *testing.T) {
			run := withTimelineCodes(timelineRun(), "solo#1", c.codes)

			view := timelineView(t, run, wideW, tallH)

			if got, want := stripFourth(t, view, "solo#1", "planner"), reasonPrefix+c.text; got != want {
				t.Errorf("fourth strip line is %q, want %q\n%s", got, want, view)
			}
		})
	}
}

func TestGanttReasonCodes_FourthLineFollowsTheCursorAndKeepsTheHeight(t *testing.T) {
	run := withTimelineCodes(timelineRun(), "alpha#2", codesOf("tests.false_green"))
	s := openTimeline(t, run, wideW, tallH)
	first := s.View(wideW, tallH)

	press(s, "down")
	second := s.View(wideW, tallH)

	if got := stripFourth(t, first, "solo#1", "planner"); got != "" {
		t.Errorf("an invocation without codes has a blank fourth line, got %q", got)
	}
	assertContains(t, stripFourth(t, second, "alpha#2", "coder"), reasonPrefix+"tests.false_green")
	if lineCount(first) != lineCount(second) {
		t.Errorf("the view has %d and %d lines, want the strip to keep its height", lineCount(first), lineCount(second))
	}
}

func TestGanttReasonCodes_OpenInvocationHasNoCodesText(t *testing.T) {
	run := withTimelineCodes(timelineRun(), "solo#1", codesOf("tests.false_green"))
	s := openTimeline(t, run, wideW, tallH)

	press(s, repeat("down", 3)...)
	view := s.View(wideW, tallH)

	if got := stripFourth(t, view, "rev#4", "reviewer"); got != "" {
		t.Errorf("an open invocation has a blank fourth line, got %q", got)
	}
}

func TestGanttReasonCodes_LongTextIsCutToTheWidth(t *testing.T) {
	run := withTimelineCodes(timelineRun(), "solo#1", codesOf(longCodes...))

	view := timelineView(t, run, 80, tallH)

	assertWithinBounds(t, view, 80, tallH)
	assertContains(t, stripFourth(t, view, "solo#1", "planner"), reasonPrefix+longCodes[0])
	assertNotContains(t, view, longCodes[3])
}

func TestGanttReasonCodes_ShortTerminalStillShowsTheStripAfterScrolling(t *testing.T) {
	run := withTimelineCodes(manyTimelineRun(30), "step-30", codesOf("tests.false_green"))
	s := openTimeline(t, run, wideW, 20)

	press(s, repeat("down", 29)...)
	view := s.View(wideW, 20)

	assertWithinBounds(t, view, wideW, 20)
	assertContains(t, view, reasonPrefix+"tests.false_green")
}

func TestTimelineListReasonCodes_NoColumnOrCodeText(t *testing.T) {
	colourOff(t)
	for _, c := range absenceCases() {
		t.Run(c.name, func(t *testing.T) {
			run := withTimelineCodes(timelineRun(), "solo#1", c.codes)

			view := listView(t, run, codesW, tallH)

			assertContains(t, rowFor(t, invocationsTable(view), "solo#1"), "SUCCESS")
			assertNoReasonText(t, view, c.text)
			if titles := headerTitles(view, "instance"); hasTitle(titles, reasonColumn) {
				t.Errorf("the list must have no %q column: %q", reasonColumn, titles)
			}
		})
	}
}

func TestTimelineListReasonCodes_LooksTheSameAsWithoutCodesAtAnyWidth(t *testing.T) {
	colourOff(t)
	for _, c := range absenceCases() {
		t.Run(c.name, func(t *testing.T) {
			for _, width := range tableWidths {
				plain := listView(t, timelineRun(), width, tallH)
				run := withTimelineCodes(timelineRun(), "solo#1", c.codes)

				view := listView(t, run, width, tallH)

				if view != plain {
					t.Errorf("width %d: the codes change the view\nwith codes:\n%s\nwithout:\n%s", width, view, plain)
				}
			}
		})
	}
}

func TestTimelineListReasonCodes_LegendHasNoEntry(t *testing.T) {
	colourOff(t)
	run := withTimelineCodes(timelineRun(), "solo#1", codesOf("tests.false_green"))
	s := screens.NewTimelineScreen(run, headerW, legendOverlayH, paletteStyles())
	press(s, screens.KeyToggleView)

	overlay := openOverlay(s, headerW, legendOverlayH)

	assertNoReasonLegend(t, overlay)
}
