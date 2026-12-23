package analysis_test

import (
	"reflect"
	"testing"

	"mosaic-log-analyzer/internal/domain"
)

func TestStatusReasonOutside_ReturnsWithoutCodeAreSplitByStatusAndAgentType(t *testing.T) {
	f := srFigures(t,
		srCoded("w#1", "writer", "SUCCESS", 1),
		srCoded("w#2", "writer", "", 2),
		srCoded("r#1", "reviewer", "BLOCKED", 4),
		srCoded("z#1", "", "SUCCESS", 8),
		srCoded("w#3", "writer", "BLOCKED", 100, "plan.unclear"),
		srOpen("w#4", "writer", 100),
	)

	rwAssertGroup(t, "without code", f.WithoutCode.Figures, 4, 15*3000)
	wantStatus := []srStatusRow{
		{domain.StatusReported, "SUCCESS", 2},
		{domain.StatusReported, "BLOCKED", 1},
		{domain.StatusNone, "", 1},
	}
	if got := srStatusRows(f.WithoutCode.ByStatus); !reflect.DeepEqual(got, wantStatus) {
		t.Errorf("status split = %v, want %v", got, wantStatus)
	}
	wantTypes := []srTypeRow{{"reviewer", 1}, {"writer", 2}, {"", 1}}
	if got := srTypeRows(f.WithoutCode.ByAgentType); !reflect.DeepEqual(got, wantTypes) {
		t.Fatalf("agent type split = %v, want %v", got, wantTypes)
	}
	if len(f.WithoutCode.ByStatus) != len(wantStatus) {
		t.FailNow()
	}
	rwAssertGroup(t, "SUCCESS", f.WithoutCode.ByStatus[0].Figures, 2, (1+8)*3000)
	rwAssertGroup(t, "writer", f.WithoutCode.ByAgentType[1].Figures, 2, (1+2)*3000)
}

func TestStatusReasonOutside_RunWithoutReturnsHasZeroFiguresAndNoLists(t *testing.T) {
	f := srFigures(t, srOpen("w#1", "writer", 100), srOpen("w#2", "reviewer", 200))

	if f.Returns != 0 || f.Unknown.Returns != 0 {
		t.Errorf("returns = %d, unknown = %d, want 0 and 0", f.Returns, f.Unknown.Returns)
	}
	if f.Tree != nil {
		t.Errorf("tree = %v, want nil", srCodesInOrder(f.Tree))
	}
	rwAssertEmptyGroup(t, "without code", f.WithoutCode.Figures)
	if f.WithoutCode.ByStatus != nil || f.WithoutCode.ByAgentType != nil {
		t.Errorf("splits without code = %v and %v, want nil",
			f.WithoutCode.ByStatus, f.WithoutCode.ByAgentType)
	}
	if !reflect.DeepEqual(f.Malformed, domain.MalformedReasonCodes{}) {
		t.Errorf("badly formatted = %+v, want none", f.Malformed)
	}
}

func TestStatusReasonOutside_BadlyFormattedOnlyIsInNeitherTreeNorWithoutCode(t *testing.T) {
	f := srFigures(t,
		srWith("w#1", "writer", "BLOCKED", 10, domain.NewStatusReasonCodes(nil, []string{"tests"})),
	)

	if f.Tree != nil {
		t.Errorf("tree = %v, want nil", srCodesInOrder(f.Tree))
	}
	if f.WithoutCode.Figures.Invocations != 0 || f.Unknown.Returns != 0 {
		t.Errorf("without code = %d, unknown = %d, want 0 and 0",
			f.WithoutCode.Figures.Invocations, f.Unknown.Returns)
	}
	want := domain.MalformedReasonCodes{
		Values:  []domain.MalformedReasonCode{{Text: "tests", Returns: 1}},
		Count:   1,
		Returns: 1,
	}
	if !reflect.DeepEqual(f.Malformed, want) {
		t.Errorf("badly formatted = %+v, want %+v", f.Malformed, want)
	}
}

func TestStatusReasonOutside_BadlyFormattedValuesAreMergedByTextAndSorted(t *testing.T) {
	f := srFigures(t,
		srWith("w#1", "writer", "BLOCKED", 1, domain.NewStatusReasonCodes(nil, []string{"zeta", "7", "7"})),
		srWith("w#2", "writer", "BLOCKED", 1, domain.NewStatusReasonCodes(nil, []string{"Alpha", "zeta"})),
	)

	want := domain.MalformedReasonCodes{
		Values: []domain.MalformedReasonCode{
			{Text: "7", Returns: 1},
			{Text: "Alpha", Returns: 1},
			{Text: "zeta", Returns: 2},
		},
		Count:   5,
		Returns: 2,
	}
	if !reflect.DeepEqual(f.Malformed, want) {
		t.Errorf("badly formatted = %+v, want %+v", f.Malformed, want)
	}
}

func TestStatusReasonOutside_ValuesKnownOnlyByNumberAreCounted(t *testing.T) {
	f := srFigures(t,
		srWith("w#1", "writer", "BLOCKED", 1, domain.NewCountedStatusReasonCodes(nil, 2)),
		srWith("w#2", "writer", "BLOCKED", 1, domain.NewCountedStatusReasonCodes([]string{"a.x"}, 1)),
		srWith("w#3", "writer", "BLOCKED", 1, domain.NewStatusReasonCodes(nil, []string{"bad"})),
	)

	want := domain.MalformedReasonCodes{
		Values:      []domain.MalformedReasonCode{{Text: "bad", Returns: 1}},
		Count:       4,
		Returns:     3,
		TextNotKept: 3,
	}
	if !reflect.DeepEqual(f.Malformed, want) {
		t.Errorf("badly formatted = %+v, want %+v", f.Malformed, want)
	}
	srAssertCounts(t, f, map[string]int{"a": 1, "a.x": 1})
	if f.WithoutCode.Figures.Invocations != 0 {
		t.Errorf("without code = %d, want 0", f.WithoutCode.Figures.Invocations)
	}
}

func TestStatusReasonOutside_UnknownCodesAreNotReturnsWithoutCode(t *testing.T) {
	f := srFigures(t,
		srWith("w#1", "writer", "BLOCKED", 10, domain.StatusReasonCodes{}),
		srWith("w#2", "writer", "SUCCESS", 10, domain.StatusReasonCodes{}),
		srCoded("w#3", "writer", "SUCCESS", 10),
	)

	if f.Unknown.Returns != 2 {
		t.Errorf("unknown = %d, want 2", f.Unknown.Returns)
	}
	if f.WithoutCode.Figures.Invocations != 1 {
		t.Errorf("without code = %d, want 1", f.WithoutCode.Figures.Invocations)
	}
}

func TestStatusReasonOutside_EveryReturnIsCountedInItsPlace(t *testing.T) {
	f := srFigures(t,
		srCoded("w#1", "writer", "BLOCKED", 1, "a.x"),
		srWith("w#2", "writer", "BLOCKED", 1, domain.NewStatusReasonCodes([]string{"a.y"}, []string{"bad"})),
		srWith("w#3", "writer", "BLOCKED", 1, domain.NewStatusReasonCodes(nil, []string{"bad"})),
		srCoded("w#4", "writer", "SUCCESS", 1),
		srWith("w#5", "writer", "SUCCESS", 1, domain.StatusReasonCodes{}),
		srOpen("w#6", "writer", 1),
	)

	got := map[string]int{
		"returns":         f.Returns,
		"without code":    f.WithoutCode.Figures.Invocations,
		"badly formatted": f.Malformed.Returns,
		"unknown":         f.Unknown.Returns,
	}
	want := map[string]int{"returns": 5, "without code": 1, "badly formatted": 2, "unknown": 1}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("figures = %v, want %v", got, want)
	}
	srAssertCounts(t, f, map[string]int{"a": 2, "a.x": 1, "a.y": 1})
}
