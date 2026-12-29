package analysis_test

// The derived cache and rewrite figures of the dispatch and agent-type scopes,
// of an unread write that has no rate at all, and of rewrite sums that mix a
// priced and an unpriced model. Uses the 1h-only entry of pdDerivedRun.

import (
	"testing"

	"mosaic-log-analyzer/internal/analysis"
	"mosaic-log-analyzer/internal/domain"
)

// pdOneHourPrice prices a run with the table that has a 1h write rate only.
func pdOneHourPrice(t *testing.T, spec ctxRunSpec) domain.RunReport {
	t.Helper()
	table := pdTable(t).With(pdEntry(t, pdAnthropic, pdClaude, "3", "0.3", "15",
		map[domain.CacheWriteTier]string{"1h": "6"}))
	report, _ := analysis.Price(ctxAggregate(spec), table, domain.DefaultAnalysisSettings(), testSource())
	return report.Runs[0]
}

// pdPricedWrite writes all its tokens at 1h; pdUnratedWrite at 5m, without a rate.
func pdPricedWrite(id string, sec int) domain.InvocationUsage {
	return pdSplitCall(id, sec, 0, 100_000)
}

func pdUnratedWrite(id string, sec int) domain.InvocationUsage {
	return pdSplitCall(id, sec, 100_000, 0)
}

func TestUnpricedWrite_IsNeverFreeInDispatchAndAgentTypeFigures(t *testing.T) {
	run := pdOneHourPrice(t, ctxRunSpec{agents: []ctxAgent{
		pdAgent("coder#1", "coder", pdPricedWrite("c1", 0), pdUnratedWrite("c2", 600)),
	}})

	for name, got := range map[string]domain.CacheFigures{
		"dispatch":   rwDispatchOf(t, run, "coder#1").Cache,
		"agent type": rwTypeGroup(t, run, "coder").Cache,
	} {
		assertMoneyKnown(t, name+" net benefit", got.NetBenefit, pdFirstNet)
		if got.Complete {
			t.Errorf("%s: Complete = true, want false", name)
		}
		assertMoneyState(t, name+" unread write cost", got.UnreadWriteCost, domain.MoneyUnpriced)
		if got.Rewrites.Complete {
			t.Errorf("%s: rewrite figures Complete = true, want false", name)
		}
		assertMoneyState(t, name+" rewrite extra cost", got.Rewrites.ExtraCost, domain.MoneyUnpriced)
	}
}

func TestRewriteSum_MixingPricedAndUnpricedModelsIsIncompleteWithThePricedAmounts(t *testing.T) {
	run := pdOneHourPrice(t, ctxRunSpec{agents: []ctxAgent{
		pdAgent("coder#1", "coder", pdPricedWrite("c1", 0), pdPricedWrite("c2", 600)),
		pdAgent("coder#2", "coder", ccUnpriced(pdPricedWrite("u1", 0)), ccUnpriced(pdPricedWrite("u2", 600))),
	}})

	got := rwTypeGroup(t, run, "coder").Cache.Rewrites

	if got.Count() != 2 {
		t.Fatalf("rewrites = %d, want 2", got.Count())
	}
	assertMoneyKnown(t, "cost", got.Cost, 100_000*6000)
	assertMoneyKnown(t, "extra cost", got.ExtraCost, 100_000*(6000-300))
	if got.Complete {
		t.Error("Complete = true, want false")
	}
}

func TestFullyPricedWrites_KeepEveryDerivedFigureComplete(t *testing.T) {
	run := pdOneHourPrice(t, ctxRunSpec{orchUsage: []domain.InvocationUsage{
		pdPricedWrite("o1", 0), pdPricedWrite("o2", 600),
	}})

	got := run.OrchestratorCache

	assertMoneyKnown(t, "net benefit", got.NetBenefit, 2*pdFirstNet)
	assertMoneyKnown(t, "unread write cost", got.UnreadWriteCost, 100_000*6000)
	assertMoneyKnown(t, "rewrite extra cost", got.Rewrites.ExtraCost, 100_000*(6000-300))
	if !got.Complete || !got.Rewrites.Complete || pdRewrite(t, run).CostPartial {
		t.Errorf("figures = %+v, want everything complete", got)
	}
}
