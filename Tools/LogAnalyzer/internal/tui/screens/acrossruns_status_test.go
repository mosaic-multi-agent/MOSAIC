package screens_test

// Across runs: how many of the loaded runs both pages cover, and how the
// dispatches of each agent type ended. The screen is fed finished figures.

import (
	"regexp"
	"strings"
	"testing"

	"mosaic-log-analyzer/internal/domain"
	"mosaic-log-analyzer/internal/tui/screens"
)

const unlistedStatus = "ZETA_UNLISTED_OUTCOME_CODE"

// coveringReport loads total runs of which the across-runs figures cover the
// first covered ones.
func coveringReport(covered, total int) domain.Report {
	report := manyAcrossRunsReport(covered)
	report.Runs = manyListedRuns(total).Runs
	return report
}

func TestAcrossRuns_BothPagesStateHowManyRunsAreCovered(t *testing.T) {
	colourOff(t)
	cases := map[string]struct {
		covered, total int
		want           string
	}{
		"some runs": {3, 5, "3 of 5 runs"},
		"one run":   {1, 5, "1 of 5 runs"},
		"all runs":  {5, 5, "5 runs"},
	}
	for name, c := range cases {
		for _, width := range []int{80, wideW} {
			report := coveringReport(c.covered, c.total)
			views := map[string]string{
				"tables":  acrossScreen(report, width, tallH).View(width, tallH),
				"reasons": acrossReasonsView(report, width, tallH),
			}
			for page, view := range views {
				header := viewLines(view)[0]
				if !strings.Contains(header, c.want) {
					t.Errorf("%s, %s page at %d columns: header must state %q: %q", name, page, width, c.want, header)
				}
				if c.covered == c.total && strings.Contains(header, " of ") {
					t.Errorf("%s, %s page: a full coverage names no total: %q", name, page, header)
				}
			}
		}
	}
}

func statusOutcomes(noStatus, open int, codes ...domain.StatusCount) domain.StatusOutcomes {
	out := domain.StatusOutcomes{Codes: codes, NoStatus: noStatus, Open: open}
	for _, c := range codes {
		out.Returned += c.Dispatches
	}
	return out
}

func returned(code string, n int) domain.StatusCount {
	return domain.StatusCount{Code: code, Dispatches: n}
}

// typeEnding is an agent type whose dispatches ended as outcomes says. All its
// money and ratios are known, so the tables themselves show no absent marker.
func typeEnding(agentType string, outcomes domain.StatusOutcomes) domain.AgentTypeAcrossRuns {
	dispatches := outcomes.Returned + outcomes.NoStatus + outcomes.Open
	one := domain.Ratio{Numerator: 1, Denominator: 1}
	return domain.AgentTypeAcrossRuns{
		AgentType: agentType, Runs: 1,
		Figures:           domain.GroupFigures{Invocations: dispatches, Totals: acrossTotals(500, true), Open: outcomes.Open},
		PerRunInvocations: one, PerRunTokens: one,
		PerRunMoney: domain.MoneyStats{Basis: 1, Min: known(500), Max: known(500), Average: known(500), Complete: true},
		Statuses:    outcomes,
	}
}

func statusReport(types ...domain.AgentTypeAcrossRuns) domain.Report {
	report := manyAcrossRunsReport(1)
	report.AcrossRuns.ByAgentType = types
	return report
}

func oneLine(s string) string { return strings.Join(strings.Fields(s), " ") }

// flatView is the tables page as one line, so a wrapped entry reads like an
// unwrapped one.
func flatView(report domain.Report, width, height int) string {
	return oneLine(stripStyling(acrossScreen(report, width, height).View(width, height)))
}

// flatBody is flatView without the header line, whose title holds the same dash
// as the absent marker.
func flatBody(report domain.Report, width, height int) string {
	view := acrossScreen(report, width, height).View(width, height)
	return oneLine(stripStyling(strings.Join(viewLines(view)[1:], "\n")))
}

// assertLabelledCount accepts "label N" and "N label".
func assertLabelledCount(t *testing.T, text, label, count string) {
	t.Helper()
	re := regexp.MustCompile(`\b` + label + `\b\D{0,20}?\b` + count + `\b|\b` + count + `\s+` + label + `\b`)
	if !re.MatchString(text) {
		t.Errorf("view must state %s for %q\n%s", count, label, text)
	}
}

var statusBoundaryRE = regexp.MustCompile(`\b(SUCCESS|COMPLETED_NEEDS_ACTION|PARTIALLY_DONE|NEEDS_CLARIFICATION|CAPABILITY_EXCEEDED|BLOCKED|` +
	unlistedStatus + `)\b|` + screens.NoStatusLabel)

// statusEntries are the texts following each mention of code, up to the next
// status.
func statusEntries(text, code string) []string {
	var out []string
	for _, at := range regexp.MustCompile(`\b`+code+`\b`).FindAllStringIndex(text, -1) {
		rest := text[at[1]:]
		if next := statusBoundaryRE.FindStringIndex(rest); next != nil {
			rest = rest[:next[0]]
		}
		out = append(out, rest[:min(len(rest), 80)])
	}
	return out
}

// assertEntry checks that some mention of code carries the count and percentage.
func assertEntry(t *testing.T, text, code, count, percent string) {
	t.Helper()
	countRE := regexp.MustCompile(`(^|[\s(:×])` + count + `($|[\s),;])`)
	percentRE := regexp.MustCompile(`(^|[^\d<.])` + regexp.QuoteMeta(percent))
	for _, entry := range statusEntries(text, code) {
		if countRE.MatchString(entry) && percentRE.MatchString(entry) {
			return
		}
	}
	t.Errorf("%s must be shown with count %s and %s; entries %q\n%s", code, count, percent, statusEntries(text, code), text)
}

// mixedReport has 40 returned dispatches beside 2 without a status and 4 open,
// so shares of all 46 dispatches differ from shares of the returned ones.
func mixedReport() domain.Report {
	return statusReport(typeEnding("coder", statusOutcomes(2, 4,
		returned("SUCCESS", 11), returned("COMPLETED_NEEDS_ACTION", 25),
		returned("BLOCKED", 1), returned(unlistedStatus, 3))))
}

func TestAcrossRuns_EveryReturnedStatusHasItsCountAndShareOfReturns(t *testing.T) {
	colourOff(t)

	text := flatView(mixedReport(), 200, tallH)

	assertEntry(t, text, "SUCCESS", "11", "28%")
	assertEntry(t, text, "COMPLETED_NEEDS_ACTION", "25", "63%")
	assertEntry(t, text, "BLOCKED", "1", "3%")
	assertEntry(t, text, unlistedStatus, "3", "8%")
}

func TestAcrossRuns_StatusesFollowTheOrderOfTheFigures(t *testing.T) {
	colourOff(t)
	text := flatView(mixedReport(), 200, tallH)

	last := -1
	for _, code := range []string{"SUCCESS", "COMPLETED_NEEDS_ACTION", "BLOCKED", unlistedStatus} {
		at := strings.Index(text, code)
		if at <= last {
			t.Fatalf("%s is missing or out of order\n%s", code, text)
		}
		last = at
	}
}

func TestAcrossRuns_DispatchesWithoutAStatusAndOpenOnesAreCountedApart(t *testing.T) {
	colourOff(t)

	text := flatView(mixedReport(), 200, tallH)

	assertLabelledCount(t, text, screens.NoStatusLabel, "2")
	assertLabelledCount(t, text, screens.OpenLabel, "4")
}

func TestAcrossRuns_ZeroNoStatusAndOpenAreNotMentioned(t *testing.T) {
	colourOff(t)
	report := statusReport(typeEnding("coder", statusOutcomes(0, 0, returned("SUCCESS", 7))))

	text := flatView(report, 200, tallH)

	assertEntry(t, text, "SUCCESS", "7", "100%")
	assertNotContains(t, text, screens.NoStatusLabel)
	if regexp.MustCompile(`\b` + screens.OpenLabel + `\b`).MatchString(text) {
		t.Errorf("no open dispatch, but the view mentions one\n%s", text)
	}
}

func TestAcrossRuns_SharesUseTheWholePercentRule(t *testing.T) {
	colourOff(t)
	cases := map[string]struct {
		codes []domain.StatusCount
		want  map[string][2]string
	}{
		"below one percent": {
			[]domain.StatusCount{returned("SUCCESS", 299), returned("BLOCKED", 1)},
			map[string][2]string{"SUCCESS": {"299", "100%"}, "BLOCKED": {"1", "<1%"}},
		},
		"half rounds up": {
			[]domain.StatusCount{returned("SUCCESS", 7), returned("BLOCKED", 1)},
			map[string][2]string{"SUCCESS": {"7", "88%"}, "BLOCKED": {"1", "13%"}},
		},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			text := flatView(statusReport(typeEnding("coder", statusOutcomes(0, 0, c.codes...))), 200, tallH)

			for code, w := range c.want {
				assertEntry(t, text, code, w[0], w[1])
			}
		})
	}
}

func TestAcrossRuns_EachAgentTypeShowsItsOwnStatuses(t *testing.T) {
	colourOff(t)
	report := statusReport(
		typeEnding("alphabuilder", statusOutcomes(0, 0, returned("SUCCESS", 3), returned("BLOCKED", 1))),
		typeEnding("betachecker", statusOutcomes(0, 0, returned("SUCCESS", 13), returned("PARTIALLY_DONE", 7))),
	)

	text := flatView(report, 200, tallH)

	assertEntry(t, text, "SUCCESS", "3", "75%")
	assertEntry(t, text, "SUCCESS", "13", "65%")
	owners := map[string]string{"BLOCKED": "alphabuilder", "PARTIALLY_DONE": "betachecker"}
	for code, owner := range owners {
		at := strings.Index(text, code)
		if at < 0 {
			t.Fatalf("%s is not shown\n%s", code, text)
		}
		before := text[:at]
		a, b := strings.LastIndex(before, "alphabuilder"), strings.LastIndex(before, "betachecker")
		nearest := "alphabuilder"
		if b > a {
			nearest = "betachecker"
		}
		if nearest != owner {
			t.Errorf("%s must be shown under %s, the nearest type before it is %s\n%s", code, owner, nearest, text)
		}
	}
}

func TestAcrossRuns_ATypeThatReturnedNoStatusShowsTheAbsentMarker(t *testing.T) {
	colourOff(t)
	report := statusReport(typeEnding("silent", statusOutcomes(2, 1)))

	text := flatBody(report, 200, tallH)

	assertContains(t, text, screens.AbsentMarker, screens.NoStatusLabel)
	// The only percentages left are the cost shares of the one run and one type.
	if n := strings.Count(text, "%"); n != 2 {
		t.Errorf("a type without a returned status has no status share; %d percentages shown\n%s", n, text)
	}
}

func allStatusesReport() domain.Report {
	codes := []domain.StatusCount{}
	for _, code := range []string{"SUCCESS", "COMPLETED_NEEDS_ACTION", "PARTIALLY_DONE", "NEEDS_CLARIFICATION",
		"CAPABILITY_EXCEEDED", "BLOCKED", unlistedStatus} {
		codes = append(codes, returned(code, 2))
	}
	return statusReport(typeEnding("coder", statusOutcomes(5, 3, codes...)))
}

func TestAcrossRuns_AtEightyColumnsNoStatusIsDropped(t *testing.T) {
	colourOff(t)
	report := allStatusesReport()

	view := stripStyling(acrossScreen(report, 80, 200).View(80, 200))

	assertFitsWidth(t, view, 80)
	text := oneLine(view)
	for _, c := range report.AcrossRuns.ByAgentType[0].Statuses.Codes {
		assertEntry(t, text, c.Code, "2", "14%")
	}
	assertLabelledCount(t, text, screens.NoStatusLabel, "5")
	assertLabelledCount(t, text, screens.OpenLabel, "3")
}

func TestAcrossRuns_StatusesOnAShortTerminalAreReachedByScrolling(t *testing.T) {
	colourOff(t)
	const width, height = 80, 10
	s := acrossScreen(allStatusesReport(), width, height)
	seen := stripStyling(s.View(width, height))

	for range 60 {
		press(s, "down")
		view := stripStyling(s.View(width, height))
		assertFits(t, view, height)
		seen += "\n" + view
	}

	assertContains(t, seen, "SUCCESS", "CAPABILITY_EXCEEDED", unlistedStatus)
	assertLabelledCount(t, oneLine(seen), screens.NoStatusLabel, "5")
	assertLabelledCount(t, oneLine(seen), screens.OpenLabel, "3")
}
