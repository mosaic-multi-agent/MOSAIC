package analysis_test

// Tests for the across-runs view over a chosen set of runs.
//
// Rules under test:
//   - The figures of chosen runs equal those of a source holding only these
//     runs, including reason figures and status outcomes.
//   - With no choice they cover all named runs.
//   - Runs keep report order; unknown ids are ignored and repeated ids count
//     once.
//   - The unattributable bucket is never included.

import (
	"reflect"
	"testing"

	"mosaic-log-analyzer/internal/analysis"
	"mosaic-log-analyzer/internal/domain"
)

// subsetRuns extends the partial-data scenario so that every run has statuses,
// reason codes, open dispatches or likely rework of its own.
func subsetRuns() []srRun {
	runs := srPartialRuns()
	runs[0].dispatches = append(runs[0].dispatches,
		srCoded("t#3", "tester", "", 5),
		srOpen("o#4", "opener", 3),
	)
	runs[2].dispatches = append(runs[2].dispatches,
		srAt("w#2", "writer", "SUCCESS", 20, 30, 9, "b.y"),
		srCoded("x#3", "", "custom_code", 2),
	)
	return runs
}

// subsetReport is the report of the chosen scenario runs plus an
// unattributable bucket.
func subsetReport(t *testing.T, runs ...srRun) domain.Report {
	t.Helper()
	agg := srRunsAggregate(runs...)
	bucket := srAggregate(
		srCoded("u#1", "writer", "BLOCKED", 1000, "bucket.only"),
		srOpen("u#2", "ghost", 1000),
	).Runs[0]
	bucket.Run = domain.UnattributableRun()
	agg.Unattributable = &bucket
	return rwPriceReport(t, agg)
}

func selectRuns(t *testing.T, report domain.Report, ids ...string) domain.AcrossRuns {
	t.Helper()
	table := domain.NewPricingTable([]domain.ModelPricing{flatModelPricing(t, ctxModel)})
	return analysis.SelectAcrossRuns(report, ids, table, domain.DefaultAnalysisSettings())
}

func summaryIDs(ac domain.AcrossRuns) []string {
	var out []string
	for _, s := range ac.Runs {
		out = append(out, s.Run.ID)
	}
	return out
}

func TestSelectAcrossRuns_ChosenRunsEqualASourceHoldingOnlyThem(t *testing.T) {
	all := subsetRuns()
	full := subsetReport(t, all...)

	cases := []struct {
		name string
		ids  []string
		only []srRun
	}{
		{"two runs", []string{arRunA, arRunC}, []srRun{all[0], all[2]}},
		{"one run", []string{arRunB}, []srRun{all[1]}},
		{"every run by id", []string{arRunA, arRunB, arRunC}, all},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			want := subsetReport(t, tc.only...).AcrossRuns

			got := selectRuns(t, full, tc.ids...)

			assertSameAcrossRuns(t, got, want)
		})
	}
}

func assertSameAcrossRuns(t *testing.T, got, want domain.AcrossRuns) {
	t.Helper()
	if !reflect.DeepEqual(got.Runs, want.Runs) {
		t.Errorf("runs = %v, want %v", summaryIDs(got), summaryIDs(want))
	}
	if !reflect.DeepEqual(got.ByAgentType, want.ByAgentType) {
		t.Errorf("by agent type = %+v, want %+v", got.ByAgentType, want.ByAgentType)
	}
	if !reflect.DeepEqual(got.StatusReasons, want.StatusReasons) {
		t.Errorf("status reasons = %+v, want %+v", got.StatusReasons, want.StatusReasons)
	}
}

func TestSelectAcrossRuns_StatusOutcomesCoverOnlyTheChosenRuns(t *testing.T) {
	full := subsetReport(t, subsetRuns()...)

	got := selectRuns(t, full, arRunC)

	writer := arType(t, got, "writer").Statuses
	want := domain.StatusOutcomes{Returned: 2, Codes: []domain.StatusCount{
		{Code: "SUCCESS", Dispatches: 1},
		{Code: "BLOCKED", Dispatches: 1},
	}}
	if !reflect.DeepEqual(writer, want) {
		t.Errorf("writer outcomes = %+v, want %+v", writer, want)
	}
}

func TestSelectAcrossRuns_NoChoiceCoversAllNamedRuns(t *testing.T) {
	full := subsetReport(t, subsetRuns()...)

	for name, ids := range map[string][]string{"nil": nil, "empty": {}} {
		t.Run(name, func(t *testing.T) {
			got := selectRuns(t, full, ids...)

			assertSameAcrossRuns(t, got, full.AcrossRuns)
		})
	}
}

func TestSelectAcrossRuns_OrderAndRepeatsOfTheChoiceDoNotMatter(t *testing.T) {
	all := subsetRuns()
	full := subsetReport(t, all...)

	got := selectRuns(t, full, arRunC, "20269999T000000Z-none", arRunA, arRunC)

	assertSameAcrossRuns(t, got, subsetReport(t, all[0], all[2]).AcrossRuns)
}

func TestSelectAcrossRuns_OnlyUnknownIDsCoverNoRun(t *testing.T) {
	full := subsetReport(t, subsetRuns()...)

	got := selectRuns(t, full, "20269999T000000Z-none")

	if len(got.Runs) != 0 || len(got.ByAgentType) != 0 {
		t.Errorf("runs = %v, agent types = %d, want none", summaryIDs(got), len(got.ByAgentType))
	}
	if got.StatusReasons.Returns != 0 || len(got.StatusReasons.Tree) != 0 {
		t.Errorf("reason returns = %d, levels = %v, want none",
			got.StatusReasons.Returns, srCodesInOrder(got.StatusReasons.Tree))
	}
}

func TestSelectAcrossRuns_UsesTheGivenPrices(t *testing.T) {
	full := subsetReport(t, subsetRuns()...)

	got := analysis.SelectAcrossRuns(full, []string{arRunA}, domain.NewPricingTable(nil), domain.DefaultAnalysisSettings())

	level := srLevel(t, got.StatusReasons, "a.x")
	if len(level.ByModel) == 0 {
		t.Fatal("reason level has no model figures")
	}
	if money := level.ByModel[0].Totals.Money.Total; money.State == domain.MoneyKnown {
		t.Errorf("reason model cost is known (%d) without any price", money.Amount.Nanos())
	}
}

func TestSelectAcrossRuns_UsesTheGivenSettings(t *testing.T) {
	// 1000 cache-write tokens without a tier split, priced at the 1h rate
	// (6.00 per 1M tokens) instead of the report's default 5m rate.
	full := subsetReport(t, srRun{arRunA, []srDispatch{
		srUsing(srCoded("w#1", "writer", "BLOCKED", 0, "a.x"), ctxCall("rec-cw", 0, 0, 0, 1000, 0)),
	}})
	table := domain.NewPricingTable([]domain.ModelPricing{flatModelPricing(t, ctxModel)})
	settings := settingsWithTier(domain.HarnessClaudeCode, domain.CacheWriteTier1h)

	got := analysis.SelectAcrossRuns(full, []string{arRunA}, table, settings)

	level := srLevel(t, got.StatusReasons, "a.x")
	if len(level.ByModel) == 0 {
		t.Fatal("reason level has no model figures")
	}
	assertMoneyKnown(t, "reason model CacheCreation", level.ByModel[0].Totals.Money.CacheCreation, 6_000_000)
}
