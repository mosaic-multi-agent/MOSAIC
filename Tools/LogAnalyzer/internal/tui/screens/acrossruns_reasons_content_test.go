package screens_test

// Content of the reasons page across runs: run counts, the statements, the parts
// outside the tree, sources without codes or named runs, scrolling and narrow
// terminals.

import (
	"reflect"
	"regexp"
	"testing"

	"mosaic-log-analyzer/internal/domain"
)

func TestAcrossReasons_HasARunsColumnNextToTheReturns(t *testing.T) {
	colourOff(t)

	view := acrossReasonsView(acrossReasonsReport(), tableW, tallH)

	got := headerTitles(view, "reason")
	want := []string{"reason", "returns", "runs", "cost", "likely rework cost"}
	if len(got) < len(want) || !reflect.DeepEqual(got[:len(want)], want) {
		t.Errorf("column titles = %v, want them to start with %v\n%s", got, want, view)
	}
}

func TestAcrossReasons_EveryReasonShowsReturnsRunsAndBothCosts(t *testing.T) {
	colourOff(t)
	view := acrossReasonsView(acrossReasonsReport(), wideW, tallH)

	rows := []struct{ name, returns, runs, cost, rework string }{
		{"tests", "7", "3", "$40.11", "$3.12"},
		{"false_green", "4", "2", "$33.13", "$2.14"},
		{"missing_case", "5", "1", "$11.15", "$0.99"},
		{"implementation", "5", "2", "$21.01", "$31.02"},
		{"guideline_violation", "4", "2", "$15.03", "$12.04"},
		{"file_size", "3", "2", "$9.05", "$7.06"},
		{"naming", "1", "1", "$2.07", "$1.08"},
		{"incorrect", "2", "2", "$17.09", "$22.10"},
	}
	for _, r := range rows {
		got := reasonCells(t, view, r.name, "returns", "runs", "cost", "likely rework cost")
		if want := []string{r.returns, r.runs, r.cost, r.rework}; !reflect.DeepEqual(got, want) {
			t.Errorf("row %s: returns, runs, cost, likely rework cost = %q, want %q\n%s", r.name, got, want, view)
		}
	}
}

func TestAcrossReasons_ThreeStatementsStandAboveTheTree(t *testing.T) {
	colourOff(t)
	for _, width := range []int{wideW, 80} {
		view := acrossReasonsView(acrossReasonsReport(), width, tallH)

		assertFitsWidth(t, view, width)
		assertContains(t, flatText(view), reporterNote, heuristic, overlapNote)
		if lineIndex(view, "agent types and models") > lineIndex(view, "$40.11") {
			t.Errorf("width %d: the statements must stand above the tree\n%s", width, view)
		}
	}
}

func TestAcrossReasons_StatesThePartsOutsideTheTreeWithUnknownRuns(t *testing.T) {
	colourOff(t)

	view := acrossReasonsView(acrossOutsideReport(), wideW, tallH)

	assertContains(t, flatText(view),
		withoutTitle+" 6", noCodesNote,
		malformedTitle+" 5 in 4 returns", "3 kept only as a number",
		unknownTitle+" 9 in 3 runs",
	)
	assertPattern(t, rowFor(t, view, `"7"`), `"7"\D*2\b`)
}

func TestAcrossReasons_PartsWithNothingToCountAreLeftOut(t *testing.T) {
	colourOff(t)

	view := acrossReasonsView(acrossReasonsReport(), wideW, tallH)

	assertContains(t, view, "false_green")
	assertNotContains(t, view, withoutTitle, malformedTitle, unknownTitle)
}

func TestAcrossReasons_DetailShowsTheRunsBesideTheFigures(t *testing.T) {
	colourOff(t)
	s := acrossReasonsScreen(acrossReasonsReport(), wideW, tallH)

	openDetail(s, rowsAboveDeepCode)

	view := stripStyling(s.View(wideW, tallH))
	got := detailFigures(view)
	for label, want := range map[string]string{"returns": "3", "cost": "$9.05", "likely rework cost": "$7.06"} {
		if got[label] != want {
			t.Errorf("figure named %q = %q, want %q\n%s", label, got[label], want, view)
		}
	}
	if !regexp.MustCompile(`(?i)\bruns: *2\b`).MatchString(view) {
		t.Errorf("the detail must state that the reason occurs in 2 runs\n%s", view)
	}
	assertContains(t, flatText(view), reporterNote, heuristic)
}

func TestAcrossReasons_DetailSplitsAreTheSameAsForOneRun(t *testing.T) {
	colourOff(t)
	s := acrossReasonsScreen(acrossReasonsReport(), wideW, tallH)

	openDetail(s, rowsAboveDeepCode)

	got := detailSplits(s.View(wideW, tallH), "$1.01")
	want := detailSplits(deepDetailView(reasonsRun(), wideW, tallH), "$1.01")
	if want == "" || got != want {
		t.Errorf("splits of the detail differ\nacross runs:\n%s\none run:\n%s", got, want)
	}
}

func TestAcrossReasons_WithoutAnyCodeShowsOneLineInsteadOfTheTree(t *testing.T) {
	colourOff(t)
	report := acrossReport()
	report.AcrossRuns.StatusReasons = domain.StatusReasonFigures{Returns: 6, WithoutCode: withoutCodeFigures()}
	s := acrossReasonsScreen(report, wideW, tallH)
	before := s.View(wideW, tallH)
	view := stripStyling(before)

	assertContains(t, view, noCodesInAnyRun)
	assertNotContains(t, flatText(view), reporterNote, overlapNote, withoutTitle, "likely rework", unknownTitle)
	if titles := headerTitles(view, "reason"); titles != nil {
		t.Errorf("no empty table may be shown, got columns %v\n%s", titles, view)
	}

	press(s, "enter")

	if after := s.View(wideW, tallH); after != before {
		t.Errorf("enter changed a page without a tree\n%s", after)
	}
}

func TestAcrossReasons_WithoutAnyCodeStillStatesBadValuesAndUnknownReturns(t *testing.T) {
	colourOff(t)
	report := acrossOutsideReport()
	report.AcrossRuns.StatusReasons.Tree = nil

	view := acrossReasonsView(report, wideW, tallH)

	assertContains(t, flatText(view), noCodesInAnyRun, malformedTitle+" 5 in 4 returns", unknownTitle+" 9 in 3 runs")
	assertNotContains(t, view, withoutTitle)
}

func TestAcrossReasons_WithoutNamedRunsShowsTheSameLineAsTheTables(t *testing.T) {
	colourOff(t)
	s := acrossReasonsScreen(domain.Report{Currency: domain.Currency}, wideW, tallH)

	view := s.View(wideW, tallH)

	assertContains(t, view, noNamedRuns)
	assertNotContains(t, view, noCodesInAnyRun)
	if line := footerLine(view); !hasEntry(line, "v tables") {
		t.Errorf("footer %q must show that the reasons page is open", line)
	}
}

func TestAcrossReasons_ScrollsToTheLastLineAndBackOnAShortTerminal(t *testing.T) {
	colourOff(t)
	const h = 14
	s := acrossReasonsScreen(manyAcrossReasonsReport(40), wideW, h)
	assertNotContains(t, stripStyling(s.View(wideW, h)), "c40", unknownTitle)

	press(s, repeat("down", 40)...)
	onLastRow := s.View(wideW, h)
	assertSelected(t, onLastRow, "c40")
	assertWithinBounds(t, onLastRow, wideW, h)

	press(s, repeat("down", 120)...)
	bottom := stripStyling(s.View(wideW, h))
	press(s, repeat("up", 200)...)
	top := stripStyling(s.View(wideW, h))

	assertContains(t, bottom, unknownTitle+" 9 in 3 runs")
	assertWithinBounds(t, bottom, wideW, h)
	assertContains(t, flatText(top), reporterNote)
	assertSelected(t, top, "area")
}

func TestAcrossReasons_DetailScrollsToItsLastRowOnAShortTerminal(t *testing.T) {
	colourOff(t)
	const h = 10
	s := acrossReasonsScreen(acrossReasonsReport(), wideW, h)
	openDetail(s, rowsAboveDeepCode)
	assertNotContains(t, stripStyling(s.View(wideW, h)), "$1.01")

	press(s, repeat("down", 60)...)

	view := s.View(wideW, h)
	assertContains(t, stripStyling(view), "$1.01")
	assertWithinBounds(t, view, wideW, h)
}

func TestAcrossReasons_AtEightyColumnsReasonReturnsRunsAndCostStayVisible(t *testing.T) {
	colourOff(t)
	report := acrossOutsideReport()
	first := &report.AcrossRuns.StatusReasons.Tree[0]
	first.Returns.UnpricedModels = []domain.PricingKey{{Model: "a-model-with-a-rather-long-name"}}
	first.Returns.Totals.Money.Complete = false

	view := acrossReasonsView(report, 80, tallH)

	assertFitsWidth(t, view, 80)
	for _, r := range []struct{ name, returns, runs, cost string }{
		{"implementation", "5", "2", "$21.01"},
		{"guideline_violation", "4", "2", "$15.03"},
		{"file_size", "3", "2", "$9.05"},
		{"tests", "7", "3", "$40.11"},
	} {
		got := reasonCells(t, view, r.name, "returns", "runs")
		if want := []string{r.returns, r.runs}; !reflect.DeepEqual(got, want) {
			t.Errorf("row %s: returns, runs = %q, want %q\n%s", r.name, got, want, view)
		}
		assertContains(t, rowFor(t, view, r.cost), r.name)
	}
}

func TestAcrossReasons_NeverExceedsTheTerminal(t *testing.T) {
	colourOff(t)
	for _, width := range []int{80, 60, 40} {
		for _, height := range []int{8, 14, 40} {
			s := acrossReasonsScreen(acrossOutsideReport(), width, height)
			tree := s.View(width, height)
			assertNotContains(t, stripStyling(tree), "Agent types across runs", acrossRunA)
			assertWithinBounds(t, tree, width, height)

			openDetail(s, rowsAboveDeepCode)
			assertWithinBounds(t, s.View(width, height), width, height)
		}
	}
}
