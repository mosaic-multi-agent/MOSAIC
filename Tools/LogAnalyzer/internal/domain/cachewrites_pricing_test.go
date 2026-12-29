package domain_test

// Rates by cache-write duration, own-durations entries, and the provider
// durations held by a pricing table.

import (
	"reflect"
	"testing"

	"mosaic-log-analyzer/internal/domain"
)

// ownRates returns a rate set in the own-durations form with the given rates.
func ownRates(rates map[domain.CacheWriteTier]domain.Rate) domain.RateSet {
	return domain.RateSet{Input: 2, CacheRead: 1, Output: 10, CacheWrites: domain.NewDurationRates(rates)}
}

// ownEntry returns a valid own-durations entry of provider "acme" that has a
// long-context set.
func ownEntry() domain.ModelPricing {
	rates := map[domain.CacheWriteTier]domain.Rate{"30m": 3, "12h": 5}
	return domain.ModelPricing{
		Provider:       "acme",
		Model:          "m1",
		Standard:       ownRates(rates),
		HasLongContext: true,
		LongContext:    domain.LongContextPricing{Threshold: 100, Rates: ownRates(rates)},
	}
}

func assertDurationRate(t *testing.T, set domain.RateSet, d domain.CacheWriteTier, want domain.Rate, wantFound bool) {
	t.Helper()
	got, found := set.CacheWriteRate(d)
	if found != wantFound || got != want {
		t.Errorf("CacheWriteRate(%q) = %d, %v; want %d, %v", d, got, found, want, wantFound)
	}
}

func TestDurationRates_ZeroRateIsDistinctFromMissingRate(t *testing.T) {
	r := domain.NewDurationRates(map[domain.CacheWriteTier]domain.Rate{"30m": 0})

	zero, zeroFound := r.Rate("30m")
	_, missingFound := r.Rate("12h")

	if !zeroFound || zero != 0 {
		t.Errorf("Rate(30m) = %d, %v; want 0, true", zero, zeroFound)
	}
	if missingFound {
		t.Error("Rate(12h) found, want not found")
	}
}

func TestDurationRates_NilReceiverHasNoRates(t *testing.T) {
	var r *domain.DurationRates

	_, found := r.Rate("30m")

	if found {
		t.Error("nil DurationRates reports a rate")
	}
	if d := r.Durations(); len(d) != 0 {
		t.Errorf("nil DurationRates durations = %v, want none", d)
	}
}

func TestDurationRates_DurationsAreOrderedByLength(t *testing.T) {
	r := domain.NewDurationRates(map[domain.CacheWriteTier]domain.Rate{"7d": 1, "30m": 2, "12h": 3})

	got := r.Durations()

	want := []domain.CacheWriteTier{"30m", "12h", "7d"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Durations() = %v, want %v", got, want)
	}
}

func TestDurationRates_DoesNotFollowLaterChangesOfItsSource(t *testing.T) {
	source := map[domain.CacheWriteTier]domain.Rate{"30m": 2}
	r := domain.NewDurationRates(source)

	source["30m"] = 9
	source["12h"] = 9

	if got, _ := r.Rate("30m"); got != 2 {
		t.Errorf("Rate(30m) = %d, want 2", got)
	}
	if _, found := r.Rate("12h"); found {
		t.Error("Rate(12h) found after the source map changed")
	}
}

func TestCacheWriteRate_OldFormHasExactlyFiveMinutesAndOneHour(t *testing.T) {
	set := domain.RateSet{Input: 2, CacheRead: 1, CacheWrite5m: 3, CacheWrite1h: 4, Output: 10}

	assertDurationRate(t, set, "5m", 3, true)
	assertDurationRate(t, set, "1h", 4, true)
	assertDurationRate(t, set, "30m", 0, false)
}

func TestCacheWriteRate_OwnDurationsFormUsesItsOwnRates(t *testing.T) {
	set := ownRates(map[domain.CacheWriteTier]domain.Rate{"30m": 3, "5m": 7})

	assertDurationRate(t, set, "30m", 3, true)
	assertDurationRate(t, set, "5m", 7, true)
	assertDurationRate(t, set, "1h", 0, false)
}

func TestUsesOwnDurations_FollowsTheWayTheEntryIsWritten(t *testing.T) {
	if !ownEntry().UsesOwnDurations() {
		t.Error("own-durations entry reports the old form")
	}
	if validEntry("m1").UsesOwnDurations() {
		t.Error("old-form entry reports own durations")
	}
}

func TestValidate_OwnDurationsEntryIsValid(t *testing.T) {
	cases := []struct {
		name string
		edit func(*domain.ModelPricing)
	}{
		{"all rates", func(*domain.ModelPricing) {}},
		{"one duration rate missing", func(e *domain.ModelPricing) {
			e.Standard = ownRates(map[domain.CacheWriteTier]domain.Rate{"30m": 3})
		}},
		{"no duration rate in either set", func(e *domain.ModelPricing) {
			e.Standard = ownRates(nil)
			e.LongContext.Rates = ownRates(nil)
		}},
		{"no long-context set", func(e *domain.ModelPricing) {
			e.HasLongContext = false
			e.LongContext = domain.LongContextPricing{}
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			e := ownEntry()
			tc.edit(&e)

			if err := e.Validate(); err != nil {
				t.Errorf("Validate() = %v, want nil", err)
			}
		})
	}
}

func TestValidate_OwnDurationsEntryIsRejected(t *testing.T) {
	cases := []struct {
		name string
		edit func(*domain.ModelPricing)
	}{
		{"no provider", func(e *domain.ModelPricing) { e.Provider = "" }},
		{"zero input", func(e *domain.ModelPricing) { e.Standard.Input = 0 }},
		{"zero cache read", func(e *domain.ModelPricing) { e.Standard.CacheRead = 0 }},
		{"zero output", func(e *domain.ModelPricing) { e.Standard.Output = 0 }},
		{"zero long-context input", func(e *domain.ModelPricing) { e.LongContext.Rates.Input = 0 }},
		{"non-positive threshold", func(e *domain.ModelPricing) { e.LongContext.Threshold = 0 }},
		{"5m rate set", func(e *domain.ModelPricing) { e.Standard.CacheWrite5m = 3 }},
		{"1h rate set", func(e *domain.ModelPricing) { e.Standard.CacheWrite1h = 3 }},
		{"long context in the old form", func(e *domain.ModelPricing) {
			e.LongContext.Rates = validRates(1)
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			e := ownEntry()
			if err := e.Validate(); err != nil {
				t.Fatalf("Validate() of the unedited entry = %v, want nil", err)
			}
			tc.edit(&e)

			if err := e.Validate(); err == nil {
				t.Error("Validate() = nil, want an error")
			}
		})
	}
}

func acmeWrites(assumed domain.CacheWriteTier, durations ...domain.CacheWriteTier) domain.ProviderCacheWrites {
	return domain.ProviderCacheWrites{Provider: "acme", Durations: durations, Assumed: assumed}
}

func assertCacheWrites(t *testing.T, table domain.PricingTable, want domain.ProviderCacheWrites) {
	t.Helper()
	got, found := table.CacheWritesFor(want.Provider)
	if !found {
		t.Fatalf("CacheWritesFor(%q) not found", want.Provider)
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("CacheWritesFor(%q) = %+v, want %+v", want.Provider, got, want)
	}
}

func TestCacheWritesFor_ProviderWithoutDurationsIsNotFound(t *testing.T) {
	table := domain.NewPricingTable([]domain.ModelPricing{validEntry("m1")}).
		WithCacheWrites(acmeWrites("30m", "30m"))

	for _, p := range []domain.ProviderID{"", "other"} {
		if w, found := table.CacheWritesFor(p); found {
			t.Errorf("CacheWritesFor(%q) = %+v, want not found", p, w)
		}
	}
}

func TestWithCacheWrites_AddsAndReplacesWithoutChangingTheOriginal(t *testing.T) {
	base := domain.NewPricingTable([]domain.ModelPricing{validEntry("m1")})

	first := base.WithCacheWrites(acmeWrites("30m", "30m", "12h"))
	second := first.WithCacheWrites(acmeWrites("7d", "7d"))

	if _, found := base.CacheWritesFor("acme"); found {
		t.Error("the original table gained durations")
	}
	assertCacheWrites(t, first, acmeWrites("30m", "30m", "12h"))
	assertCacheWrites(t, second, acmeWrites("7d", "7d"))
	if _, found := second.Lookup("m1"); !found {
		t.Error("entries were lost")
	}
}

func TestPricingTableWith_KeepsProviderDurations(t *testing.T) {
	table := domain.NewPricingTable(nil).WithCacheWrites(acmeWrites("", "30m", "12h"))

	got := table.With(ownEntry())

	assertCacheWrites(t, got, acmeWrites("", "30m", "12h"))
	if _, found := got.LookupFor("acme", "m1"); !found {
		t.Error("the added entry is missing")
	}
}

func TestWithCacheWrites_KeepsTheCurrency(t *testing.T) {
	table := domain.NewPricingTableIn("EUR", nil, nil)

	got := table.WithCacheWrites(acmeWrites("30m", "30m"))

	if got.Currency() != "EUR" {
		t.Errorf("Currency() = %q, want EUR", got.Currency())
	}
}
