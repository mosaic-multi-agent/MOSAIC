package analysis

import (
	"fmt"
	"sort"

	"mosaic-log-analyzer/internal/domain"
)

// missingRate identifies one warning about a price entry without a rate.
type missingRate struct {
	provider domain.ProviderID
	model    domain.ModelID
	duration domain.CacheWriteTier
}

// missingRateFindings warns once per provider, model and duration about cache
// writes that stay unpriced for lack of a rate, over all runs and the
// unattributable usage. The findings are in order of provider, model, duration.
func missingRateFindings(agg domain.Aggregate, table domain.PricingTable, settings domain.AnalysisSettings) []domain.Finding {
	runs := agg.Runs
	if agg.Unattributable != nil {
		runs = append(runs[:len(runs):len(runs)], *agg.Unattributable)
	}

	seen := map[missingRate]bool{}
	for _, run := range runs {
		for _, usage := range runUsages(run) {
			c := priceUsage(usage, table, settings)
			for _, d := range c.UnpricedDurations {
				seen[missingRate{c.Provider, c.Model, d}] = true
			}
		}
	}

	missing := make([]missingRate, 0, len(seen))
	for m := range seen {
		missing = append(missing, m)
	}
	sort.Slice(missing, func(i, j int) bool {
		a, b := missing[i], missing[j]
		if a.provider != b.provider {
			return a.provider < b.provider
		}
		if a.model != b.model {
			return a.model < b.model
		}
		// MergeCacheWriteTiers is the one order of durations.
		return a.duration != b.duration && domain.MergeCacheWriteTiers([]domain.CacheWriteTier{b.duration, a.duration})[0] == a.duration
	})

	findings := make([]domain.Finding, len(missing))
	for i, m := range missing {
		findings[i] = domain.Finding{
			Kind:     domain.FindingMissingCacheWriteRate,
			Severity: domain.SeverityWarning,
			Detail:   fmt.Sprintf("provider %s, model %s: no rate for cache writes of duration %s", m.provider, m.model, m.duration),
		}
	}
	return findings
}

// runUsages lists the requests of every actor of the run.
func runUsages(run domain.RunAggregate) []domain.InvocationUsage {
	actors := append([]domain.ActorAggregate{run.Orchestrator}, run.Agents...)
	if run.Unattributed != nil {
		actors = append(actors, *run.Unattributed)
	}
	var usages []domain.InvocationUsage
	for _, a := range actors {
		usages = append(usages, withTokens(a.Invocations)...)
	}
	return usages
}
