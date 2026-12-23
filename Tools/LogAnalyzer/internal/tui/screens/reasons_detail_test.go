package screens_test

// The detail of one reason: status split, agent types, models and the way back.

import (
	"regexp"
	"strings"
	"testing"

	"mosaic-log-analyzer/internal/domain"
	"mosaic-log-analyzer/internal/tui/screens"
)

// deepDetail is the reasons page with the file_size level opened.
func deepDetail(run domain.RunReport, w, h int) *screens.StatusScreen {
	s := reasonsScreen(run, w, h)
	openDetail(s, rowsAboveDeepCode)
	return s
}

func deepDetailView(run domain.RunReport, w, h int) string {
	return stripStyling(deepDetail(run, w, h).View(w, h))
}

func TestReasonDetail_EnterShowsTheFullCodeAndItsFigures(t *testing.T) {
	colourOff(t)

	view := deepDetailView(reasonsRun(), wideW, tallH)

	assertContains(t, view, deepCode)
	assertNotContains(t, view, "false_green", "$40.11")
	got := detailFigures(view)
	for label, want := range map[string]string{"returns": "3", "cost": "$9.05", "likely rework cost": "$7.06"} {
		if got[label] != want {
			t.Errorf("figure named %q = %q, want %q\n%s", label, got[label], want, view)
		}
	}
}

// inlineFigureRE is a figure written on the same line as its name.
var inlineFigureRE = regexp.MustCompile(`(?i)\b(likely rework cost|cost|returns)\b\W*?(\$\d+\.\d\d|\b\d+\b)`)

// detailFigures maps the name of each of the level's own figures to the amount
// it names, whether written beside the name or in a table that starts with the
// returns column.
func detailFigures(view string) map[string]string {
	figures := map[string]string{}
	for _, m := range inlineFigureRE.FindAllStringSubmatch(view, -1) {
		if label := strings.ToLower(m[1]); figures[label] == "" && !strings.Contains(m[0], "\n") {
			figures[label] = m[2]
		}
	}
	block, ok := parseHeader(view, "returns")
	if !ok || len(block.rows) == 0 {
		return figures
	}
	for _, col := range block.cols {
		if figures[col.title] == "" {
			figures[col.title] = strings.TrimSpace(fragment(runesOf(block.rows[0]), col.start, col.end))
		}
	}
	return figures
}

func TestReasonDetail_ListsStatusesAgentTypesAndModels(t *testing.T) {
	colourOff(t)
	view := deepDetailView(reasonsRun(), wideW, tallH)

	assertAppearInOrder(t, view, []string{"Statuses", "Reported by agent type", "Reported on model"}, true)
	rows := []struct{ cost, label, number string }{
		{"$6.01", "BLOCKED", "2"},
		{"$3.04", "COMPLETED_NEEDS_ACTION", "1"},
		{"$5.02", "code-reviewer", "2"},
		{"$4.03", screens.UnknownTypeLabel, "1"},
		{"$8.04", "model-x", "7"},
		{"$1.01", screens.UnknownModelLabel, "4"},
	}
	for _, r := range rows {
		line := rowFor(t, view, r.cost)
		if !strings.Contains(line, r.label) || !hasToken(line, r.number) {
			t.Errorf("row %q must show %q and %s", line, r.label, r.number)
		}
	}
}

func TestReasonDetail_StatesReportersAndTheHeuristic(t *testing.T) {
	colourOff(t)

	view := deepDetailView(reasonsRun(), wideW, tallH)

	assertContains(t, flatText(view), reporterNote, heuristic)
}

func TestReasonDetail_MarksPartialCosts(t *testing.T) {
	colourOff(t)
	run := reasonsRun()
	n := &run.StatusReasons.Tree[0].Children[0].Children[0]
	n.Returns.Totals.Money.Complete = false
	n.LikelyRework.Totals.Money.Complete = false

	view := deepDetailView(run, wideW, tallH)

	assertContains(t, view, "$9.05 (partial)", "$7.06 (partial)")
}

func TestReasonDetail_OpensTheSelectedLevelOfTheActiveSort(t *testing.T) {
	colourOff(t)
	s := reasonsScreen(reasonsRun(), wideW, tallH)
	press(s, screens.KeySort, screens.KeySort, screens.KeySort) // by name

	openDetail(s, 4)

	assertContains(t, stripStyling(s.View(wideW, tallH)), "implementation.incorrect", "$17.09")
}

func TestReasonDetail_EscAndQReturnToTheSameRowOfTheTree(t *testing.T) {
	colourOff(t)
	for _, key := range []string{"esc", "q"} {
		s := deepDetail(reasonsRun(), wideW, tallH)
		assertContains(t, stripStyling(s.View(wideW, tallH)), deepCode)

		press(s, key)
		view := s.View(wideW, tallH)

		if s.Back() {
			t.Errorf("%q in the detail must not leave the view", key)
		}
		assertContains(t, view, "false_green")
		assertSelected(t, view, "$9.05")
		press(s, key)
		if !s.Back() {
			t.Errorf("%q on the tree must then leave the view", key)
		}
	}
}

func TestReasonDetail_VReturnsToTheStatusTables(t *testing.T) {
	colourOff(t)
	s := deepDetail(reasonsRun(), wideW, tallH)
	assertContains(t, stripStyling(s.View(wideW, tallH)), deepCode)

	press(s, screens.KeyToggleView)

	assertContains(t, stripStyling(s.View(wideW, tallH)), "$12.34", "WEIRD_CODE")
	if s.Back() {
		t.Error("v must not leave the view")
	}
}

func TestReasonDetail_ScrollReachesEveryLineOnAShortTerminal(t *testing.T) {
	colourOff(t)
	const h = 10
	s := deepDetail(reasonsRun(), wideW, h)
	top := stripStyling(s.View(wideW, h))
	assertContains(t, top, deepCode)
	assertNotContains(t, top, "$1.01")

	var seen strings.Builder
	for i := 0; i < 60; i++ {
		seen.WriteString(stripStyling(s.View(wideW, h)) + "\n")
		press(s, "down")
	}

	assertContains(t, seen.String(), "$6.01", "$5.02", "$8.04", "$1.01")
	press(s, repeat("up", 60)...)
	assertContains(t, stripStyling(s.View(wideW, h)), deepCode)
}

func TestReasonDetail_ALongCodeIsWrappedNotCutAtEightyColumns(t *testing.T) {
	colourOff(t)
	long := "area." + strings.Repeat("very_long_reason_", 8) + "end"
	run := statusRun()
	run.StatusReasons = domain.StatusReasonFigures{Returns: 3, Tree: []domain.StatusReason{
		reasonNode("area", 3, 700, 600, reasonNode(long, 3, 650, 550)),
	}}
	s := reasonsScreen(run, 80, tallH)
	openDetail(s, 1)

	view := stripStyling(s.View(80, tallH))

	assertFitsWidth(t, view, 80)
	assertContains(t, squeeze(view), long)
}
