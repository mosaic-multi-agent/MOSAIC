package analysis_test

// Tests for the reason figures summed over the named runs.

import (
	"reflect"
	"slices"
	"strings"
	"testing"

	"mosaic-log-analyzer/internal/domain"
)

// srRun is one named run of a multi-run reason scenario.
type srRun struct {
	id         string
	dispatches []srDispatch
}

func srRunsAggregate(runs ...srRun) domain.Aggregate {
	var agg domain.Aggregate
	for _, r := range runs {
		one := srAggregate(r.dispatches...).Runs[0]
		one.Run = domain.NamedRun(r.id)
		agg.Runs = append(agg.Runs, one)
	}
	return agg
}

func srAcross(t *testing.T, runs ...srRun) domain.StatusReasonFigures {
	t.Helper()
	return rwPriceReport(t, srRunsAggregate(runs...)).AcrossRuns.StatusReasons
}

func srRunsPerLevel(levels []domain.StatusReason) map[string]int {
	out := map[string]int{}
	for _, level := range levels {
		out[level.Code] = level.Runs
		for code, n := range srRunsPerLevel(level.Children) {
			out[code] = n
		}
	}
	return out
}

// srTwoRuns has equal instance ids in both runs and lists the codes of the
// later letters first.
func srTwoRuns() []srRun {
	return []srRun{
		{arRunA, []srDispatch{
			srCoded("w#1", "writer", "BLOCKED", 100, "b.z", "a.y"),
			srCoded("r#1", "reviewer", "SUCCESS", 10, "a.x"),
		}},
		{arRunB, []srDispatch{
			srCoded("w#1", "writer", "SUCCESS", 2000, "a.x"),
			srCoded("t#1", "tester", "BLOCKED", 30, "a.y"),
		}},
	}
}

func TestStatusReasonAcrossRuns_SumsReturnsAndCostsPerLevel(t *testing.T) {
	f := srAcross(t, srTwoRuns()...)

	if f.Returns != 4 {
		t.Errorf("returns = %d, want 4", f.Returns)
	}
	want := []string{"a", "a.x", "a.y", "b", "b.z"}
	if got := srCodesInOrder(f.Tree); !reflect.DeepEqual(got, want) {
		t.Fatalf("tree = %v, want %v", got, want)
	}
	rwAssertGroup(t, "a", srLevel(t, f, "a").Returns, 4, 2140*3000)
	rwAssertGroup(t, "a.x", srLevel(t, f, "a.x").Returns, 2, 2010*3000)
	rwAssertGroup(t, "a.y", srLevel(t, f, "a.y").Returns, 2, 130*3000)
	rwAssertGroup(t, "b.z", srLevel(t, f, "b.z").Returns, 1, 100*3000)
}

func TestStatusReasonAcrossRuns_SplitsMergeByKeyAsForTheSameReturnsInOneRun(t *testing.T) {
	runs := srTwoRuns()
	var all []srDispatch
	all = append(all, runs[0].dispatches...)
	for _, d := range runs[1].dispatches {
		d.id += "0"
		d.usage = rwInputUsage(d.id, d.usage[0].Usage.Input.ValueOr(0))
		all = append(all, d)
	}
	single := srLevel(t, srFigures(t, all...), "a")

	level := srLevel(t, srAcross(t, runs...), "a")

	if !reflect.DeepEqual(level.ByStatus, single.ByStatus) {
		t.Errorf("by status = %+v, want %+v", level.ByStatus, single.ByStatus)
	}
	if !reflect.DeepEqual(level.ByAgentType, single.ByAgentType) {
		t.Errorf("by agent type = %+v, want %+v", level.ByAgentType, single.ByAgentType)
	}
	if !reflect.DeepEqual(level.ByModel, single.ByModel) {
		t.Errorf("by model = %+v, want %+v", level.ByModel, single.ByModel)
	}
}

// srPartialRuns have a second provider, an unpriced model, an assumed cache
// tier, a return without token usage and an open likely-rework dispatch, all in
// the middle run only.
func srPartialRuns() []srRun {
	return []srRun{
		{arRunA, []srDispatch{
			srAt("w#1", "writer", "BLOCKED", 0, 10, 100, "a.x"),
			srAt("w#2", "writer", "SUCCESS", 20, 30, 40),
		}},
		{arRunB, []srDispatch{
			srUsing(srAt("w#1", "writer", "BLOCKED", 0, 10, 0, "a.x"),
				srCall("rec-z", "prov-z", ctxModel, 30),
				srCall("rec-u", "", rwUnpricedModel, 10)),
			srUsing(srAt("c#1", "checker", "BLOCKED", 0, 10, 0, "a.x"), ctxCall("rec-cw", 0, 5, 0, 7, 1)),
			srUsing(srAt("t#1", "tester", "SUCCESS", 0, 10, 0, "a.x"), srNoUsage(ctxModel)),
			{rwDispatch: rwOpen("w#2", "writer", 20, 6)},
		}},
		{arRunC, []srDispatch{srAt("w#1", "writer", "BLOCKED", 0, 10, 1, "a.x")}},
	}
}

// srReturnsInOneRun puts the closed dispatches with codes of all runs into one
// run, under instance ids made distinct.
func srReturnsInOneRun(runs []srRun) []srDispatch {
	var all []srDispatch
	for i, r := range runs {
		for _, d := range r.dispatches {
			if len(d.reasons.Codes()) == 0 {
				continue
			}
			d.id += domain.AgentInstanceID(strings.Repeat("0", i))
			all = append(all, d)
		}
	}
	return all
}

func TestStatusReasonAcrossRuns_ModelRowsAndPartialMarksOfEveryRunAreMerged(t *testing.T) {
	runs := srPartialRuns()
	single := srFigures(t, srReturnsInOneRun(runs)...)

	f := srAcross(t, runs...)

	for _, code := range []string{"a", "a.x"} {
		level, want := srLevel(t, f, code), srLevel(t, single, code)
		if !reflect.DeepEqual(level.Returns, want.Returns) {
			t.Errorf("%s returns = %+v, want %+v", code, level.Returns, want.Returns)
		}
		if !reflect.DeepEqual(level.ByStatus, want.ByStatus) {
			t.Errorf("%s by status = %+v, want %+v", code, level.ByStatus, want.ByStatus)
		}
		if !reflect.DeepEqual(level.ByAgentType, want.ByAgentType) {
			t.Errorf("%s by agent type = %+v, want %+v", code, level.ByAgentType, want.ByAgentType)
		}
		if !reflect.DeepEqual(level.ByModel, want.ByModel) {
			t.Errorf("%s by model = %+v, want %+v", code, level.ByModel, want.ByModel)
		}
	}
}

func TestStatusReasonAcrossRuns_ModelRowsAreKeyedByProviderAndModel(t *testing.T) {
	level := srLevel(t, srAcross(t, srPartialRuns()...), "a.x")

	type row struct {
		provider domain.ProviderID
		model    domain.ModelID
		requests int
	}
	var got []row
	for _, m := range level.ByModel {
		got = append(got, row{m.Provider, m.Model, m.Requests})
	}
	want := []row{{"", ctxModel, 3}, {"prov-z", ctxModel, 1}, {"", rwUnpricedModel, 1}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("model rows = %v, want %v", got, want)
	}
	// 101 input tokens, plus 5 input, 7 cache write and 1 output.
	assertMoneyKnown(t, "model cost", level.ByModel[0].Totals.Money.Total, 101*3000+5*3000+7*3750+15000)
}

func TestStatusReasonAcrossRuns_PartialMarksOfOneRunStayOnTheSum(t *testing.T) {
	level := srLevel(t, srAcross(t, srPartialRuns()...), "a.x")

	got := level.Returns
	if got.Invocations != 5 || got.MissingUsage != 1 {
		t.Errorf("returns = %d, missing usage = %d, want 5 and 1", got.Invocations, got.MissingUsage)
	}
	if got.Totals.Money.Complete {
		t.Error("cost is marked complete although a model is unpriced")
	}
	if !slices.Contains(got.UnpricedModels, domain.PricingKey{Model: rwUnpricedModel}) {
		t.Errorf("unpriced models = %v, want %s among them", got.UnpricedModels, rwUnpricedModel)
	}
	if got.Totals.AssumedTierCacheWrite != 7 || len(got.Totals.AssumedTiers) == 0 {
		t.Errorf("assumed tier cache write = %d of tiers %v, want 7 with its tier",
			got.Totals.AssumedTierCacheWrite, got.Totals.AssumedTiers)
	}
	rwAssertGroup(t, "likely rework", level.LikelyRework, 2, 46*3000)
	if level.LikelyRework.Open != 1 {
		t.Errorf("likely rework: open = %d, want 1", level.LikelyRework.Open)
	}
}

func TestStatusReasonAcrossRuns_UnknownAgentTypeStaysLastAfterMerging(t *testing.T) {
	f := srAcross(t,
		srRun{arRunA, []srDispatch{srCoded("u#1", "", "BLOCKED", 1, "a.x")}},
		srRun{arRunB, []srDispatch{srCoded("w#1", "writer", "BLOCKED", 1, "a.x")}},
	)

	want := []srTypeRow{{"writer", 1}, {"", 1}}
	if got := srTypeRows(srLevel(t, f, "a.x").ByAgentType); !reflect.DeepEqual(got, want) {
		t.Errorf("by agent type = %v, want %v", got, want)
	}
}

func TestStatusReasonAcrossRuns_EachLevelSaysInHowManyRunsItOccurs(t *testing.T) {
	f := srAcross(t, append(srTwoRuns(), srRun{arRunC, []srDispatch{
		srCoded("w#1", "writer", "BLOCKED", 1, "a.x", "a.y"),
		srCoded("w#2", "writer", "BLOCKED", 1, "a.x"),
	}})...)

	want := map[string]int{"a": 3, "a.x": 3, "a.y": 3, "b": 1, "b.z": 1}
	if got := srRunsPerLevel(f.Tree); !reflect.DeepEqual(got, want) {
		t.Errorf("runs per level = %v, want %v", got, want)
	}
}

func TestStatusReasonAcrossRuns_OneRunEqualsThatRunsFigures(t *testing.T) {
	report := rwPriceReport(t, srRunsAggregate(srRun{arRunA, []srDispatch{
		srAt("coder#1", "coder", "BLOCKED", 0, 10, 10, "a.x"),
		srAt("coder#2", "coder", "SUCCESS", 20, 30, 20),
		srWith("w#1", "writer", "BLOCKED", 1, domain.NewStatusReasonCodes(nil, []string{"bad"})),
		srWith("w#2", "writer", "BLOCKED", 1, domain.StatusReasonCodes{}),
	}}))
	own := requireRunReport(t, report, arRunA).StatusReasons

	if !reflect.DeepEqual(report.AcrossRuns.StatusReasons, own) {
		t.Errorf("across runs = %+v, want %+v", report.AcrossRuns.StatusReasons, own)
	}
	if own.Unknown.Runs != 1 {
		t.Errorf("runs with unknown codes = %d, want 1", own.Unknown.Runs)
	}
	if got := srRunsPerLevel(own.Tree); !reflect.DeepEqual(got, map[string]int{"a": 1, "a.x": 1}) {
		t.Errorf("runs per level = %v, want 1 for a and a.x", got)
	}
}

func TestStatusReasonAcrossRuns_LikelyReworkIsSummedFromEachRunsOwnMarks(t *testing.T) {
	// The last run ends needing action; nothing in another run is rework of it.
	f := srAcross(t,
		srRun{arRunA, []srDispatch{
			srAt("coder#1", "coder", "BLOCKED", 0, 10, 1, "a.x"),
			srAt("coder#2", "coder", "SUCCESS", 20, 30, 40),
		}},
		srRun{arRunB, []srDispatch{
			srAt("coder#1", "coder", "BLOCKED", 0, 10, 1, "a.x"),
			srAt("coder#2", "coder", "SUCCESS", 20, 30, 2),
			srAt("reviewer#1", "reviewer", "COMPLETED_NEEDS_ACTION", 40, 50, 1, "b.y"),
		}},
		srRun{arRunC, []srDispatch{
			srAt("coder#1", "coder", "SUCCESS", 60, 70, 500),
		}},
	)

	srAssertRework(t, f, "a.x", 2, 42)
	srAssertRework(t, f, "a", 2, 42)
	srAssertRework(t, f, "b.y", 0, 0)
}

func TestStatusReasonAcrossRuns_ReturnsWithoutCodeAreSummedAndSplit(t *testing.T) {
	f := srAcross(t,
		srRun{arRunA, []srDispatch{
			srCoded("w#1", "writer", "BLOCKED", 10),
			srCoded("r#1", "reviewer", "SUCCESS", 20),
		}},
		srRun{arRunB, []srDispatch{srCoded("w#1", "writer", "BLOCKED", 300)}},
	)

	rwAssertGroup(t, "without code", f.WithoutCode.Figures, 3, 330*3000)
	wantStatus := []srStatusRow{{domain.StatusReported, "SUCCESS", 1}, {domain.StatusReported, "BLOCKED", 2}}
	if got := srStatusRows(f.WithoutCode.ByStatus); !reflect.DeepEqual(got, wantStatus) {
		t.Errorf("by status = %v, want %v", got, wantStatus)
	}
	wantType := []srTypeRow{{"reviewer", 1}, {"writer", 2}}
	if got := srTypeRows(f.WithoutCode.ByAgentType); !reflect.DeepEqual(got, wantType) {
		t.Errorf("by agent type = %v, want %v", got, wantType)
	}
}

func TestStatusReasonAcrossRuns_BadlyFormattedValuesAreMergedByText(t *testing.T) {
	f := srAcross(t,
		srRun{arRunA, []srDispatch{
			srWith("w#1", "writer", "BLOCKED", 1, domain.NewStatusReasonCodes(nil, []string{"zeta", "7"})),
			srWith("w#2", "writer", "BLOCKED", 1, domain.NewCountedStatusReasonCodes(nil, 2)),
		}},
		srRun{arRunB, []srDispatch{
			srWith("w#1", "writer", "BLOCKED", 1, domain.NewStatusReasonCodes(nil, []string{"zeta"})),
		}},
	)

	want := domain.MalformedReasonCodes{
		Values:      []domain.MalformedReasonCode{{Text: "7", Returns: 1}, {Text: "zeta", Returns: 2}},
		Count:       5,
		Returns:     3,
		TextNotKept: 2,
	}
	if !reflect.DeepEqual(f.Malformed, want) {
		t.Errorf("malformed = %+v, want %+v", f.Malformed, want)
	}
}

func TestStatusReasonAcrossRuns_UnknownCodesAreGivenAsReturnsAndRuns(t *testing.T) {
	unknown := func(id domain.AgentInstanceID) srDispatch {
		return srWith(id, "writer", "BLOCKED", 1, domain.StatusReasonCodes{})
	}

	f := srAcross(t,
		srRun{arRunA, []srDispatch{unknown("w#1"), unknown("w#2")}},
		srRun{arRunB, []srDispatch{srCoded("w#1", "writer", "BLOCKED", 1, "a.x")}},
		srRun{arRunC, []srDispatch{unknown("w#1"), srCoded("w#2", "writer", "SUCCESS", 1)}},
	)

	if want := (domain.UnknownReasonCodes{Returns: 3, Runs: 2}); f.Unknown != want {
		t.Errorf("unknown = %+v, want %+v", f.Unknown, want)
	}
	if f.Returns != 5 {
		t.Errorf("returns = %d, want 5", f.Returns)
	}
}

func TestStatusReasonAcrossRuns_UnattributableBucketIsNotIncluded(t *testing.T) {
	agg := srRunsAggregate(srRun{arRunA, []srDispatch{srCoded("w#1", "writer", "BLOCKED", 10, "plan.unclear")}})
	bucket := srAggregate(
		srCoded("u#1", "writer", "BLOCKED", 20, "tests.false_green"),
		srCoded("u#2", "writer", "SUCCESS", 40),
		srWith("u#3", "writer", "SUCCESS", 40, domain.StatusReasonCodes{}),
	).Runs[0]
	bucket.Run = domain.UnattributableRun()
	agg.Unattributable = &bucket

	f := rwPriceReport(t, agg).AcrossRuns.StatusReasons

	if f.Returns != 1 {
		t.Errorf("returns = %d, want 1", f.Returns)
	}
	srAssertCounts(t, f, map[string]int{"plan": 1, "plan.unclear": 1})
	if f.WithoutCode.Figures.Invocations != 0 || f.Unknown.Returns != 0 || f.Unknown.Runs != 0 {
		t.Errorf("without code = %d, unknown = %+v, want none from the bucket",
			f.WithoutCode.Figures.Invocations, f.Unknown)
	}
}
