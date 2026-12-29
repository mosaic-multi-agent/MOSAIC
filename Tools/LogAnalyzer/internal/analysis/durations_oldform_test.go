package analysis_test

// Regression: old-form entries of a provider with its own durations give the
// same costs and labels as for a provider without them.

import (
	"reflect"
	"testing"

	"mosaic-log-analyzer/internal/analysis"
	"mosaic-log-analyzer/internal/domain"
)

func TestOldFormEntries_ProviderDurationsChangeNoFigureForAnySetting(t *testing.T) {
	entry := flatModelPricing(t, ctxModel)
	entry.Provider = pdOpenAI
	plain := domain.NewPricingTable([]domain.ModelPricing{entry})
	withDurations := plain.WithCacheWrites(domain.ProviderCacheWrites{
		Provider: pdOpenAI, Durations: pd30m, Assumed: "30m",
	})
	spec := ctxRunSpec{
		orchUsage: []domain.InvocationUsage{pdCall(pdOpenAI, ctxModel, "o1")},
		agents:    []ctxAgent{pdAgent("coder#1", "coder", pdCall(pdOpenAI, ctxModel, "c1"))},
	}
	cases := []struct {
		setting domain.CacheWriteTier
		tiers   []domain.CacheWriteTier
		nanos   int64 // one call
	}{
		{"", pd5m, 6_600_000},
		{"5m", pd5m, 6_600_000},
		{"1h", []domain.CacheWriteTier{"1h"}, 7_500_000},
	}
	for _, c := range cases {
		t.Run("setting "+string(c.setting), func(t *testing.T) {
			settings := domain.DefaultAnalysisSettings()
			if c.setting != "" {
				settings = settingsWithTier(domain.HarnessOpenCode, c.setting)
			}
			before, plainFindings := analysis.Price(ctxAggregate(spec), plain, settings, testSource())
			after, findings := analysis.Price(ctxAggregate(spec), withDurations, settings, testSource())

			pdAssertTotals(t, "all runs", after.AllRuns, 2*c.nanos, 800, c.tiers, true)
			if !reflect.DeepEqual(after.AllRuns, before.AllRuns) || !reflect.DeepEqual(after.Runs[0].Totals, before.Runs[0].Totals) {
				t.Errorf("figures differ with provider durations: %+v, want %+v", after.AllRuns, before.AllRuns)
			}
			if !reflect.DeepEqual(findings, plainFindings) {
				t.Errorf("findings = %+v, want those of the plain table %+v", findings, plainFindings)
			}
		})
	}
}
