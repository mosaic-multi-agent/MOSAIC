package analysis_test

// Tests for the reason codes of the group comparison, by status and level.

import (
	"reflect"
	"testing"

	"mosaic-log-analyzer/internal/domain"
)

// gcReasonRuns: run 1 holds seven returns with known codes, two with unknown
// codes and an open dispatch; run 2 holds two returns with known codes.
func gcReasonRuns() []gcRun {
	bad := []string{"Bad Code"}
	return []gcRun{
		gcOf(1,
			srCoded("w#01", "writer", "BLOCKED", 1, "tests.false_green", "tests.flaky", "design.gap"),
			srCoded("w#02", "writer", "SUCCESS", 1, "tests.false_green", "design.gap"),
			srCoded("w#03", "writer", "SUCCESS", 1),
			srWith("w#04", "writer", "COMPLETED_NEEDS_ACTION", 1, domain.NewStatusReasonCodes(nil, bad)),
			srWith("w#05", "writer", "BLOCKED", 1, domain.NewStatusReasonCodes([]string{"tests.flaky"}, bad)),
			srCoded("w#06", "writer", "SUCCESS", 1, "plan.scope.wide"),
			srCoded("w#07", "writer", "BLOCKED", 1, "design.gap", "tests.flaky"),
			srWith("w#08", "writer", "SUCCESS", 1, domain.StatusReasonCodes{}),
			srCoded("w#09", "writer", "", 1, "ignored.code"),
			srOpen("w#10", "writer", 1),
		),
		gcOf(2,
			srCoded("w#01", "writer", "PARTIALLY_DONE", 1, "tests.flaky"),
			srCoded("w#02", "writer", "BLOCKED", 1, "tests.false_green"),
		),
	}
}

func gcReasons(t *testing.T) domain.ComparedAgentType {
	t.Helper()
	cmp := gcCompare(t, gcReport(t, gcReasonRuns()...), gcGroup("a", 1), gcGroup("b", 2))
	return gcType(t, cmp, "writer")
}

func gcFindReason(levels []domain.ComparedReason, code string) (domain.ComparedReason, bool) {
	for _, level := range levels {
		if level.Code == code {
			return level, true
		}
		if found, ok := gcFindReason(level.Children, code); ok {
			return found, true
		}
	}
	return domain.ComparedReason{}, false
}

// gcCodes lists the codes of the tree depth first, in list order.
func gcCodes(levels []domain.ComparedReason) []string {
	var out []string
	for _, level := range levels {
		out = append(out, level.Code)
		out = append(out, gcCodes(level.Children)...)
	}
	return out
}

func TestCompareGroups_ReasonReturnsSplitKnownFromUnknown(t *testing.T) {
	writer := gcReasons(t)

	want := domain.ReasonReturns{Known: 7, WithoutCode: 1, Malformed: 2, Unknown: 2}
	if got := writer.Groups[0].ReasonReturns; got != want {
		t.Errorf("reason returns = %+v, want %+v", got, want)
	}
	wantSecond := domain.ReasonReturns{Known: 2}
	if got := writer.Groups[1].ReasonReturns; got != wantSecond {
		t.Errorf("reason returns of the second group = %+v, want %+v", got, wantSecond)
	}
}

func TestCompareGroups_ReasonLevelsAreListedAscendingAtEveryDepth(t *testing.T) {
	writer := gcReasons(t)

	want := []string{
		"design", "design.gap",
		"plan", "plan.scope", "plan.scope.wide",
		"tests", "tests.false_green", "tests.flaky",
	}
	if got := gcCodes(writer.Reasons); !reflect.DeepEqual(got, want) {
		t.Errorf("levels = %q, want %q", got, want)
	}
}

func TestCompareGroups_AReturnCountsOncePerLevelAndGroup(t *testing.T) {
	writer := gcReasons(t)

	want := map[string][]int{
		"design":            {3, 0},
		"design.gap":        {3, 0},
		"plan":              {1, 0},
		"plan.scope":        {1, 0},
		"plan.scope.wide":   {1, 0},
		"tests":             {4, 2},
		"tests.false_green": {2, 1},
		"tests.flaky":       {3, 1},
	}
	for code, returns := range want {
		level, ok := gcFindReason(writer.Reasons, code)
		if !ok {
			t.Errorf("no level %q", code)
			continue
		}
		if !reflect.DeepEqual(level.Returns, returns) {
			t.Errorf("returns of %q = %v, want %v", code, level.Returns, returns)
		}
	}
}

func TestCompareGroups_ReasonSharesMayAddUpToMoreThanTheWhole(t *testing.T) {
	writer := gcReasons(t)
	known := writer.Groups[0].ReasonReturns

	var sum int64
	for _, level := range writer.Reasons {
		share := known.Share(level.Returns[0])
		if share.Denominator != 7 {
			t.Errorf("share of %q = %d/%d, want a base of 7", level.Code, share.Numerator, share.Denominator)
		}
		sum += share.Numerator
	}
	if sum != 8 {
		t.Errorf("first level returns add up to %d, want 8 of 7", sum)
	}
}

func TestCompareGroups_ReasonsAreSplitByStatusAcrossAllGroups(t *testing.T) {
	writer := gcReasons(t)

	want := map[string][]domain.ReasonByStatus{
		"tests": {
			{Status: "SUCCESS", Returns: []int{1, 0}},
			{Status: "PARTIALLY_DONE", Returns: []int{0, 1}},
			{Status: "BLOCKED", Returns: []int{3, 1}},
		},
		"tests.false_green": {
			{Status: "SUCCESS", Returns: []int{1, 0}},
			{Status: "BLOCKED", Returns: []int{1, 1}},
		},
		"plan.scope.wide": {{Status: "SUCCESS", Returns: []int{1, 0}}},
	}
	for code, rows := range want {
		level, ok := gcFindReason(writer.Reasons, code)
		if !ok {
			t.Errorf("no level %q", code)
			continue
		}
		if !reflect.DeepEqual(level.ByStatus, rows) {
			t.Errorf("statuses of %q = %+v, want %+v", code, level.ByStatus, rows)
		}
	}
}

func TestCompareGroups_OnlyUnknownCodesGiveNoShare(t *testing.T) {
	unknown := domain.StatusReasonCodes{}
	report := gcReport(t,
		gcOf(1,
			srWith("w#1", "writer", "SUCCESS", 1, unknown),
			srCoded("w#2", "writer", "", 1),
			srOpen("w#3", "writer", 1),
		),
		gcOf(2, srCoded("w#1", "writer", "SUCCESS", 1)),
	)

	cmp := gcCompare(t, report, gcGroup("unknown", 1), gcGroup("without", 2))
	writer := gcType(t, cmp, "writer")

	got := writer.Groups[0].ReasonReturns
	if got != (domain.ReasonReturns{Unknown: 2}) {
		t.Errorf("reason returns = %+v, want only 2 unknown", got)
	}
	assertUndefined(t, "share over only unknown codes", got.Share(0))
	assertShare(t, "share over a return without a code", writer.Groups[1].ReasonReturns.Share(0), 0, 1)
	if writer.Reasons != nil {
		t.Errorf("reasons = %q, want none", gcCodes(writer.Reasons))
	}
}

func TestCompareGroups_ReasonsAndStatusCodesArePerAgentType(t *testing.T) {
	report := gcReport(t, gcOf(1,
		srCoded("w#1", "writer", "BLOCKED", 1, "tests.flaky"),
		srCoded("w#2", "writer", "SUCCESS", 1),
		srCoded("r#3", "reviewer", "COMPLETED_NEEDS_ACTION", 1, "design.gap"),
		srWith("r#4", "reviewer", "PARTIALLY_DONE", 1, domain.StatusReasonCodes{}),
	))
	cases := []struct {
		agentType string
		statuses  []string
		returns   domain.ReasonReturns
		levels    []string
	}{
		{"writer", []string{"SUCCESS", "BLOCKED"},
			domain.ReasonReturns{Known: 2, WithoutCode: 1}, []string{"tests", "tests.flaky"}},
		{"reviewer", []string{"COMPLETED_NEEDS_ACTION", "PARTIALLY_DONE"},
			domain.ReasonReturns{Known: 1, Unknown: 1}, []string{"design", "design.gap"}},
	}

	cmp := gcCompare(t, report, gcGroup("a", 1))

	for _, tc := range cases {
		t.Run(tc.agentType, func(t *testing.T) {
			got := gcType(t, cmp, tc.agentType)

			if !reflect.DeepEqual(got.StatusCodes, tc.statuses) {
				t.Errorf("status codes = %q, want %q", got.StatusCodes, tc.statuses)
			}
			if got.Groups[0].ReasonReturns != tc.returns {
				t.Errorf("reason returns = %+v, want %+v", got.Groups[0].ReasonReturns, tc.returns)
			}
			if codes := gcCodes(got.Reasons); !reflect.DeepEqual(codes, tc.levels) {
				t.Errorf("levels = %q, want %q", codes, tc.levels)
			}
		})
	}
}

func TestReasonReturns_ShareIsOverKnownReturns(t *testing.T) {
	r := domain.ReasonReturns{Known: 4, Unknown: 6}

	assertShare(t, "share", r.Share(3), 3, 4)
	assertUndefined(t, "share without known returns", domain.ReasonReturns{Unknown: 1}.Share(0))
}
