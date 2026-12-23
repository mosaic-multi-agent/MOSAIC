package screens_test

// The reason codes line in the head of the Session screen, directly under the
// status line, wrapped rather than cut.

import (
	"strings"
	"testing"

	"mosaic-log-analyzer/internal/domain"
	"mosaic-log-analyzer/internal/tui/screens"
)

// codesSession is the Session screen view of an actor whose dispatch has the codes.
func codesSession(t *testing.T, id string, c domain.StatusReasonCodes, width int) string {
	t.Helper()
	run := withDispatchCodes(sessionRun(), id, c)
	return stripStyling(sessOpenFrom(t, run, id, screens.ScreenContext, width, tallH).View(width, tallH))
}

func TestSessionReasonCodes_EachStateIsShownUnderTheStatusLine(t *testing.T) {
	for _, c := range reasonCases() {
		t.Run(c.name, func(t *testing.T) {
			view := codesSession(t, "builder#1", c.codes, tableW)

			got := strings.TrimSpace(lineAfter(view, "Status:"))
			if want := reasonPrefix + c.text; got != want {
				t.Errorf("the line under the status is %q, want %q\n%s", got, want, view)
			}
		})
	}
}

func TestSessionReasonCodes_NoLineForAReturnWithoutCodes(t *testing.T) {
	view := codesSession(t, "builder#1", noReasonCodes(), tableW)

	assertNotContains(t, view, "Reason codes", unknownCodes)
	assertContains(t, lineAfter(view, "Status:"), "Effort:")
}

func TestSessionReasonCodes_OrchestratorHasNoLine(t *testing.T) {
	run := withDispatchCodes(sessionRun(), "builder#1", codesOf("tests.false_green"))

	view := stripStyling(sessOpenFrom(t, run, "orchestrator", screens.ScreenContext, tableW, tallH).View(tableW, tallH))

	assertNotContains(t, view, "Reason codes")
	assertContains(t, lineAfter(view, "Status:"), "Effort:")
}

func TestSessionReasonCodes_ManyCodesAreWrappedNotCut(t *testing.T) {
	view := codesSession(t, "builder#1", codesOf(longCodes...), 80)

	assertWithinBounds(t, view, 80, tallH)
	assertContains(t, lineAfter(view, "Status:"), reasonPrefix+longCodes[0])
	assertContains(t, view, longCodes...)
}

func TestSessionReasonCodes_ValueOfSixtyCellsIsKeptWhole(t *testing.T) {
	value := strings.Repeat("a", 60)

	view := codesSession(t, "builder#1", malformedOf(value), tableW)

	assertContains(t, view, `"`+value+`"`)
}

func TestSessionReasonCodes_LongerValueIsCutWithTheQuoteAfterTheEllipsis(t *testing.T) {
	view := codesSession(t, "builder#1", malformedOf(strings.Repeat("a", 100), "next"), tableW)

	assertContains(t, view, `"`+strings.Repeat("a", 59)+`…", "next"`)
	assertNotContains(t, view, strings.Repeat("a", 60))
}

// The limit is measured on the escaped text: 40 line breaks take 80 cells.
func TestSessionReasonCodes_EscapedValueIsCutAfterEscaping(t *testing.T) {
	view := codesSession(t, "builder#1", malformedOf("x"+strings.Repeat("\n", 40)+"end"), tableW)

	line := lineAfter(view, "Status:")
	assertContains(t, line, `"x\n\n`, `…"`)
	assertNotContains(t, view, "end\"", strings.Repeat(`\n`, 30))
}

func TestSessionReasonCodes_ControlCharactersStayOnOneLine(t *testing.T) {
	view := codesSession(t, "builder#1", malformedOf("a\nb\tc\rd\x1b[31m"), tableW)

	got := strings.TrimSpace(lineAfter(view, "Status:"))
	if want := reasonPrefix + `badly formatted: "a\nb\tc\rd\x1b[31m"`; got != want {
		t.Errorf("the line under the status is %q, want %q\n%s", got, want, view)
	}
}

// Only control characters are escaped; quotes, backslashes and printable
// non-ASCII text stay as written.
func TestSessionReasonCodes_OtherCharactersAreShownAsWritten(t *testing.T) {
	value := "a\"b\\c\u00e9"

	view := codesSession(t, "builder#1", malformedOf(value), tableW)

	got := strings.TrimSpace(lineAfter(view, "Status:"))
	if want := reasonPrefix + `badly formatted: "` + value + `"`; got != want {
		t.Errorf("the line under the status is %q, want %q\n%s", got, want, view)
	}
}

// The limit is in cells: each of these characters takes two, so 29 of them and
// the ellipsis are all that fit.
func TestSessionReasonCodes_DoubleWidthValueIsCutByCells(t *testing.T) {
	const wide = "\u4e16"

	view := codesSession(t, "builder#1", malformedOf(strings.Repeat(wide, 40)), tableW)

	assertContains(t, view, `"`+strings.Repeat(wide, 29)+`…"`)
	assertNotContains(t, view, strings.Repeat(wide, 30))
}

func TestSessionReasonCodes_OpenInvocationHasNoLine(t *testing.T) {
	run := withDispatch(sessionRun(), "builder#1", func(d *domain.Dispatch) {
		d.Invocation.State = domain.InvocationOpen
		d.Invocation.EndEvents = 0
		d.Invocation.ReasonCodes = domain.StatusReasonCodes{}
	})

	view := stripStyling(sessOpenFrom(t, run, "builder#1", screens.ScreenContext, tableW, tallH).View(tableW, tallH))

	assertNotContains(t, view, "Reason codes", unknownCodes)
	assertContains(t, lineAfter(view, "Status:"), "Effort:")
}
