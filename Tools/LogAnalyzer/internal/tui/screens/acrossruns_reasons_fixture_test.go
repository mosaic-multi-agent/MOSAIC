package screens_test

// Fixtures for the reasons page of the across-runs view. The tree is the one of
// the single-run page with run counts that differ from the return counts, so
// both can be found on a row.

import (
	"strings"

	"mosaic-log-analyzer/internal/domain"
	"mosaic-log-analyzer/internal/tui/screens"
)

const (
	noCodesInAnyRun = "No reason codes found in any run."
	noNamedRuns     = "No named runs."
)

// runsPerReason is in how many runs each level of reasonTree occurs.
var runsPerReason = map[string]int{
	"implementation":                     2,
	"implementation.guideline_violation": 2,
	deepCode:                             2,
	"implementation.guideline_violation.naming": 1,
	"implementation.incorrect":                  2,
	"tests":                                     3,
	"tests.false_green":                         2,
	"tests.missing_case":                        1,
}

func withRunCounts(nodes []domain.StatusReason) []domain.StatusReason {
	for i := range nodes {
		nodes[i].Runs = runsPerReason[nodes[i].Code]
		withRunCounts(nodes[i].Children)
	}
	return nodes
}

// acrossReasonsReport is acrossReport, so the tables stay filled, with reasons.
func acrossReasonsReport() domain.Report {
	report := acrossReport()
	report.AcrossRuns.StatusReasons = domain.StatusReasonFigures{Returns: 14, Tree: withRunCounts(reasonTree())}
	return report
}

// acrossOutsideReport has a tree and all three parts below it.
func acrossOutsideReport() domain.Report {
	report := acrossReasonsReport()
	figures := &report.AcrossRuns.StatusReasons
	figures.WithoutCode = withoutCodeFigures()
	figures.Malformed = domain.MalformedReasonCodes{
		Values: []domain.MalformedReasonCode{{Text: "7", Returns: 2}},
		Count:  5, Returns: 4, TextNotKept: 3,
	}
	figures.Unknown = domain.UnknownReasonCodes{Returns: 9, Runs: 3}
	return report
}

// manyAcrossReasonsReport has one level with n children and all parts below the
// tree, the unknown returns last.
func manyAcrossReasonsReport(n int) domain.Report {
	report := acrossOutsideReport()
	run := manyReasonsRun(n)
	report.AcrossRuns.StatusReasons.Tree = run.StatusReasons.Tree
	return report
}

func acrossScreen(report domain.Report, w, h int) *screens.AcrossRunsScreen {
	return screens.NewAcrossRunsScreen(report, w, h, paletteStyles())
}

// acrossReasonsScreen is the across-runs screen switched to the reasons page.
func acrossReasonsScreen(report domain.Report, w, h int) *screens.AcrossRunsScreen {
	s := acrossScreen(report, w, h)
	press(s, screens.KeyToggleView)
	return s
}

func acrossReasonsView(report domain.Report, w, h int) string {
	return stripStyling(acrossReasonsScreen(report, w, h).View(w, h))
}

// detailSplits are the lines of a detail from the first split to the last row.
func detailSplits(view, lastRowCost string) string {
	lines := viewLines(view)
	var out []string
	for _, l := range lines {
		if len(out) == 0 && strings.TrimSpace(l) != "Statuses" {
			continue
		}
		out = append(out, strings.TrimRight(l, " "))
		if strings.Contains(l, lastRowCost) {
			break
		}
	}
	return strings.Join(out, "\n")
}
