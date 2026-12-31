package screens_test

// Finished group comparisons for the comparison screen tests, and lookups that
// read a page by the values on a line, in group order, not by column position.

import (
	"regexp"
	"slices"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"mosaic-log-analyzer/internal/domain"
	"mosaic-log-analyzer/internal/tui/screens"
)

// gcsHigh is tall enough for a whole detail page.
const gcsHigh = 100

// gcsOutcomes is how one type's dispatches ended in one group.
type gcsOutcomes struct {
	codes          []domain.StatusCount
	noStatus, open int
}

func gcsEnded(codes ...domain.StatusCount) gcsOutcomes { return gcsOutcomes{codes: codes} }

// gcsIn is a type that is present in a group, held by runs runs. Its spreads are
// all over one run; tests that care set them.
func gcsIn(statusCodes []string, runs int, o gcsOutcomes) domain.AgentTypeInGroup {
	outcomes := statusOutcomes(o.noStatus, o.open, o.codes...)
	dispatches := outcomes.Returned + o.noStatus + o.open
	in := domain.AgentTypeInGroup{
		Present: true,
		Figures: domain.AgentTypeAcrossRuns{
			Runs:     runs,
			Figures:  domain.GroupFigures{Invocations: dispatches, Totals: acrossTotals(100, true), Open: o.open},
			Statuses: outcomes,
		},
	}
	for _, code := range statusCodes {
		share := outcomes.Share(code)
		in.Spreads = append(in.Spreads, domain.StatusSpread{Runs: 1, Lowest: share, Median: share, Highest: share})
		if outcomes.Returned == 0 {
			in.Spreads[len(in.Spreads)-1] = domain.StatusSpread{}
		}
	}
	return in
}

func gcsType(name string, statusCodes []string, groups ...domain.AgentTypeInGroup) domain.ComparedAgentType {
	return domain.ComparedAgentType{AgentType: name, StatusCodes: statusCodes, Groups: groups}
}

func gcsGroups(names ...string) []domain.ComparedGroup {
	var out []domain.ComparedGroup
	for _, n := range names {
		out = append(out, domain.ComparedGroup{Name: n, Runs: 9})
	}
	return out
}

func gcsComparison(names []string, types ...domain.ComparedAgentType) domain.GroupComparison {
	return domain.GroupComparison{Groups: gcsGroups(names...), Types: types}
}

func gcsScreen(cmp domain.GroupComparison, width, height int) *screens.GroupCompareScreen {
	return screens.NewGroupCompareScreen(cmp, width, height, plain())
}

func gcsView(s *screens.GroupCompareScreen, width, height int) string {
	return stripStyling(s.View(width, height))
}

// gcsOpen is the detail page of the type at the given overview row.
func gcsOpen(cmp domain.GroupComparison, row, width, height int) *screens.GroupCompareScreen {
	s := gcsScreen(cmp, width, height)
	s.View(width, height)
	press(s, repeat("down", row)...)
	press(s, "enter")
	return s
}

func gcsDetail(cmp domain.GroupComparison) string {
	return gcsView(gcsOpen(cmp, 0, wideW, gcsHigh), wideW, gcsHigh)
}

func gcsKey(s screens.Screen, kt tea.KeyType, times int) {
	for range times {
		s.Update(tea.KeyMsg{Type: kt})
	}
}

var gcsValueRE = regexp.MustCompile(`<1%|\$?\d[\d,]*(\.\d+)?%?|\bmissing\b|\bunpriced\b|` + screens.AbsentMarker)

// gcsValues are the figures and markers on a line, left to right.
func gcsValues(line string) []string {
	var out []string
	for _, v := range gcsValueRE.FindAllString(line, -1) {
		v = strings.ReplaceAll(v, ",", "")
		if strings.HasSuffix(v, ".0%") {
			v = strings.TrimSuffix(v, ".0%") + "%"
		}
		out = append(out, v)
	}
	return out
}

func gcsSubsequence(have, want []string) bool {
	i := 0
	for _, v := range have {
		if i < len(want) && v == want[i] {
			i++
		}
	}
	return i == len(want)
}

// gcsBody are the lines below the title line, whose title may hold the same dash
// as the absent marker.
func gcsBody(view string) []string {
	lines := viewLines(view)
	if len(lines) == 0 {
		return nil
	}
	return lines[1:]
}

// gcsLineWithValues returns the first line that holds the values in this order.
func gcsLineWithValues(t *testing.T, view string, want ...string) string {
	t.Helper()
	for _, line := range gcsBody(view) {
		if gcsSubsequence(gcsValues(line), want) {
			return line
		}
	}
	t.Errorf("no line holds %v in this order\n%s", want, view)
	return ""
}

// gcsLabelled returns the index and text of the first line starting with label.
func gcsLabelled(t *testing.T, view, label string) (int, string) {
	t.Helper()
	re := regexp.MustCompile(`(?i)^\W*` + regexp.QuoteMeta(label) + `\b`)
	for i, line := range viewLines(view) {
		if re.MatchString(line) {
			return i, line
		}
	}
	t.Fatalf("no line starts with %q\n%s", label, view)
	return 0, ""
}

// assertCells checks one line's values group by group; the order of the values
// inside one group's cell is free.
func assertCells(t *testing.T, line string, cells ...[]string) {
	t.Helper()
	assertCellValues(t, line, gcsValues(line), cells...)
}

// assertCellValues is assertCells over values already read from the line.
func assertCellValues(t *testing.T, line string, got []string, cells ...[]string) {
	t.Helper()
	at := 0
	for i, cell := range cells {
		if at+len(cell) > len(got) {
			t.Errorf("line has %d values, too few for group %d %v: %q", len(got), i+1, cell, line)
			return
		}
		have := slices.Sorted(slices.Values(got[at : at+len(cell)]))
		want := slices.Sorted(slices.Values(cell))
		if !slices.Equal(have, want) {
			t.Errorf("group %d shows %v, want %v: %q", i+1, have, want, line)
		}
		at += len(cell)
	}
	if at != len(got) {
		t.Errorf("line holds more than the group cells %v: %q", cells, line)
	}
}

func cell(values ...string) []string { return values }

// gcsReason is one level of reason codes; returns are by group.
func gcsReason(code string, returns []int, byStatus []domain.ReasonByStatus, children ...domain.ComparedReason) domain.ComparedReason {
	return domain.ComparedReason{Code: code, Returns: returns, ByStatus: byStatus, Children: children}
}

func gcsStatuses(s ...domain.ReasonByStatus) []domain.ReasonByStatus { return s }

func gcsWith(status string, returns ...int) domain.ReasonByStatus {
	return domain.ReasonByStatus{Status: status, Returns: returns}
}

// gcsReasonType is a type with reason codes; a group whose counts are nil does
// not have the type.
func gcsReasonType(name string, reasons []domain.ComparedReason, counts ...*domain.ReasonReturns) domain.ComparedAgentType {
	var groups []domain.AgentTypeInGroup
	for _, c := range counts {
		if c == nil {
			groups = append(groups, domain.AgentTypeInGroup{})
			continue
		}
		in := gcsIn(gcsSuccessBlocked, 2, gcsEnded(returned("SUCCESS", 1), returned("BLOCKED", 1)))
		in.ReasonReturns = *c
		groups = append(groups, in)
	}
	t := gcsType(name, gcsSuccessBlocked, groups...)
	t.Reasons = reasons
	return t
}

func gcsCounts(known, withoutCode, malformed, unknown int) *domain.ReasonReturns {
	return &domain.ReasonReturns{Known: known, WithoutCode: withoutCode, Malformed: malformed, Unknown: unknown}
}

// gcsOpenReasons is the reason-code page of the type at the given overview row.
func gcsOpenReasons(cmp domain.GroupComparison, row, width, height int) *screens.GroupCompareScreen {
	s := gcsOpen(cmp, row, width, height)
	s.View(width, height)
	press(s, screens.KeyToggleView)
	return s
}
