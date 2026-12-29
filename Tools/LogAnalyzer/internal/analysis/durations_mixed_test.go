package analysis_test

// A run that mixes Anthropic and OpenAI requests on OpenCode: costs, partial
// marks at every level and the assumed durations listed.

import (
	"reflect"
	"testing"

	"mosaic-log-analyzer/internal/domain"
)

var (
	pd5m       = []domain.CacheWriteTier{"5m"}
	pd30m      = []domain.CacheWriteTier{"30m"}
	pdBothList = []domain.CacheWriteTier{"5m", "30m"}
)

func pdAssertTotals(t *testing.T, where string, got domain.Totals, nanos, assumed int64, tiers []domain.CacheWriteTier, complete bool) {
	t.Helper()
	pmAssert(t, where, got.Money, complete, nanos)
	if got.AssumedTierCacheWrite != assumed || !reflect.DeepEqual(got.AssumedTiers, tiers) {
		t.Errorf("%s: assumed = %d %v, want %d %v", where, got.AssumedTierCacheWrite, got.AssumedTiers, assumed, tiers)
	}
}

func TestMixedProviders_EachIsPricedAtItsAssumedDurationAtEveryLevel(t *testing.T) {
	for _, setting := range []domain.CacheWriteTier{"", domain.CacheWriteTier1h} {
		report, _ := pdPrice(t, ctxAggregate(pdMixedRun()), setting)

		run := report.Runs[0]
		both := int64(pdClaudeNanos + pdGPTNanos)
		pdAssertTotals(t, "all runs", report.AllRuns, both, 800, pdBothList, true)
		pdAssertTotals(t, "run", run.Totals, both, 800, pdBothList, true)
		pdAssertTotals(t, "orchestrator", run.Orchestrator.Totals, pdClaudeNanos, 400, pd5m, true)
		pdAssertTotals(t, "agent", run.Agents[0].Totals, pdGPTNanos, 400, pd30m, true)
		pdAssertTotals(t, "agent type", rwTypeGroup(t, run, "coder").Figures.Totals, pdGPTNanos, 400, pd30m, true)
		pdAssertTotals(t, "overview", run.Overview.Totals, both, 800, pdBothList, true)
	}
}

func TestMixedProviders_AssumedDurationsAreOrderedByLength(t *testing.T) {
	spec := pdMixedRun()
	old := pdCall("", ctxModel, "p1") // an old-form entry, priced by the 1h setting
	spec.agents = append(spec.agents, pdAgent("planner#1", "planner", old))
	table := pdTable(t).With(flatModelPricing(t, ctxModel))

	report, _ := analysisPriceWith(t, ctxAggregate(spec), table, domain.CacheWriteTier1h)

	want := []domain.CacheWriteTier{"5m", "30m", "1h"}
	if got := report.AllRuns.AssumedTiers; !reflect.DeepEqual(got, want) {
		t.Errorf("assumed tiers = %v, want %v", got, want)
	}
}

func TestMixedProviders_UnpricedWriteMakesEveryLevelPartial(t *testing.T) {
	cases := []struct {
		name string
		call func(id string) domain.InvocationUsage
	}{
		{"no rate for the assumed duration", pdNoRateCall},
		{"no assumed duration", func(id string) domain.InvocationUsage { return pdCall(pdAcme, pdAcmeM, id) }},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			spec := pdMixedRun()
			spec.orchUsage = append(spec.orchUsage, c.call("o2"))
			spec.agents = append(spec.agents, pdAgent("builder#1", "builder", c.call("b1")))
			agg := ctxAggregate(spec)
			clean := ctxAggregate(pdMixedRun()).Runs[0]
			clean.Run = domain.NamedRun(pmOtherRun)
			agg.Runs = append(agg.Runs, clean)
			agg.Unattributable = pdUnattributable(c.call("x1"))

			report, _ := pdPrice(t, agg, "")

			run := report.Runs[0]
			total := int64(pdClaudeNanos + pdGPTNanos + 2*pdNoRateNanos)
			pdAssertTotals(t, "all runs", report.AllRuns, total+pdClaudeNanos+pdGPTNanos, 1600, pdBothList, false)
			pdAssertTotals(t, "run", run.Totals, total, 800, pdBothList, false)
			pdAssertTotals(t, "orchestrator", run.Orchestrator.Totals, pdClaudeNanos+pdNoRateNanos, 400, pd5m, false)
			pdAssertTotals(t, "unattributable", report.Unattributable.Totals, pdNoRateNanos, 0, nil, false)
			pdAssertTotals(t, "agent", run.Agents[1].Totals, pdNoRateNanos, 0, nil, false)
			pdAssertTotals(t, "agent type", rwTypeGroup(t, run, "builder").Figures.Totals, pdNoRateNanos, 0, nil, false)
			pdAssertTotals(t, "overview", run.Overview.Totals, total, 800, pdBothList, false)
			pdAssertTotals(t, "other run", report.Runs[1].Totals, pdClaudeNanos+pdGPTNanos, 800, pdBothList, true)
		})
	}
}

func TestMixedProviders_UnpricedWriteDoesNotNameItsDuration(t *testing.T) {
	spec := ctxRunSpec{orchUsage: []domain.InvocationUsage{pdClaudeCall("o1"), pdNoRateCall("o2")}}

	report, _ := pdPrice(t, ctxAggregate(spec), "")

	pdAssertTotals(t, "all runs", report.AllRuns, pdClaudeNanos+pdNoRateNanos, 400, pd5m, false)
	if len(report.UnpricedModels) != 0 {
		t.Errorf("unpriced models = %v, want none: the model has a price entry", report.UnpricedModels)
	}
}

func TestMixedProviders_UnattributableUsageIsPricedByItsOwnProvider(t *testing.T) {
	agg := ctxAggregate(ctxRunSpec{orchUsage: []domain.InvocationUsage{pdClaudeCall("o1")}})
	agg.Unattributable = pdUnattributable(pdGPTCall("x1"))

	report, _ := pdPrice(t, agg, "")

	if report.Unattributable == nil {
		t.Fatal("no unattributable figures")
	}
	pdAssertTotals(t, "unattributable", report.Unattributable.Totals, pdGPTNanos, 400, pd30m, true)
}
