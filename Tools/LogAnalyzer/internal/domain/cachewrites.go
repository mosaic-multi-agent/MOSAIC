package domain

// DurationRates holds the cache-write rates of one rate set by duration. It is
// immutable; a duration without a rate is absent, never zero.
type DurationRates struct {
	rates map[CacheWriteTier]Rate
}

// NewDurationRates returns the rates of the given durations.
func NewDurationRates(rates map[CacheWriteTier]Rate) *DurationRates {
	copied := make(map[CacheWriteTier]Rate, len(rates))
	for d, r := range rates {
		copied[d] = r
	}
	return &DurationRates{rates: copied}
}

// Rate returns the rate of d; found is false when there is none. A nil receiver
// has no rates.
func (r *DurationRates) Rate(d CacheWriteTier) (rate Rate, found bool) {
	if r == nil {
		return 0, false
	}
	rate, found = r.rates[d]
	return rate, found
}

// Durations lists the durations that have a rate, in MergeCacheWriteTiers order.
func (r *DurationRates) Durations() []CacheWriteTier {
	if r == nil {
		return nil
	}
	durations := make([]CacheWriteTier, 0, len(r.rates))
	for d := range r.rates {
		durations = append(durations, d)
	}
	return MergeCacheWriteTiers(durations)
}

// CacheWriteRate returns the rate for cache writes of duration d. The old form
// has exactly 5m and 1h.
func (r RateSet) CacheWriteRate(d CacheWriteTier) (rate Rate, found bool) {
	if r.CacheWrites != nil {
		return r.CacheWrites.Rate(d)
	}
	switch d {
	case CacheWriteTier5m:
		return r.CacheWrite5m, true
	case CacheWriteTier1h:
		return r.CacheWrite1h, true
	}
	return 0, false
}

// UsesOwnDurations reports whether the entry is written with its provider's own
// durations (Standard.CacheWrites is not nil).
func (p ModelPricing) UsesOwnDurations() bool {
	return p.Standard.CacheWrites != nil
}

// ProviderCacheWrites is the merged cache-write settings of one provider.
type ProviderCacheWrites struct {
	Provider  ProviderID
	Durations []CacheWriteTier // distinct names in stated order
	Assumed   CacheWriteTier   // one of Durations, or "" when none is in effect
}

// CacheWritesFor returns the durations of provider p; found is false when p has
// no durations of its own, and always for "".
func (t PricingTable) CacheWritesFor(p ProviderID) (w ProviderCacheWrites, found bool) {
	w, found = t.cacheWrites[p]
	if !found || p == "" || len(w.Durations) == 0 {
		return ProviderCacheWrites{}, false
	}
	w.Durations = append([]CacheWriteTier(nil), w.Durations...)
	return w, true
}

// WithCacheWrites returns a copy of the table with the durations of w.Provider
// added or replaced.
func (t PricingTable) WithCacheWrites(w ProviderCacheWrites) PricingTable {
	all := make(map[ProviderID]ProviderCacheWrites, len(t.cacheWrites)+1)
	for p, existing := range t.cacheWrites {
		all[p] = existing
	}
	w.Durations = append([]CacheWriteTier(nil), w.Durations...)
	all[w.Provider] = w
	// The other maps are shared: a table never mutates them in place.
	t.cacheWrites = all
	return t
}
