package screens_test

// Fixtures and helpers for the reasons page of the By status view. The figures
// are set directly, so each test verifies that the page renders the analysed
// figures. Every amount is unique, so a row can be found by its amount.

import (
	"fmt"
	"strings"
	"testing"

	"mosaic-log-analyzer/internal/domain"
	"mosaic-log-analyzer/internal/tui/screens"
)

const (
	reporterNote = "agent types and models are those that reported the reason, not those whose work was wrong"
	heuristic    = "likely rework is a heuristic; " + domain.ReworkLimitNote
	overlapNote  = "an invocation counts in full under each of its reasons, so costs can add up to more than the total"
	noCodesNote  = "none defined, none applied, or forgotten; the logs do not tell which"
	noCodesInRun = "No reason codes found in this run."

	deepCode = "implementation.guideline_violation.file_size"
	// rowsAboveDeepCode is how many rows precede deepCode in the default order.
	rowsAboveDeepCode = 5
)

func reasonFigures(returns int, cents int64) domain.GroupFigures {
	return domain.GroupFigures{Invocations: returns, Totals: moneyTotals(cents)}
}

// reasonNode is one level of the tree with its return and likely rework figures.
func reasonNode(code string, returns int, cents, reworkCents int64, children ...domain.StatusReason) domain.StatusReason {
	return domain.StatusReason{
		Code: code, Runs: 1,
		Returns:      reasonFigures(returns, cents),
		LikelyRework: reasonFigures(1, reworkCents),
		Children:     children,
	}
}

// deepReason is the file_size level with its splits filled in.
func deepReason() domain.StatusReason {
	n := reasonNode(deepCode, 3, 905, 706)
	n.ByStatus = []domain.StatusGroup{
		statusGroup(domain.StatusReported, "BLOCKED", 2, 601),
		statusGroup(domain.StatusReported, "COMPLETED_NEEDS_ACTION", 1, 304),
	}
	n.ByAgentType = []domain.AgentTypeReturns{
		{AgentType: "code-reviewer", Figures: reasonFigures(2, 502)},
		{AgentType: "", Figures: reasonFigures(1, 403)},
	}
	n.ByModel = []domain.ModelFigures{
		{Model: "model-x", Priced: true, Requests: 7, Totals: moneyTotals(804)},
		{Model: "", Priced: true, Requests: 4, Totals: moneyTotals(101)},
	}
	return n
}

// reasonTree is ascending by code, as the figures are delivered. By returns the
// order is tests, missing_case, false_green, implementation, guideline_violation,
// file_size, naming, incorrect; cost and rework cost each give another order.
func reasonTree() []domain.StatusReason {
	return []domain.StatusReason{
		reasonNode("implementation", 5, 2101, 3102,
			reasonNode("implementation.guideline_violation", 4, 1503, 1204,
				deepReason(),
				reasonNode("implementation.guideline_violation.naming", 1, 207, 108)),
			reasonNode("implementation.incorrect", 2, 1709, 2210)),
		reasonNode("tests", 7, 4011, 312,
			reasonNode("tests.false_green", 4, 3313, 214),
			reasonNode("tests.missing_case", 5, 1115, 99)),
	}
}

// reasonsRun is statusRun, so the status tables stay filled, with a reason tree.
func reasonsRun() domain.RunReport {
	run := statusRun()
	run.StatusReasons = domain.StatusReasonFigures{Returns: 14, Tree: reasonTree()}
	return run
}

// manyReasonsRun has one level with n children of equal returns, so they are
// listed by name, and returns without a code below the tree.
func manyReasonsRun(n int) domain.RunReport {
	run := statusRun()
	var kids []domain.StatusReason
	for i := 1; i <= n; i++ {
		kids = append(kids, reasonNode(fmt.Sprintf("area.c%02d", i), 1, int64(i), int64(i)))
	}
	run.StatusReasons = domain.StatusReasonFigures{
		Returns:     n + 2,
		Tree:        []domain.StatusReason{reasonNode("area", n, 9000, 8000, kids...)},
		WithoutCode: withoutCodeFigures(),
	}
	return run
}

func withoutCodeFigures() domain.ReturnsWithoutCode {
	return domain.ReturnsWithoutCode{
		Figures: reasonFigures(6, 661),
		ByStatus: []domain.StatusGroup{
			statusGroup(domain.StatusReported, "SUCCESS", 5, 551),
			statusGroup(domain.StatusNone, "", 1, 110),
		},
		ByAgentType: []domain.AgentTypeReturns{
			{AgentType: "planner", Figures: reasonFigures(4, 441)},
			{AgentType: "", Figures: reasonFigures(2, 220)},
		},
	}
}

// reasonsScreen is the By status screen switched to the reasons page.
func reasonsScreen(run domain.RunReport, w, h int) *screens.StatusScreen {
	s := screens.NewStatusScreen(run, w, h, paletteStyles())
	press(s, screens.KeyToggleView)
	return s
}

func reasonsView(run domain.RunReport, w, h int) string {
	return stripStyling(reasonsScreen(run, w, h).View(w, h))
}

// cursorRow is the table row that holds the cursor, or "".
func cursorRow(view string) string {
	for _, l := range strings.Split(stripStyling(view), "\n") {
		if strings.HasPrefix(l, "> ") {
			return l
		}
	}
	return ""
}

func assertSelected(t *testing.T, view, needle string) {
	t.Helper()
	if line := cursorRow(view); !strings.Contains(line, needle) {
		t.Errorf("selected row %q must contain %q\n%s", line, needle, stripStyling(view))
	}
}

// openDetail moves the cursor down rows times and presses enter.
func openDetail(s screens.Screen, rows int) {
	press(s, repeat("down", rows)...)
	press(s, "enter")
}

// squeeze removes all white space, so a wrapped word can be searched as one.
func squeeze(view string) string { return strings.Join(strings.Fields(stripStyling(view)), "") }
