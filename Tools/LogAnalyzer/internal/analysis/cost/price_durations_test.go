package cost_test

// Pricing of one request whose entry is written with its provider's own
// durations.

import (
	"testing"

	"mosaic-log-analyzer/internal/analysis/cost"
	"mosaic-log-analyzer/internal/domain"
)

var drAllRates = map[domain.CacheWriteTier]string{"5m": "3", "1h": "4", "7d": "9"}

func TestPriceInvocation_OwnDurations_UnsplitUsesTheAssumedDurationWhateverTheSetting(t *testing.T) {
	table := drOwnTable(t, "7d", drAllRates)

	for _, setting := range []domain.CacheWriteTier{"", domain.CacheWriteTier5m, domain.CacheWriteTier1h} {
		got := cost.PriceInvocation(drUnsplit(400), table, setting)

		drAssert(t, got, drWant{write: drKnown(400 * 9000), complete: true, assumed: 400, tier: "7d"})
	}
}

func TestPriceInvocation_OwnDurations_SplitUsesTheRatesOfItsDurations(t *testing.T) {
	table := drOwnTable(t, "7d", drAllRates)

	got := cost.PriceInvocation(drUsage(1000, 400, 600), table, domain.CacheWriteTier1h)

	drAssert(t, got, drWant{write: drKnown(400*3000 + 600*4000), complete: true})
}

func TestPriceInvocation_OwnDurations_SplitAndUnsplitRemainderTogether(t *testing.T) {
	table := drOwnTable(t, "7d", drAllRates)

	got := cost.PriceInvocation(drUsage(100, 40, -1), table, "")

	drAssert(t, got, drWant{write: drKnown(40*3000 + 60*9000), complete: true, assumed: 60, tier: "7d"})
}

func TestPriceInvocation_OwnDurations_WithoutAssumedDurationUnsplitIsUnpriced(t *testing.T) {
	table := drOwnTable(t, "", drAllRates)

	got := cost.PriceInvocation(drUnsplit(400), table, domain.CacheWriteTier5m)

	drAssert(t, got, drWant{write: domain.UnpricedMoney()})
}

func TestPriceInvocation_OwnDurations_WithoutAssumedDurationSplitIsStillPriced(t *testing.T) {
	table := drOwnTable(t, "", drAllRates)

	got := cost.PriceInvocation(drUsage(500, 400, -1), table, "")

	drAssert(t, got, drWant{write: drKnown(400 * 3000)})
}

func TestPriceInvocation_OwnDurations_NoRateForTheAssumedDurationIsUnpriced(t *testing.T) {
	table := drOwnTable(t, "7d", map[domain.CacheWriteTier]string{"5m": "3", "1h": "4"})

	got := cost.PriceInvocation(drUnsplit(400), table, domain.CacheWriteTier1h)

	drAssert(t, got, drWant{write: domain.UnpricedMoney(), unpriced: drDurations("7d")})
}

func TestPriceInvocation_OwnDurations_OtherCategoriesStayPricedBesideAnUnpricedWrite(t *testing.T) {
	table := drOwnTable(t, "7d", nil)

	got := cost.PriceInvocation(drUnsplit(400), table, "")

	m := got.Money
	if m.Input != drKnown(1000*2000) || m.CacheRead != drKnown(2000*100) || m.Output != drKnown(100*10000) {
		t.Errorf("input, cache read, output = %+v, %+v, %+v, want priced", m.Input, m.CacheRead, m.Output)
	}
	if want := drKnown(2_000_000 + 200_000 + 1_000_000); m.Total != want {
		t.Errorf("total = %+v, want %+v", m.Total, want)
	}
	drAssert(t, got, drWant{write: domain.UnpricedMoney(), unpriced: drDurations("7d")})
}

func TestPriceInvocation_OwnDurations_AssumedPartStaysCountedBesideAnUnpricedSplitPart(t *testing.T) {
	table := drOwnTable(t, "7d", map[domain.CacheWriteTier]string{"7d": "9"})

	got := cost.PriceInvocation(drUsage(100, 40, -1), table, "")

	drAssert(t, got, drWant{write: drKnown(60 * 9000), assumed: 60, tier: "7d", unpriced: drDurations("5m")})
}

func TestPriceInvocation_OwnDurations_UnpricedRemainderBesideAPricedSplitPartIsNotAssumed(t *testing.T) {
	table := drOwnTable(t, "7d", map[domain.CacheWriteTier]string{"5m": "3"})

	got := cost.PriceInvocation(drUsage(100, 40, -1), table, "")

	drAssert(t, got, drWant{write: drKnown(40 * 3000), unpriced: drDurations("7d")})
}

func TestPriceInvocation_OwnDurations_SplitWithoutRateIsUnpriced(t *testing.T) {
	table := drOwnTable(t, "7d", map[domain.CacheWriteTier]string{"7d": "9"})

	got := cost.PriceInvocation(drUsage(1000, 400, 600), table, "")

	drAssert(t, got, drWant{write: domain.UnpricedMoney(), unpriced: drDurations("5m", "1h")})
}

func TestPriceInvocation_OwnDurations_RateForOnlyOneOfTwoSplitDurationsIsPartial(t *testing.T) {
	table := drOwnTable(t, "7d", map[domain.CacheWriteTier]string{"1h": "4"})

	got := cost.PriceInvocation(drUsage(1000, 400, 600), table, "")

	drAssert(t, got, drWant{write: drKnown(600 * 4000), unpriced: drDurations("5m")})
}

func TestPriceInvocation_OwnDurations_ZeroRateIsARealRate(t *testing.T) {
	table := drOwnTable(t, "7d", map[domain.CacheWriteTier]string{"7d": "0"})

	got := cost.PriceInvocation(drUnsplit(400), table, "")

	drAssert(t, got, drWant{write: drKnown(0), complete: true, assumed: 400, tier: "7d"})
}

func TestPriceInvocation_OwnDurations_NoWriteTokensNeedNoRate(t *testing.T) {
	cases := []struct {
		name  string
		usage domain.InvocationUsage
		want  domain.MoneyValue
	}{
		{"total of zero", drUnsplit(0), drKnown(0)},
		{"zero split", drUsage(0, 0, 0), drKnown(0)},
		{"not logged", drUsage(-1, -1, -1), domain.NoMoneyData()},
	}
	table := drOwnTable(t, "7d", nil)

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := cost.PriceInvocation(c.usage, table, "")

			drAssert(t, got, drWant{write: c.want, complete: true})
		})
	}
}

func TestPriceInvocation_OwnDurations_WithoutProviderSettingsInTheTableUnsplitIsUnpriced(t *testing.T) {
	entry := domain.ModelPricing{Provider: drAcme, Model: drModel, Standard: drDurationRates(t, drAllRates)}
	table := domain.NewPricingTable([]domain.ModelPricing{entry})

	got := cost.PriceInvocation(drUnsplit(400), table, domain.CacheWriteTier5m)

	drAssert(t, got, drWant{write: domain.UnpricedMoney()})
}

// drLongTable has a long-context tier from 10,000 tokens.
func drLongTable(t *testing.T, standard, long map[domain.CacheWriteTier]string) domain.PricingTable {
	t.Helper()
	return drTable(domain.ModelPricing{
		Standard:       drDurationRates(t, standard),
		HasLongContext: true,
		LongContext:    domain.LongContextPricing{Threshold: 10_000, Rates: drDurationRates(t, long)},
	}, "7d")
}

func drLongRequest(total, fiveMin, hour int64) domain.InvocationUsage {
	u := drUsage(total, fiveMin, hour)
	u.Usage.Input = domain.Tokens(20_000)
	return u
}

func TestPriceInvocation_OwnDurations_LongContextUsesTheLongRates(t *testing.T) {
	table := drLongTable(t, drAllRates, map[domain.CacheWriteTier]string{"5m": "6", "7d": "18"})

	unsplit := cost.PriceInvocation(drLongRequest(400, -1, -1), table, "")
	split := cost.PriceInvocation(drLongRequest(500, 500, -1), table, "")

	drAssert(t, unsplit, drWant{write: drKnown(400 * 18000), complete: true, assumed: 400, tier: "7d"})
	drAssert(t, split, drWant{write: drKnown(500 * 6000), complete: true})
}

func TestPriceInvocation_OwnDurations_LongContextWithoutRateNeverUsesTheStandardRate(t *testing.T) {
	table := drLongTable(t, drAllRates, nil)

	unsplit := cost.PriceInvocation(drLongRequest(400, -1, -1), table, "")
	split := cost.PriceInvocation(drLongRequest(500, 500, -1), table, "")

	drAssert(t, unsplit, drWant{write: domain.UnpricedMoney(), unpriced: drDurations("7d")})
	drAssert(t, split, drWant{write: domain.UnpricedMoney(), unpriced: drDurations("5m")})
}

func TestPriceInvocation_ModelWithoutEntry_NamesNoUnpricedDuration(t *testing.T) {
	got := cost.PriceInvocation(drUnsplit(400), domain.EmptyPricingTable(), domain.CacheWriteTier5m)

	if got.Priced || got.UnpricedDurations != nil {
		t.Errorf("Priced = %v, unpriced durations = %v, want false and nil", got.Priced, got.UnpricedDurations)
	}
}
