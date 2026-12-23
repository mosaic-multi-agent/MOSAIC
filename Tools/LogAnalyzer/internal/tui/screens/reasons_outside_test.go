package screens_test

// The parts of the reasons page outside the tree: the three statements, returns
// without a code, badly formatted values, unknown codes and runs without codes.

import (
	"fmt"
	"regexp"
	"strings"
	"testing"

	"mosaic-log-analyzer/internal/domain"
)

const (
	withoutTitle   = "Returns without a code:"
	malformedTitle = "Badly formatted codes:"
	unknownTitle   = "Returns with unknown codes:"
)

// outsideRun has a tree and all three parts below it.
func outsideRun() domain.RunReport {
	run := reasonsRun()
	run.StatusReasons.WithoutCode = withoutCodeFigures()
	run.StatusReasons.Malformed = domain.MalformedReasonCodes{
		Values: []domain.MalformedReasonCode{
			{Text: "7", Returns: 2},
			{Text: "a\nb\x1b", Returns: 1},
			{Text: "tests", Returns: 3},
		},
		Count: 8, Returns: 4, TextNotKept: 2,
	}
	run.StatusReasons.Unknown = domain.UnknownReasonCodes{Returns: 9, Runs: 1}
	return run
}

func assertPattern(t *testing.T, text, pattern string) {
	t.Helper()
	if !regexp.MustCompile(pattern).MatchString(text) {
		t.Errorf("%q does not match %s", text, pattern)
	}
}

func TestReasonsOutside_ThreeStatementsStandAboveTheTree(t *testing.T) {
	colourOff(t)
	for _, width := range []int{wideW, 80} {
		view := reasonsView(reasonsRun(), width, tallH)

		assertFitsWidth(t, view, width)
		assertContains(t, flatText(view), reporterNote, heuristic, overlapNote)
		if lineIndex(view, "agent types and models") > lineIndex(view, "$40.11") {
			t.Errorf("width %d: the statements must stand above the tree\n%s", width, view)
		}
	}
}

func TestReasonsOutside_ReturnsWithoutACodeAreCountedByStatusAndAgentType(t *testing.T) {
	colourOff(t)

	flat := flatText(reasonsView(outsideRun(), wideW, tallH))

	start, end := strings.Index(flat, withoutTitle+" 6"), strings.Index(flat, malformedTitle)
	if start < 0 || end < start {
		t.Fatalf("want %q before %q\n%s", withoutTitle+" 6", malformedTitle, flat)
	}
	part := flat[start:end]
	assertPattern(t, part, `SUCCESS\D{0,20}5\b`)
	assertPattern(t, part, regexp.QuoteMeta("planner")+`\D{0,20}4\b`)
	assertContains(t, part, "no status", "(unknown", noCodesNote)
}

func TestReasonsOutside_BadlyFormattedValuesAreListedQuotedWithTheirReturns(t *testing.T) {
	colourOff(t)

	view := reasonsView(outsideRun(), wideW, tallH)

	assertContains(t, flatText(view), malformedTitle+" 8 in 4 returns", "2 kept only as a number")
	assertPattern(t, rowFor(t, view, `"7"`), `"7"\D*2\b`)
	assertPattern(t, rowFor(t, view, `"tests"`), `"tests"\D*3\b`)
	assertNotContains(t, view, "badly formatted:")
}

func TestReasonsOutside_ControlCharactersShowAsEscapesOnOneLine(t *testing.T) {
	colourOff(t)

	view := reasonsScreen(outsideRun(), wideW, tallH).View(wideW, tallH)

	assertContains(t, view, `"a\nb\x1b"`)
	if strings.Contains(view, "\x1b") {
		t.Errorf("a logged control character reached the terminal: %q", view)
	}
}

func TestReasonsOutside_AVeryLongValueIsShortened(t *testing.T) {
	colourOff(t)
	run := outsideRun()
	run.StatusReasons.Malformed.Values = []domain.MalformedReasonCode{{Text: strings.Repeat("z", 200), Returns: 4}}

	view := reasonsView(run, 80, tallH)

	assertFitsWidth(t, view, 80)
	assertContains(t, view, `"`+strings.Repeat("z", 50), `z…"`)
	assertNotContains(t, view, strings.Repeat("z", 60))
}

func TestReasonsOutside_ValuesFromADigestShowOnlyTheNumbers(t *testing.T) {
	colourOff(t)
	run := reasonsRun()
	run.StatusReasons.Malformed = domain.MalformedReasonCodes{Count: 3, Returns: 2, TextNotKept: 3}

	view := reasonsView(run, wideW, tallH)

	assertContains(t, flatText(view), malformedTitle+" 3 in 2 returns", "3 kept only as a number")
}

func TestReasonsOutside_UnknownCodesAreAFigureOfTheirOwn(t *testing.T) {
	colourOff(t)

	view := reasonsView(outsideRun(), wideW, tallH)

	assertContains(t, flatText(view), withoutTitle+" 6", malformedTitle+" 8", unknownTitle+" 9")
	assertNotContains(t, view, "in 1 runs")
}

func TestReasonsOutside_PartsWithNothingToCountAreLeftOut(t *testing.T) {
	colourOff(t)

	view := reasonsView(reasonsRun(), wideW, tallH)

	assertContains(t, view, "false_green")
	assertNotContains(t, view, withoutTitle, malformedTitle, unknownTitle, "kept only as a number")
}

func TestReasonsOutside_ARunWithoutCodesShowsOneLineInsteadOfTheTree(t *testing.T) {
	colourOff(t)
	run := statusRun()
	run.StatusReasons = domain.StatusReasonFigures{Returns: 6, WithoutCode: withoutCodeFigures()}

	view := reasonsView(run, wideW, tallH)

	assertContains(t, view, noCodesInRun)
	assertNotContains(t, flatText(view), reporterNote, overlapNote, withoutTitle, "likely rework")
	if titles := headerTitles(view, "reason"); titles != nil {
		t.Errorf("no empty table may be shown, got columns %v\n%s", titles, view)
	}
}

func TestReasonsOutside_ARunWithoutCodesStillStatesBadValuesAndUnknownReturns(t *testing.T) {
	colourOff(t)
	run := outsideRun()
	run.StatusReasons.Tree = nil

	view := reasonsView(run, wideW, tallH)

	assertContains(t, flatText(view), noCodesInRun, malformedTitle+" 8 in 4 returns", unknownTitle+" 9")
	assertNotContains(t, view, withoutTitle)
}

func TestReasonsOutside_WithoutATreeEveryLineIsReachableOnAShortTerminal(t *testing.T) {
	colourOff(t)
	const h = 10
	run := outsideRun()
	run.StatusReasons.Tree = nil
	var values []domain.MalformedReasonCode
	for i := 1; i <= 30; i++ {
		values = append(values, domain.MalformedReasonCode{Text: fmt.Sprintf("bad-%02d", i), Returns: 1})
	}
	run.StatusReasons.Malformed.Values = values
	s := reasonsScreen(run, wideW, h)
	assertNotContains(t, stripStyling(s.View(wideW, h)), unknownTitle)

	press(s, repeat("down", 60)...)
	bottom := stripStyling(s.View(wideW, h))
	press(s, repeat("up", 60)...)

	assertContains(t, bottom, unknownTitle+" 9")
	assertContains(t, stripStyling(s.View(wideW, h)), noCodesInRun)
}

func TestReasonsOutside_EnterDoesNothingWhenThereIsNoTree(t *testing.T) {
	colourOff(t)
	s := reasonsScreen(statusRun(), wideW, tallH)
	before := s.View(wideW, tallH)
	assertContains(t, before, noCodesInRun)

	press(s, "enter")

	if after := s.View(wideW, tallH); after != before {
		t.Errorf("enter changed a page without a tree\n%s", after)
	}
}
