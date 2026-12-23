package screens_test

// Fixtures and helpers for the reason code breakdown of the by-status tables.
// The counts are set directly on the status groups, so each test verifies that
// the screen draws the analysed figures.

import (
	"regexp"
	"strings"
	"testing"

	"mosaic-log-analyzer/internal/domain"
)

func codeCount(code string, n int) domain.ReasonCodeCount {
	return domain.ReasonCodeCount{Code: code, Dispatches: n}
}

// reasonCounts is the counts of one status; codes are given ascending by code.
func reasonCounts(malformed, unknown int, codes ...domain.ReasonCodeCount) domain.StatusReasonCounts {
	return domain.StatusReasonCounts{Codes: codes, Malformed: malformed, Unknown: unknown}
}

// reasonedStatusRun is statusRun with reason counts. Run and agent type groups
// count different codes, so each table shows which counts it drew.
func reasonedStatusRun() domain.RunReport {
	run := statusRun()
	whole := run.ByStatus.Run
	whole[0].Reasons = reasonCounts(0, 0, codeCount("run.only_code", 6))
	whole[1].Reasons = reasonCounts(0, 2)
	builder := run.ByStatus.ByAgentType[0].Groups
	builder[0].Reasons = reasonCounts(1, 1204,
		codeCount("plan.unclear", 1), codeCount("tests.false_green", 2), codeCount("tests.flaky", 1))
	builder[1].Reasons = reasonCounts(0, 3)
	run.ByStatus.ByAgentType[1].Groups[0].Reasons = reasonCounts(0, 0, codeCount("review.unusable_finding", 4))
	run.ByStatus.ByAgentType[2].Groups[0].Reasons = reasonCounts(5, 0)
	return run
}

// reasonedRows are the breakdown lines of every row of reasonedStatusRun, by the
// cost that identifies the row. A row with nothing to show has none.
func reasonedRows() map[string][]string {
	return map[string][]string{
		"$12.34": {"6 run.only_code"},
		"$2.50":  {"2 (codes unknown)"},
		"$0.77":  nil,
		"$4.56":  nil,
		"$1.11":  nil,
		"$7.07":  {"2 tests.false_green", "1 plan.unclear", "1 tests.flaky", "1 (badly formatted)", "1,204 (codes unknown)"},
		"$0.40":  {"3 (codes unknown)"},
		"$3.03":  {"4 review.unusable_finding"},
		"$0.09":  nil,
		"$0.88":  {"5 (badly formatted)"},
	}
}

// linesUnder are the breakdown lines directly under the status row holding
// amount, with runs of blanks collapsed.
func linesUnder(t *testing.T, view, amount string) []string {
	t.Helper()
	lines := strings.Split(stripStyling(view), "\n")
	for i, l := range lines {
		if !strings.Contains(l, amount) {
			continue
		}
		var out []string
		for _, next := range lines[i+1:] {
			if !strings.HasPrefix(next, "    ") || strings.TrimSpace(next) == "" {
				break
			}
			out = append(out, strings.Join(strings.Fields(next), " "))
		}
		return out
	}
	t.Fatalf("no status row holds %q\n%s", amount, stripStyling(view))
	return nil
}

func assertBreakdowns(t *testing.T, view string, want map[string][]string) {
	t.Helper()
	for amount, lines := range want {
		got := linesUnder(t, view, amount)
		if strings.Join(got, "|") != strings.Join(lines, "|") {
			t.Errorf("lines under the row of %s are %q, want %q\n%s", amount, got, lines, stripStyling(view))
		}
	}
}

var breakdownStartRE = regexp.MustCompile(`^ {4,}(\d[\d,]*)  (\S.*)$`)

// breakdownEntry is one count with its label, continuation lines joined.
type breakdownEntry struct{ count, label string }

// breakdownEntries reads every entry of the view and the indexes of the lines it
// takes. A continuation line is one indented exactly to the start of the label.
// Blanks are removed from labels, so a label wrapped at a space still compares.
func breakdownEntries(view string) (entries []breakdownEntry, lineIndexes map[int]bool) {
	lineIndexes = map[int]bool{}
	labelAt := -1
	for i, l := range strings.Split(stripStyling(view), "\n") {
		l = strings.TrimRight(l, " ")
		if m := breakdownStartRE.FindStringSubmatch(l); m != nil {
			labelAt = len(l) - len(m[2])
			entries = append(entries, breakdownEntry{m[1], strings.ReplaceAll(m[2], " ", "")})
			lineIndexes[i] = true
			continue
		}
		if labelAt >= 0 && len(l) > labelAt && strings.TrimLeft(l, " ") == l[labelAt:] {
			entries[len(entries)-1].label += strings.ReplaceAll(l[labelAt:], " ", "")
			lineIndexes[i] = true
			continue
		}
		labelAt = -1
	}
	return entries, lineIndexes
}
