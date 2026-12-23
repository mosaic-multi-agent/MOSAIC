package analysis_test

// Tests for the reason code counts of the by-status view (RunReport.ByStatus).
//
// Rules under test:
//   - Every count is a number of dispatches of the status group.
//   - A dispatch counts once under each of its full codes, never under a parent
//     level, so the counts can add up to more than the dispatches.
//   - A dispatch with badly formatted values counts once as badly formatted,
//     also when it has codes too or the values are known only by number.
//   - A returned dispatch whose codes are unknown counts as unknown.
//   - Open dispatches and returns without a code count nowhere.
//   - Codes are listed ascending.
//   - Status splits of the reason figures carry no counts.

import (
	"reflect"
	"testing"

	"mosaic-log-analyzer/internal/domain"
)

// srCountRow is the reason counts of one status group.
type srCountRow struct {
	kind    domain.StatusKind
	code    string
	reasons domain.StatusReasonCounts
}

func srReported(status string, reasons domain.StatusReasonCounts) srCountRow {
	return srCountRow{kind: domain.StatusReported, code: status, reasons: reasons}
}

// srCodeCounts are the counts of a group with only well formatted codes.
func srCodeCounts(codes ...domain.ReasonCodeCount) domain.StatusReasonCounts {
	return domain.StatusReasonCounts{Codes: codes}
}

func srCode(code string, dispatches int) domain.ReasonCodeCount {
	return domain.ReasonCodeCount{Code: code, Dispatches: dispatches}
}

func srAssertReasons(t *testing.T, name string, groups []domain.StatusGroup, want ...srCountRow) {
	t.Helper()
	var got []srCountRow
	for _, g := range groups {
		got = append(got, srCountRow{g.Kind, g.Code, g.Reasons})
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("%s: reason counts per status = %+v, want %+v", name, got, want)
	}
}

// srTypeGroups returns the status groups of one agent type.
func srTypeGroups(t *testing.T, run domain.RunReport, agentType string) []domain.StatusGroup {
	t.Helper()
	for _, a := range run.ByStatus.ByAgentType {
		if a.AgentType == agentType {
			return a.Groups
		}
	}
	t.Fatalf("no status groups for agent type %q", agentType)
	return nil
}

func TestByStatusReasons_SeveralCodesOnOneDispatch_CountUnderEachFullCode(t *testing.T) {
	run := srPrice(t,
		srCoded("w#1", "writer", "BLOCKED", 1, "tests.false_green", "plan.unclear", "tests.missing"),
		srCoded("w#2", "writer", "BLOCKED", 1, "tests.false_green"))

	want := srReported("BLOCKED", srCodeCounts(
		srCode("plan.unclear", 1),
		srCode("tests.false_green", 2),
		srCode("tests.missing", 1)))
	srAssertReasons(t, "run", run.ByStatus.Run, want)
	srAssertReasons(t, "writer", srTypeGroups(t, run, "writer"), want)
}

func TestByStatusReasons_SameCodeUnderDifferentStatuses_IsCountedPerStatus(t *testing.T) {
	run := srPrice(t,
		srCoded("w#1", "writer", "BLOCKED", 1, "plan.unclear"),
		srCoded("w#2", "writer", "BLOCKED", 1, "plan.unclear"),
		srCoded("w#3", "writer", "SUCCESS", 1, "plan.unclear"),
		srCoded("w#4", "writer", "WEIRD", 1, "design.unclear"))

	want := []srCountRow{
		srReported("SUCCESS", srCodeCounts(srCode("plan.unclear", 1))),
		srReported("BLOCKED", srCodeCounts(srCode("plan.unclear", 2))),
		srReported("WEIRD", srCodeCounts(srCode("design.unclear", 1))),
	}
	srAssertReasons(t, "run", run.ByStatus.Run, want...)
	srAssertReasons(t, "writer", srTypeGroups(t, run, "writer"), want...)
}

func TestByStatusReasons_SameCodeAcrossAgentTypes_IsCountedPerTypeAndSummedForTheRun(t *testing.T) {
	run := srPrice(t,
		srCoded("w#1", "writer", "BLOCKED", 1, "plan.unclear"),
		srCoded("r#1", "reviewer", "BLOCKED", 1, "plan.unclear", "tests.missing"),
		srCoded("r#2", "reviewer", "BLOCKED", 1, "plan.unclear"),
		srCoded("u#1", "", "BLOCKED", 1, "tests.missing"))

	srAssertReasons(t, "run", run.ByStatus.Run,
		srReported("BLOCKED", srCodeCounts(srCode("plan.unclear", 3), srCode("tests.missing", 2))))
	srAssertReasons(t, "writer", srTypeGroups(t, run, "writer"),
		srReported("BLOCKED", srCodeCounts(srCode("plan.unclear", 1))))
	srAssertReasons(t, "reviewer", srTypeGroups(t, run, "reviewer"),
		srReported("BLOCKED", srCodeCounts(srCode("plan.unclear", 2), srCode("tests.missing", 1))))
	srAssertReasons(t, "unknown type", srTypeGroups(t, run, ""),
		srReported("BLOCKED", srCodeCounts(srCode("tests.missing", 1))))
}

func TestByStatusReasons_RepeatedAnalysis_ListsCodesAscending(t *testing.T) {
	dispatches := []srDispatch{
		srCoded("w#1", "writer", "BLOCKED", 1, "h.x", "c.x", "f.x", "a.y"),
		srCoded("w#2", "writer", "BLOCKED", 1, "e.x", "a.x", "g.x"),
		srCoded("w#3", "writer", "BLOCKED", 1, "d.x", "b.x"),
	}
	want := srReported("BLOCKED", srCodeCounts(
		srCode("a.x", 1), srCode("a.y", 1), srCode("b.x", 1), srCode("c.x", 1), srCode("d.x", 1),
		srCode("e.x", 1), srCode("f.x", 1), srCode("g.x", 1), srCode("h.x", 1)))

	for range 20 {
		run := srPrice(t, dispatches...)

		srAssertReasons(t, "run", run.ByStatus.Run, want)
		srAssertReasons(t, "writer", srTypeGroups(t, run, "writer"), want)
		if t.Failed() {
			return
		}
	}
}

func TestByStatusReasons_BadlyFormattedValues_CountEachDispatchOnce(t *testing.T) {
	run := srPrice(t,
		srWith("w#1", "writer", "BLOCKED", 1, domain.NewStatusReasonCodes(nil, []string{"Bad One", "bad", "BAD.TWO"})),
		srWith("w#2", "writer", "BLOCKED", 1, domain.NewCountedStatusReasonCodes(nil, 2)),
		srWith("w#3", "writer", "BLOCKED", 1, domain.NewStatusReasonCodes([]string{"a.x"}, []string{"bad"})),
		srWith("r#1", "reviewer", "BLOCKED", 1, domain.NewCountedStatusReasonCodes([]string{"a.x"}, 3)),
		srCoded("r#2", "reviewer", "SUCCESS", 1, "a.x"))

	success := srReported("SUCCESS", srCodeCounts(srCode("a.x", 1)))
	srAssertReasons(t, "run", run.ByStatus.Run, success,
		srReported("BLOCKED", domain.StatusReasonCounts{
			Codes: []domain.ReasonCodeCount{srCode("a.x", 2)}, Malformed: 4}))
	srAssertReasons(t, "writer", srTypeGroups(t, run, "writer"),
		srReported("BLOCKED", domain.StatusReasonCounts{
			Codes: []domain.ReasonCodeCount{srCode("a.x", 1)}, Malformed: 3}))
	srAssertReasons(t, "reviewer", srTypeGroups(t, run, "reviewer"), success,
		srReported("BLOCKED", domain.StatusReasonCounts{
			Codes: []domain.ReasonCodeCount{srCode("a.x", 1)}, Malformed: 1}))
}

func TestByStatusReasons_UnknownCodes_CountReturnedDispatchesOnly(t *testing.T) {
	var unknown domain.StatusReasonCodes
	run := srPrice(t,
		srWith("w#1", "writer", "SUCCESS", 1, unknown),
		srWith("w#2", "writer", "SUCCESS", 1, unknown),
		srCoded("w#3", "writer", "SUCCESS", 1, "a.x"),
		srWith("w#4", "writer", "", 1, unknown),
		srCoded("w#5", "writer", "", 1, "b.x"),
		srOpen("w#6", "writer", 1),
		srOpen("t#1", "tester", 1))

	want := []srCountRow{
		srReported("SUCCESS", domain.StatusReasonCounts{
			Codes: []domain.ReasonCodeCount{srCode("a.x", 1)}, Unknown: 2}),
		{kind: domain.StatusNone, reasons: domain.StatusReasonCounts{
			Codes: []domain.ReasonCodeCount{srCode("b.x", 1)}, Unknown: 1}},
		{kind: domain.StatusOpen},
	}
	srAssertReasons(t, "run", run.ByStatus.Run, want...)
	srAssertReasons(t, "writer", srTypeGroups(t, run, "writer"), want...)
	srAssertReasons(t, "tester", srTypeGroups(t, run, "tester"), srCountRow{kind: domain.StatusOpen})
}

func TestByStatusReasons_ReturnsWithoutCode_CountNowhere(t *testing.T) {
	run := srPrice(t,
		srCoded("w#1", "writer", "SUCCESS", 1),
		srCoded("w#2", "writer", "SUCCESS", 1),
		srCoded("w#3", "writer", "BLOCKED", 1),
		srCoded("w#4", "writer", "BLOCKED", 1, "a.x"))

	srAssertReasons(t, "run", run.ByStatus.Run,
		srReported("SUCCESS", domain.StatusReasonCounts{}),
		srReported("BLOCKED", srCodeCounts(srCode("a.x", 1))))
}

func TestByStatusReasons_StatusSplitsOfTheReasonFigures_CarryNoCounts(t *testing.T) {
	figures := srFigures(t,
		srWith("w#1", "writer", "BLOCKED", 1, domain.NewStatusReasonCodes([]string{"a.x"}, []string{"bad"})),
		srCoded("w#2", "writer", "SUCCESS", 1))

	srAssertReasons(t, "level split", srLevel(t, figures, "a.x").ByStatus,
		srReported("BLOCKED", domain.StatusReasonCounts{}))
	srAssertReasons(t, "without code split", figures.WithoutCode.ByStatus,
		srReported("SUCCESS", domain.StatusReasonCounts{}))
}
