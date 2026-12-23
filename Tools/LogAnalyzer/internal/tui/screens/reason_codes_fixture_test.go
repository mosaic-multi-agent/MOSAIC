package screens_test

// Fixtures of the reason code tests: the return states with the text each one
// shows, and helpers that put codes on a dispatch or a timeline entry.

import (
	"strings"

	"mosaic-log-analyzer/internal/domain"
)

const (
	reasonColumn = "reason codes"
	reasonPrefix = "Reason codes: "
	unknownCodes = "codes unknown"
)

// noReasonCodes is a known return that carried no code.
func noReasonCodes() domain.StatusReasonCodes { return domain.NewStatusReasonCodes(nil, nil) }

func codesOf(codes ...string) domain.StatusReasonCodes {
	return domain.NewStatusReasonCodes(codes, nil)
}

func malformedOf(values ...string) domain.StatusReasonCodes {
	return domain.NewStatusReasonCodes(nil, values)
}

// reasonCase is one state of a return and the text it shows.
type reasonCase struct {
	name  string
	codes domain.StatusReasonCodes
	text  string
}

// reasonCases are the states that show text.
func reasonCases() []reasonCase {
	return []reasonCase{
		{"several codes", codesOf("tests.missing_case", "tests.false_green"), "tests.false_green, tests.missing_case"},
		{"badly formatted", malformedOf("tests", "7"), `badly formatted: "tests", "7"`},
		{"counted only", domain.NewCountedStatusReasonCodes(nil, 2), "2 badly formatted"},
		{"codes and badly formatted", domain.NewStatusReasonCodes([]string{"tests.false_green"}, []string{"x"}),
			`tests.false_green; badly formatted: "x"`},
		{"codes and a counted value", domain.NewCountedStatusReasonCodes([]string{"tests.false_green"}, 1),
			"tests.false_green; 1 badly formatted"},
		{"unknown", domain.StatusReasonCodes{}, unknownCodes},
	}
}

// longCodes are codes whose text is far wider than the column of a table.
var longCodes = []string{
	"aaaa_reason.first_code_of_the_list", "bbbb_reason.second_code_of_the_list",
	"cccc_reason.third_code_of_the_list", "dddd_reason.fourth_code_of_the_list",
}

// absenceCases are the returns that a table of dispatches or invocations must
// keep quiet about.
func absenceCases() []reasonCase {
	return append(reasonCases(),
		reasonCase{"long list", codesOf(longCodes...), longCodes[0]},
		reasonCase{"control characters", malformedOf("a\nb\tc\x1b[31m"), `a\nb`},
	)
}

// reasonTexts are fragments that only a return with something to say shows.
var reasonTexts = []string{unknownCodes, "badly formatted", "tests."}

// withDispatchCodes puts the codes on the dispatch with the instance id.
func withDispatchCodes(run domain.RunReport, id string, c domain.StatusReasonCodes) domain.RunReport {
	return withDispatch(run, id, func(d *domain.Dispatch) { d.Invocation.ReasonCodes = c })
}

// withTimelineCodes puts the codes on the timeline entry and the dispatch of the id.
func withTimelineCodes(run domain.RunReport, id string, c domain.StatusReasonCodes) domain.RunReport {
	for i := range run.Timeline.Entries {
		if string(run.Timeline.Entries[i].Invocation.Actor.Instance) == id {
			run.Timeline.Entries[i].Invocation.ReasonCodes = c
		}
	}
	return withDispatchCodes(run, id, c)
}

// lineAfter is the styling-free line below the first line that holds needle, or "".
func lineAfter(view, needle string) string {
	lines := viewLines(view)
	for i, l := range lines {
		if strings.Contains(l, needle) && i+1 < len(lines) {
			return lines[i+1]
		}
	}
	return ""
}
