package screens_test

// Every reason code and count is readable at every width and reachable by
// scrolling, and the breakdown leaves the column layout of the tables alone.

import (
	"fmt"
	"strings"
	"testing"

	"mosaic-log-analyzer/internal/domain"
	"mosaic-log-analyzer/internal/tui/screens"
)

// breakdownH is tall enough for every line at the narrowest widths.
const breakdownH = 400

var longReasonCode = "area." + strings.Repeat("very_long_reason_", 8) + "end"

// longReasonRun is one agent type with one status that reports a long code, a
// short one and both problem counts.
func longReasonRun() domain.RunReport {
	g := statusGroup(domain.StatusReported, "SUCCESS", 2000, 707)
	g.Reasons = reasonCounts(3, 1204, codeCount(longReasonCode, 7), codeCount("zz.short", 2))
	run := overviewRun()
	run.ByStatus = domain.StatusBreakdown{ByAgentType: []domain.AgentTypeStatus{
		{AgentType: "builder", Groups: []domain.StatusGroup{g}},
	}}
	return run
}

// manyCodes are n codes with one dispatch each, ascending.
func manyCodes(n int) []domain.ReasonCodeCount {
	var out []domain.ReasonCodeCount
	for i := 1; i <= n; i++ {
		out = append(out, codeCount(fmt.Sprintf("cat.code_%02d", i), 1))
	}
	return out
}

func manyCodesRun(n int) domain.RunReport {
	run := statusRun()
	run.ByStatus.ByAgentType[0].Groups[0].Reasons = reasonCounts(0, 0, manyCodes(n)...)
	return run
}

func TestStatusReasons_LongCodesAreWrappedExactlyAtEveryWidthFromTwentyCells(t *testing.T) {
	colourOff(t)
	want := []breakdownEntry{
		{"7", longReasonCode}, {"2", "zz.short"}, {"3", "(badlyformatted)"}, {"1,204", "(codesunknown)"},
	}

	for width := 20; width <= 160; width++ {
		view := statusView(longReasonRun(), width, breakdownH)

		assertFitsWidth(t, view, width)
		got, _ := breakdownEntries(view)
		if fmt.Sprint(got) != fmt.Sprint(want) {
			t.Fatalf("width %d: entries read %q, want %q\n%s", width, got, want, stripStyling(view))
		}
	}
}

func TestStatusReasons_NoLineExceedsAVeryNarrowTerminal(t *testing.T) {
	colourOff(t)

	for width := 1; width < 20; width++ {
		assertFitsWidth(t, statusView(longReasonRun(), width, breakdownH), width)
	}
}

func TestStatusReasons_ManyCodesAreAllListedAtWideAndNarrowWidths(t *testing.T) {
	colourOff(t)

	for _, width := range []int{tableW, 120, 80, 60, 40, 30} {
		view := statusView(manyCodesRun(40), width, breakdownH)

		got, _ := breakdownEntries(view)
		if len(got) != 40 {
			t.Fatalf("width %d: %d codes listed, want 40\n%s", width, len(got), stripStyling(view))
		}
		for i, e := range got {
			if want := fmt.Sprintf("cat.code_%02d", i+1); e.label != want || e.count != "1" {
				t.Errorf("width %d: entry %d is %q, want 1 %s", width, i, e, want)
			}
		}
	}
}

// nonBlankLines are the lines of the view that hold text, without those at the
// skipped indexes.
func nonBlankLines(view string, skip map[int]bool) string {
	var out []string
	for i, l := range strings.Split(stripStyling(view), "\n") {
		if !skip[i] && strings.TrimSpace(l) != "" {
			out = append(out, strings.TrimRight(l, " "))
		}
	}
	return strings.Join(out, "\n")
}

func TestStatusReasons_BreakdownTextNeverChangesTheTables(t *testing.T) {
	colourOff(t)
	with := statusRun()
	with.ByStatus.ByAgentType[0].Groups[0].Reasons = reasonCounts(3, 1204, codeCount(longReasonCode, 7))

	for _, width := range []int{tableW, 120, 80, 60, 40} {
		view := statusView(with, width, breakdownH)
		_, taken := breakdownEntries(view)
		if len(taken) == 0 {
			t.Fatalf("width %d: no breakdown line\n%s", width, stripStyling(view))
		}

		got := nonBlankLines(view, taken)

		if want := nonBlankLines(statusView(statusRun(), width, breakdownH), nil); got != want {
			t.Errorf("width %d: the tables differ with reason codes:\n%s\nwant:\n%s", width, got, want)
		}
	}
}

func TestStatusReasons_ScrollHintCountsEveryBreakdownLine(t *testing.T) {
	colourOff(t)
	const width, height = 80, 10
	with := manyCodesRun(20)
	with.ByStatus.ByAgentType[0].Groups[0].Reasons.Codes = append(
		[]domain.ReasonCodeCount{codeCount(longReasonCode, 1)}, manyCodes(20)...)

	_, taken := breakdownEntries(statusView(with, width, breakdownH))
	_, _, total := hintOf(t, statusView(with, width, height))
	_, _, plain := hintOf(t, statusView(statusRun(), width, height))

	if len(taken) <= 21 {
		t.Fatalf("21 codes with one wrapped must take more than 21 lines, got %d", len(taken))
	}
	if total-plain != len(taken) {
		t.Errorf("the hint counts %d extra lines, want %d", total-plain, len(taken))
	}
}

func TestStatusReasons_ScrollingAShortTerminalReachesEveryCodeAndTheLastLine(t *testing.T) {
	colourOff(t)
	const width, height = 80, 10
	run := manyCodesRun(30)
	last := len(run.ByStatus.ByAgentType) - 1
	run.ByStatus.ByAgentType[last].Groups[0].Reasons = reasonCounts(0, 0, codeCount("end.final_code", 1))
	s := screens.NewStatusScreen(run, width, height, paletteStyles())

	all := stripStyling(scrollThrough(s, width, height, 100))
	end := s.View(width, height)

	for i := 1; i <= 30; i++ {
		assertContains(t, all, fmt.Sprintf("cat.code_%02d", i))
	}
	assertWithinBounds(t, end, width, height)
	assertContains(t, lastContentLine(stripStyling(end)), "end.final_code")
	if _, shown, total := hintOf(t, end); shown != total {
		t.Errorf("at the end the hint reports line %d of %d", shown, total)
	}
}
