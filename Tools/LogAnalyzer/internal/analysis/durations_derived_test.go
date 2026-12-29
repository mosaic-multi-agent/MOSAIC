package analysis_test

// Derived cache and rewrite figures of a call whose cache write is not fully
// priced. The entry has a rate for 1h only: input 3000, cache read 300 and 1h
// write 6000 nanodollars per token. The first call writes 100,000 tokens at 1h
// and is fully priced; the second rewrites the context after a pause and is the
// last call of the orchestrator.

import (
	"testing"

	"mosaic-log-analyzer/internal/analysis"
	"mosaic-log-analyzer/internal/domain"
)

// pdFirstNet is the net cache benefit of the first call: 100,000 * (3000 - 6000).
const pdFirstNet = -300_000_000

func pdSplitCall(id string, sec int, fiveMin, hour int64) domain.InvocationUsage {
	u := ctxCall(id, sec, 10, 0, fiveMin+hour, 10)
	u.Provider, u.Model = pdAnthropic, pdClaude
	u.Usage.CacheCreation5m = domain.Tokens(fiveMin)
	u.Usage.CacheCreation1h = domain.Tokens(hour)
	return u
}

// pdDerivedRun prices the first call followed by one rewriting 100,000 tokens,
// split as given.
func pdDerivedRun(t *testing.T, fiveMin, hour int64) domain.RunReport {
	t.Helper()
	return pdDerivedRunReading(t, 0, fiveMin, hour)
}

// pdDerivedRunReading is pdDerivedRun with the second call also reading the
// given tokens from the cache.
func pdDerivedRunReading(t *testing.T, cacheRead, fiveMin, hour int64) domain.RunReport {
	t.Helper()
	table := pdTable(t).With(pdEntry(t, pdAnthropic, pdClaude, "3", "0.3", "15",
		map[domain.CacheWriteTier]string{"1h": "6"}))
	second := pdSplitCall("o2", 600, fiveMin, hour)
	second.Usage.CacheRead = domain.Tokens(cacheRead)
	agg := ctxAggregate(ctxRunSpec{orchUsage: []domain.InvocationUsage{
		pdSplitCall("o1", 0, 0, 100_000),
		second,
	}})
	report, _ := analysis.Price(agg, table, domain.DefaultAnalysisSettings(), testSource())
	return report.Runs[0]
}

func pdRewrite(t *testing.T, run domain.RunReport) domain.ContextRewrite {
	t.Helper()
	orch := run.Context.Orchestrator
	crRequireRewrites(t, orch, 1)
	return orch.Rewrites[0]
}

var pdNotFullyPriced = []struct {
	name          string
	fiveMin, hour int64
}{
	{"partly priced write", 40_000, 60_000},
	{"fully unpriced write", 100_000, 0},
}

func TestNotFullyPricedWrite_AddsNothingToTheNetCacheBenefit(t *testing.T) {
	for _, c := range pdNotFullyPriced {
		t.Run(c.name, func(t *testing.T) {
			run := pdDerivedRun(t, c.fiveMin, c.hour)

			for name, got := range map[string]domain.CacheFigures{"orchestrator": run.OrchestratorCache, "run": run.Cache} {
				assertMoneyKnown(t, name+" net benefit", got.NetBenefit, pdFirstNet)
				if got.Complete {
					t.Errorf("%s: Complete = true, want false", name)
				}
			}
		})
	}
}

// The read saving of a call is no full figure either when its write is not fully
// priced: the call's net benefit is unpriced as a whole.
func TestNotFullyPricedWrite_AlsoDropsTheReadSavingOfItsCall(t *testing.T) {
	for _, c := range pdNotFullyPriced {
		t.Run(c.name, func(t *testing.T) {
			run := pdDerivedRunReading(t, 500_000, c.fiveMin, c.hour)

			for name, got := range map[string]domain.CacheFigures{"orchestrator": run.OrchestratorCache, "run": run.Cache} {
				assertMoneyKnown(t, name+" net benefit", got.NetBenefit, pdFirstNet)
				if got.Complete {
					t.Errorf("%s: Complete = true, want false", name)
				}
			}
		})
	}
}

func TestPartlyPricedUnreadWrite_CountsThePricedPartAndIsIncomplete(t *testing.T) {
	run := pdDerivedRun(t, 40_000, 60_000)

	got := run.OrchestratorCache
	assertMoneyKnown(t, "unread write cost", got.UnreadWriteCost, 60_000*6000)
	if got.Complete {
		t.Error("Complete = true, want false")
	}
}

func TestPartlyPricedRewrite_HasAPartialCostAndNoExtraCost(t *testing.T) {
	run := pdDerivedRun(t, 40_000, 60_000)

	got := pdRewrite(t, run)

	assertMoneyKnown(t, "cost", got.Cost, 60_000*6000)
	if !got.CostPartial {
		t.Error("CostPartial = false, want true")
	}
	assertMoneyState(t, "extra cost", got.ExtraCost, domain.MoneyUnpriced)
	figures := run.OrchestratorCache.Rewrites
	assertMoneyKnown(t, "figures cost", figures.Cost, 60_000*6000)
	assertMoneyState(t, "figures extra cost", figures.ExtraCost, domain.MoneyUnpriced)
	if figures.Complete {
		t.Error("rewrite figures: Complete = true, want false")
	}
}

func TestFullyUnpricedRewrite_HasNoCostAndIsMarked(t *testing.T) {
	run := pdDerivedRun(t, 100_000, 0)

	got := pdRewrite(t, run)

	assertMoneyState(t, "cost", got.Cost, domain.MoneyUnpriced)
	assertMoneyState(t, "extra cost", got.ExtraCost, domain.MoneyUnpriced)
	if !got.CostPartial {
		t.Error("CostPartial = false, want true")
	}
	if run.OrchestratorCache.Rewrites.Complete {
		t.Error("rewrite figures: Complete = true, want false")
	}
}
