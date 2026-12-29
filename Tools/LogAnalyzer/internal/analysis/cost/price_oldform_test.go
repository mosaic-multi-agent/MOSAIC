package cost_test

// Regression: old-form entries of a provider that has its own durations are
// priced by the harness setting, as before.

import (
	"testing"

	"mosaic-log-analyzer/internal/analysis/cost"
	"mosaic-log-analyzer/internal/domain"
)

var drSettings = []struct {
	name    string
	setting domain.CacheWriteTier
	rate    int64 // nanodollars per unsplit cache-write token
}{
	{"not configured", "", 3750},
	{"5m", domain.CacheWriteTier5m, 3750},
	{"1h", domain.CacheWriteTier1h, 6000},
}

func TestPriceInvocation_OldFormEntry_UnsplitFollowsTheHarnessSetting(t *testing.T) {
	table := drTable(domain.ModelPricing{Standard: drOldRates(t)}, "7d")

	for _, c := range drSettings {
		t.Run(c.name, func(t *testing.T) {
			got := cost.PriceInvocation(drUnsplit(400), table, c.setting)

			// The tier is reported as given; only its rate is defaulted.
			drAssert(t, got, drWant{write: drKnown(400 * c.rate), complete: true, assumed: 400, tier: c.setting})
		})
	}
}

func TestPriceInvocation_OldFormEntry_SplitUsesTheFiveMinuteAndHourRates(t *testing.T) {
	table := drTable(domain.ModelPricing{Standard: drOldRates(t)}, "7d")

	for _, c := range drSettings {
		got := cost.PriceInvocation(drUsage(1000, 400, 600), table, c.setting)

		drAssert(t, got, drWant{write: drKnown(400*3750 + 600*6000), complete: true})
	}
}

func TestPriceInvocation_OldFormEntry_LongContextFollowsTheHarnessSetting(t *testing.T) {
	long := drOldRates(t)
	long.CacheWrite5m, long.CacheWrite1h = drRate(t, "7.50"), drRate(t, "12.00")
	table := drTable(domain.ModelPricing{
		Standard:       drOldRates(t),
		HasLongContext: true,
		LongContext:    domain.LongContextPricing{Threshold: 10_000, Rates: long},
	}, "7d")

	got := cost.PriceInvocation(drLongRequest(400, -1, -1), table, domain.CacheWriteTier1h)

	drAssert(t, got, drWant{write: drKnown(400 * 12000), complete: true, assumed: 400, tier: "1h"})
}
