package domain_test

// Tests for adding a currency exclusion to an existing pricing table.

import (
	"reflect"
	"testing"

	"mosaic-log-analyzer/internal/domain"
)

func excludedFixture(t *testing.T) (domain.PricingTable, domain.ExcludedPrice) {
	t.Helper()
	entry := func(model domain.ModelID) domain.ModelPricing {
		return domain.ModelPricing{Provider: "acme", Model: model, Standard: domain.RateSet{Input: 1, CacheRead: 1, Output: 1}}
	}
	earlier := domain.ExcludedPrice{
		Key:      domain.PricingKey{Provider: "acme", Model: "earlier"},
		Level:    domain.LevelGlobal,
		Path:     "/global/pricing.yaml",
		Currency: domain.CurrencyEUR,
	}
	table := domain.NewPricingTableIn(domain.CurrencyUSD,
		[]domain.ModelPricing{entry("dropped"), entry("kept")},
		[]domain.ExcludedPrice{earlier},
	).WithCacheWrites(domain.ProviderCacheWrites{Provider: "acme", Durations: []domain.CacheWriteTier{"7d"}, Assumed: "7d"})
	added := earlier
	added.Key = domain.PricingKey{Provider: "acme", Model: "dropped"}
	return table, added
}

func TestWithExcluded_RemovesTheEntryAndReportsTheExclusion(t *testing.T) {
	table, added := excludedFixture(t)

	got := table.WithExcluded(added)

	if _, found := got.LookupFor("acme", "dropped"); found {
		t.Error("an excluded key must have no entry")
	}
	if e, ok := got.Excluded(added.Key); !ok || e != added {
		t.Errorf("Excluded = %+v (%v), want %+v", e, ok, added)
	}
}

func TestWithExcluded_KeepsEverythingElseAndLeavesTheOriginalUnchanged(t *testing.T) {
	table, added := excludedFixture(t)

	got := table.WithExcluded(added)

	if got.Currency() != domain.CurrencyUSD {
		t.Errorf("Currency = %q, want USD", got.Currency())
	}
	if _, found := got.LookupFor("acme", "kept"); !found {
		t.Error("other entries must be kept")
	}
	if _, ok := got.Excluded(domain.PricingKey{Provider: "acme", Model: "earlier"}); !ok {
		t.Error("earlier exclusions must be kept")
	}
	before, _ := table.CacheWritesFor("acme")
	after, found := got.CacheWritesFor("acme")
	if !found || !reflect.DeepEqual(before, after) {
		t.Errorf("provider durations = %+v (%v), want %+v", after, found, before)
	}
	if _, found := table.LookupFor("acme", "dropped"); !found {
		t.Error("the original table must not change")
	}
	if _, ok := table.Excluded(added.Key); ok {
		t.Error("the original table must not gain the exclusion")
	}
}
