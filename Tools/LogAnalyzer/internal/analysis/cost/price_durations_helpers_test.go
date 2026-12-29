package cost_test

// Shared builders for pricing by provider duration. Rates are per million
// tokens, so a rate of "3.00" is 3000 nanodollars per token.

import (
	"reflect"
	"testing"

	"mosaic-log-analyzer/internal/analysis/cost"
	"mosaic-log-analyzer/internal/domain"
)

const (
	drAcme  = domain.ProviderID("acme")
	drModel = domain.ModelID("acme-model")
)

func drRate(t *testing.T, s string) domain.Rate {
	t.Helper()
	r, err := domain.ParseRate(s)
	if err != nil {
		t.Fatalf("ParseRate(%q): %v", s, err)
	}
	return r
}

// drDurationRates builds a rate set of the own-durations form: input 2000,
// cache read 100 and output 10000 nanodollars per token.
func drDurationRates(t *testing.T, writes map[domain.CacheWriteTier]string) domain.RateSet {
	t.Helper()
	rates := map[domain.CacheWriteTier]domain.Rate{}
	for d, s := range writes {
		rates[d] = drRate(t, s)
	}
	return domain.RateSet{
		Input: drRate(t, "2"), CacheRead: drRate(t, "0.1"), Output: drRate(t, "10"),
		CacheWrites: domain.NewDurationRates(rates),
	}
}

// drOldRates is an old-form set: 5m at 3750 and 1h at 6000 nanodollars.
func drOldRates(t *testing.T) domain.RateSet {
	t.Helper()
	return domain.RateSet{
		Input: drRate(t, "3.00"), CacheRead: drRate(t, "0.30"), Output: drRate(t, "15.00"),
		CacheWrite5m: drRate(t, "3.75"), CacheWrite1h: drRate(t, "6.00"),
	}
}

// drTable holds one entry of provider acme, whose durations are 5m, 1h and 7d
// with the given assumed one ("" for none).
func drTable(entry domain.ModelPricing, assumed domain.CacheWriteTier) domain.PricingTable {
	entry.Provider, entry.Model = drAcme, drModel
	return domain.NewPricingTable([]domain.ModelPricing{entry}).WithCacheWrites(domain.ProviderCacheWrites{
		Provider:  drAcme,
		Durations: []domain.CacheWriteTier{"5m", "1h", "7d"},
		Assumed:   assumed,
	})
}

func drOwnTable(t *testing.T, assumed domain.CacheWriteTier, writes map[domain.CacheWriteTier]string) domain.PricingTable {
	t.Helper()
	return drTable(domain.ModelPricing{Standard: drDurationRates(t, writes)}, assumed)
}

// drUsage is a request with 1000 input, 2000 cache-read and 100 output tokens
// and the given cache-write total, 5m part and 1h part (negative = not logged).
func drUsage(total, fiveMin, hour int64) domain.InvocationUsage {
	u := domain.TokenUsage{
		Input: domain.Tokens(1000), CacheRead: domain.Tokens(2000), Output: domain.Tokens(100),
	}
	if total >= 0 {
		u.CacheCreation = domain.Tokens(total)
	}
	if fiveMin >= 0 {
		u.CacheCreation5m = domain.Tokens(fiveMin)
	}
	if hour >= 0 {
		u.CacheCreation1h = domain.Tokens(hour)
	}
	return domain.InvocationUsage{
		Provider: drAcme, Model: drModel, Harness: domain.HarnessOpenCode, Usage: u,
	}
}

func drUnsplit(total int64) domain.InvocationUsage { return drUsage(total, -1, -1) }

// drWant is the expected result for the cache writes of one request.
type drWant struct {
	write    domain.MoneyValue
	complete bool
	assumed  int64
	tier     domain.CacheWriteTier
	unpriced []domain.CacheWriteTier
}

func drKnown(nanos int64) domain.MoneyValue { return domain.KnownMoney(domain.Money(nanos)) }

func drAssert(t *testing.T, got cost.InvocationCost, want drWant) {
	t.Helper()
	if !got.Priced {
		t.Errorf("Priced = false, want true")
	}
	if got.Money.CacheCreation != want.write {
		t.Errorf("cache creation = %+v, want %+v", got.Money.CacheCreation, want.write)
	}
	if got.Money.Complete != want.complete {
		t.Errorf("complete = %v, want %v", got.Money.Complete, want.complete)
	}
	if got.AssumedTierCacheWrite != want.assumed || got.AssumedTier != want.tier {
		t.Errorf("assumed = %d at %q, want %d at %q",
			got.AssumedTierCacheWrite, got.AssumedTier, want.assumed, want.tier)
	}
	if !reflect.DeepEqual(got.UnpricedDurations, want.unpriced) {
		t.Errorf("unpriced durations = %v, want %v", got.UnpricedDurations, want.unpriced)
	}
}

func drDurations(d ...domain.CacheWriteTier) []domain.CacheWriteTier { return d }
