package analysis_test

// Tests for the group comparison: sizes, statuses, missing agent types, models,
// and the parity of runs loaded from logs and from a digest.

import (
	"context"
	"path/filepath"
	"reflect"
	"testing"

	"mosaic-log-analyzer/internal/analysis"
	"mosaic-log-analyzer/internal/digest"
	"mosaic-log-analyzer/internal/domain"
)

// gcSizeRuns: run 1 and 2 hold coders, run 3 (provisional) only testers and a
// dispatch of unknown type, run 4 belongs to no group.
func gcSizeRuns() []gcRun {
	third := gcOf(3, srCoded("t#1", "tester", "SUCCESS", 1), srCoded("x#2", "", "SUCCESS", 1))
	third.provisional = true
	return []gcRun{
		gcOf(1,
			srCoded("c#1", "coder", "SUCCESS", 1),
			srCoded("c#2", "coder", "BLOCKED", 1),
			srCoded("t#3", "tester", "SUCCESS", 1),
		),
		gcOf(2,
			srCoded("c#1", "coder", "custom_code", 1),
			srCoded("c#2", "coder", "", 1),
			srOpen("c#3", "coder", 1),
		),
		third,
		gcOf(4, srCoded("g#1", "ghost", "SUCCESS", 1)),
	}
}

func TestCompareGroups_GroupsKeepRequestOrderAndCountTheirRuns(t *testing.T) {
	report := gcReport(t, gcSizeRuns()...)

	cmp := gcCompare(t, report, gcGroup("later", 3, 2), gcGroup("first", 1), gcGroup("empty"))

	want := []struct {
		name              string
		runs, provisional int
		dispatches        int
	}{
		{"later", 2, 1, 5},
		{"first", 1, 0, 3},
		{"empty", 0, 0, 0},
	}
	for i, w := range want {
		g := cmp.Groups[i]
		if g.Name != w.name || g.Runs != w.runs || g.ProvisionalRuns != w.provisional || g.Subagents.Invocations != w.dispatches {
			t.Errorf("group %d = %q runs %d provisional %d dispatches %d, want %+v",
				i, g.Name, g.Runs, g.ProvisionalRuns, g.Subagents.Invocations, w)
		}
	}
}

func TestCompareGroups_TypesAreThoseOfAnyGroupWithUnknownTypeLast(t *testing.T) {
	report := gcReport(t, gcSizeRuns()...)

	cmp := gcCompare(t, report, gcGroup("a", 1), gcGroup("b", 3))

	want := []string{"coder", "tester", ""}
	if got := gcTypeNames(cmp); !reflect.DeepEqual(got, want) {
		t.Errorf("types = %q, want %q", got, want)
	}
}

func TestCompareGroups_SizeAndStatusCountsOfAType(t *testing.T) {
	report := gcReport(t, gcSizeRuns()...)

	cmp := gcCompare(t, report, gcGroup("a", 1, 2, 3), gcGroup("b", 3))
	coder := gcIn(t, cmp, "coder", 0)

	if !coder.Present || coder.Figures.Runs != 2 || coder.Figures.Figures.Invocations != 5 {
		t.Errorf("present %v, runs %d, dispatches %d, want true, 2, 5",
			coder.Present, coder.Figures.Runs, coder.Figures.Figures.Invocations)
	}
	st := coder.Figures.Statuses
	if st.Returned != 3 || st.NoStatus != 1 || st.Open != 1 {
		t.Errorf("returned %d, no status %d, open %d, want 3, 1, 1", st.Returned, st.NoStatus, st.Open)
	}
	assertShare(t, "SUCCESS share", st.Share("SUCCESS"), 1, 3)
	assertShare(t, "BLOCKED share", st.Share("BLOCKED"), 1, 3)
	assertShare(t, "custom_code share", st.Share("custom_code"), 1, 3)
}

func TestCompareGroups_UnknownAgentTypeHasItsOwnFigures(t *testing.T) {
	report := gcReport(t, gcSizeRuns()...)

	cmp := gcCompare(t, report, gcGroup("a", 1, 2, 3), gcGroup("b", 1))
	unknown := gcIn(t, cmp, "", 0)

	if !unknown.Present || unknown.Figures.Runs != 1 || unknown.Figures.Figures.Invocations != 1 {
		t.Errorf("present %v, runs %d, dispatches %d, want true, 1, 1",
			unknown.Present, unknown.Figures.Runs, unknown.Figures.Figures.Invocations)
	}
	if got := unknown.Figures.Statuses.Returned; got != 1 {
		t.Errorf("returned = %d, want 1", got)
	}
	assertShare(t, "SUCCESS share", unknown.Figures.Statuses.Share("SUCCESS"), 1, 1)
	if gcIn(t, cmp, "", 1).Present {
		t.Error("the unknown type must be missing in a group without such a dispatch")
	}
}

func TestCompareGroups_StatusCodesCoverAllGroupsInTheUsualOrder(t *testing.T) {
	report := gcReport(t,
		gcOf(1, srCoded("c#1", "coder", "zeta", 1), srCoded("c#2", "coder", "BLOCKED", 1)),
		gcOf(2, srCoded("c#1", "coder", "alpha", 1), srCoded("c#2", "coder", "SUCCESS", 1)),
	)

	cmp := gcCompare(t, report, gcGroup("a", 1), gcGroup("b", 2))

	want := []string{"SUCCESS", "BLOCKED", "alpha", "zeta"}
	if got := gcType(t, cmp, "coder").StatusCodes; !reflect.DeepEqual(got, want) {
		t.Errorf("status codes = %q, want %q", got, want)
	}
}

func TestCompareGroups_MissingTypeUnknownShareAndZeroShareDiffer(t *testing.T) {
	report := gcReport(t,
		gcOf(1, srCoded("c#1", "coder", "SUCCESS", 1)),
		gcOf(2, srOpen("c#1", "coder", 1)),
		gcOf(3, srCoded("t#1", "tester", "BLOCKED", 1), srCoded("c#2", "coder", "BLOCKED", 1)),
		gcOf(4, srCoded("t#1", "tester", "BLOCKED", 1)),
	)

	cmp := gcCompare(t, report, gcGroup("zero", 1), gcGroup("unknown", 2), gcGroup("missing", 4), gcGroup("other", 3))

	zero := gcIn(t, cmp, "coder", 0)
	assertShare(t, "BLOCKED share without any BLOCKED return", zero.Figures.Statuses.Share("BLOCKED"), 0, 1)

	unknown := gcIn(t, cmp, "coder", 1)
	if !unknown.Present {
		t.Error("a type with only open dispatches must be present")
	}
	assertUndefined(t, "share without a returned status", unknown.Figures.Statuses.Share("BLOCKED"))

	if missing := gcIn(t, cmp, "coder", 2); !reflect.DeepEqual(missing, domain.AgentTypeInGroup{}) {
		t.Errorf("missing type = %+v, want the zero entry", missing)
	}
}

func TestCompareGroups_GroupWithoutRunsHasEveryTypeMissing(t *testing.T) {
	report := gcReport(t, gcSizeRuns()...)

	cmp := gcCompare(t, report, gcGroup("a", 1), gcGroup("empty"))

	if got := gcTypeNames(cmp); !reflect.DeepEqual(got, []string{"coder", "tester"}) {
		t.Fatalf("types = %q, want coder and tester", got)
	}
	for _, c := range cmp.Types {
		if c.Groups[1].Present {
			t.Errorf("type %q is present in a group without runs", c.AgentType)
		}
	}
}

func TestCompareGroups_ARunMayBelongToSeveralGroups(t *testing.T) {
	report := gcReport(t, gcSizeRuns()...)

	cmp := gcCompare(t, report, gcGroup("a", 1), gcGroup("b", 1, 2), gcGroup("c", 1))

	for i, want := range []int{2, 5, 2} {
		if got := gcIn(t, cmp, "coder", i).Figures.Figures.Invocations; got != want {
			t.Errorf("group %d coder dispatches = %d, want %d", i, got, want)
		}
	}
}

func TestCompareGroups_UnknownRunIDsAreIgnoredAndRepeatedOnesCountOnce(t *testing.T) {
	report := gcReport(t, gcSizeRuns()...)

	cmp := gcCompare(t, report, gcGroup("a", 1, 99, 1), gcGroup("b", 98))

	if cmp.Groups[0].Runs != 1 || cmp.Groups[1].Runs != 0 {
		t.Errorf("runs = %d and %d, want 1 and 0", cmp.Groups[0].Runs, cmp.Groups[1].Runs)
	}
	if got := gcIn(t, cmp, "coder", 0).Figures.Figures.Invocations; got != 2 {
		t.Errorf("coder dispatches = %d, want 2", got)
	}
}

func TestCompareGroups_AcceptsNoGroups(t *testing.T) {
	report := gcReport(t, gcSizeRuns()...)

	cmp := gcCompare(t, report)

	if len(cmp.Types) != 0 {
		t.Errorf("types = %q, want none", gcTypeNames(cmp))
	}
}

func TestCompareGroups_FiguresEqualAcrossRunsOverTheGroupsRuns(t *testing.T) {
	report := gcReport(t, gcSizeRuns()...)
	table := domain.NewPricingTable([]domain.ModelPricing{flatModelPricing(t, ctxModel)})
	across := analysis.SelectAcrossRuns(report, []string{gcID(1), gcID(2)}, table, domain.DefaultAnalysisSettings())

	cmp := gcCompare(t, report, gcGroup("a", 1, 2), gcGroup("b", 3))

	for _, want := range across.ByAgentType {
		if got := gcIn(t, cmp, want.AgentType, 0).Figures; !reflect.DeepEqual(got, want) {
			t.Errorf("figures of %q = %+v, want %+v", want.AgentType, got, want)
		}
	}
}

func TestCompareGroups_ModelsAreAllModelsOfTheTypesDispatches(t *testing.T) {
	two := srUsing(srCoded("c#1", "coder", "SUCCESS", 0),
		srCall("r1", "", "model-z", 1), srCall("r2", "", ctxModel, 1))
	repeated := srUsing(srCoded("c#2", "coder", "SUCCESS", 0), srCall("r3", "", "model-z", 1))
	endOnly := srUsing(srCoded("c#1", "coder", "SUCCESS", 0), srNoUsage(""))
	none := srUsing(srCoded("t#1", "tester", "SUCCESS", 0), srNoUsage(""))
	agg := gcAggregate(gcOf(1, two, repeated, none), gcOf(2, endOnly))
	agg.Runs[1].Activity.Invocations[0].Model = "model-end"
	// The end model of a dispatch that has requests is not one of its models.
	agg.Runs[0].Activity.Invocations[0].Model = "model-ignored"
	report := rwPriceReport(t, agg)

	cmp := gcCompare(t, report, gcGroup("a", 1, 2), gcGroup("b", 2))

	want := []domain.ModelID{ctxModel, "model-end", "model-z"}
	if got := gcIn(t, cmp, "coder", 0).Models; !reflect.DeepEqual(got, want) {
		t.Errorf("models = %q, want %q", got, want)
	}
	if got := gcIn(t, cmp, "tester", 0).Models; got != nil {
		t.Errorf("models of a type without any known model = %q, want none", got)
	}
}

// assertParityAnchor checks what the digest parity scenario must yield.
func assertParityAnchor(t *testing.T, cmp domain.GroupComparison) {
	t.Helper()
	writer := gcType(t, cmp, "writer")
	first, second := writer.Groups[0], writer.Groups[1]
	if !first.Present || !second.Present {
		t.Errorf("writer present = %v and %v, want both", first.Present, second.Present)
	}
	assertShare(t, "BLOCKED share", first.Figures.Statuses.Share("BLOCKED"), 1, 3)
	assertShare(t, "SUCCESS share of the second group", second.Figures.Statuses.Share("SUCCESS"), 1, 1)
	want := domain.ReasonReturns{Known: 3, WithoutCode: 1, Malformed: 1}
	if first.ReasonReturns != want {
		t.Errorf("reason returns = %+v, want %+v", first.ReasonReturns, want)
	}
	if got := gcCodes(writer.Reasons); !reflect.DeepEqual(got, []string{"a", "a.x"}) {
		t.Errorf("reason levels = %q, want a and a.x", got)
	}
	if got := gcIn(t, cmp, "opener", 0).Figures.Statuses.Open; got != 1 {
		t.Errorf("open opener dispatches = %d, want 1", got)
	}
}

func TestCompareGroups_DigestRunsCompareLikeLogRuns(t *testing.T) {
	agg := gcAggregate(
		gcOf(1,
			srAt("w#1", "writer", "BLOCKED", 0, 10, 100, "a.x"),
			srAt("w#2", "writer", "SUCCESS", 20, 30, 40),
			srWith("w#3", "writer", "SUCCESS", 5, domain.NewStatusReasonCodes(nil, []string{"Bad Code"})),
			srOpen("o#1", "opener", 3),
		),
		gcOf(2, srWith("w#1", "writer", "SUCCESS", 7, domain.StatusReasonCodes{})),
	)
	path := filepath.Join(t.TempDir(), "runs.digest.json")
	store := digest.NewStore()
	if err := store.Write(context.Background(), path, domain.Digest{Aggregate: agg}, false); err != nil {
		t.Fatalf("Write: %v", err)
	}
	loaded, findings, err := store.Read(context.Background(), path)
	if err != nil || len(findings) != 0 {
		t.Fatalf("Read: %v, findings %v", err, findings)
	}
	groups := []domain.RunGroup{gcGroup("a", 1), gcGroup("b", 2)}

	fromLogs := gcCompare(t, rwPriceReport(t, agg), groups...)
	fromDigest := gcCompare(t, rwPriceReport(t, loaded.Aggregate), groups...)

	// Anchor the log comparison, so that parity cannot hold between two empty results.
	assertParityAnchor(t, fromLogs)
	if !reflect.DeepEqual(fromDigest, fromLogs) {
		t.Errorf("digest comparison = %+v\nwant %+v", fromDigest, fromLogs)
	}
}
