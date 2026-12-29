package cost

import "mosaic-log-analyzer/internal/domain"

// cacheWritePrice is the priced cache write of one request.
type cacheWritePrice struct {
	money domain.MoneyValue
	// complete is false when any cache-write token has no rate.
	complete bool
	// assumed counts the tokens really priced at assumedAs.
	assumed   int64
	assumedAs domain.CacheWriteTier
	// unpriced lists the durations that lack a rate.
	unpriced []domain.CacheWriteTier
}

// cacheWritePart is the share of a cache write priced at one duration's rate.
type cacheWritePart struct {
	tokens   domain.TokenCount
	duration domain.CacheWriteTier // "" when no duration applies
	assumed  bool                  // the request reported no duration for it
}

// priceCacheWrite prices the cache-write tokens of one request: the 5m and 1h
// split at their own rates, the unsplit remainder at the rate of the duration
// assumed for it. That duration is the provider's for an entry with its own
// durations and the harness setting for an old-form entry. Tokens without a rate
// are left out of the money, never priced at another duration's rate.
func priceCacheWrite(usage domain.TokenUsage, rates domain.RateSet, assumedDuration domain.CacheWriteTier) cacheWritePrice {
	parts := []cacheWritePart{
		{tokens: usage.CacheCreation5m, duration: domain.CacheWriteTier5m},
		{tokens: usage.CacheCreation1h, duration: domain.CacheWriteTier1h},
		{tokens: usage.UnsplitCacheCreation(), duration: assumedDuration, assumed: true},
	}

	result := cacheWritePrice{complete: true}
	var known []domain.MoneyValue
	var pricedTokens int64
	var missing []domain.CacheWriteTier
	for _, part := range parts {
		tokens, present := part.tokens.Value()
		if !present {
			continue
		}
		if tokens == 0 {
			known = append(known, domain.KnownMoney(0))
			continue
		}
		rate, found := rates.CacheWriteRate(part.duration)
		if !found {
			result.complete = false
			if part.duration != "" {
				missing = append(missing, part.duration)
			}
			continue
		}
		known = append(known, rate.Apply(part.tokens))
		pricedTokens += tokens
		if part.assumed {
			result.assumed, result.assumedAs = tokens, part.duration
		}
	}

	result.unpriced = domain.MergeCacheWriteTiers(missing)
	if !result.complete && pricedTokens == 0 {
		result.money = domain.UnpricedMoney()
		return result
	}
	result.money, _ = domain.SumMoney(known...)
	return result
}

// assumedDurationFor is the duration that prices cache writes logged without
// one: the provider's assumed duration ("" when none is in effect) for an entry
// with its own durations, else the harness setting.
func assumedDurationFor(entry domain.ModelPricing, table domain.PricingTable, harnessTier domain.CacheWriteTier) domain.CacheWriteTier {
	if entry.UsesOwnDurations() {
		writes, _ := table.CacheWritesFor(entry.Provider)
		return writes.Assumed
	}
	// The old form has two rates only; anything but 1h prices at the 5m rate.
	if harnessTier == domain.CacheWriteTier1h {
		return domain.CacheWriteTier1h
	}
	return domain.CacheWriteTier5m
}
