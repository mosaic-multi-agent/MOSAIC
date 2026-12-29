package cost

import "mosaic-log-analyzer/internal/domain"

// InvocationCost is the priced result for one invocation.
type InvocationCost struct {
	Model    domain.ModelID
	Provider domain.ProviderID
	Tier     Tier
	Priced   bool // false when the model had no pricing entry
	Tokens   domain.TokenUsage
	Money    domain.CategoryMoney
	// AssumedTierCacheWrite is the number of cache-write tokens of this request
	// priced at an assumed duration because the request carried no tier split. 0
	// when unpriced, when there is no cache write, or when the split was reported.
	AssumedTierCacheWrite int64
	// AssumedTier is the duration used for AssumedTierCacheWrite; "" when that is 0.
	AssumedTier domain.CacheWriteTier
	// UnpricedDurations lists the durations of this request's cache writes for
	// which the entry has no rate, in MergeCacheWriteTiers order; nil when none.
	UnpricedDurations []domain.CacheWriteTier
}

// PriceInvocation prices one request (one usage record, or one usage-bearing
// event of a legacy actor).
//
// Binding rules:
//   - The tier is chosen per request. When TierLongContext is selected, EVERY
//     token category of the request (input, cache read, both cache-write tiers,
//     output) is priced from the long-context rate set; otherwise from the
//     standard set. The cliff is all-or-nothing: no graduated calculation exists.
//   - Cache-write tokens reported with the tier split are priced at the 5m and 1h
//     rates. Cache-write tokens not covered by a split (the whole count when no
//     split was reported) are priced at an assumed duration and counted in
//     AssumedTierCacheWrite: the provider's assumed duration for an entry with
//     its own durations, else cacheWriteTier (the harness setting). Everything
//     lands in the one CacheCreation cell.
//   - Cache-write tokens whose duration has no rate are left out of
//     CacheCreation (MoneyUnpriced when none is priced) and make Money.Complete
//     false; the other categories stay priced.
//   - A model with no entry (found == false) yields Priced=false and every money
//     cell MoneyUnpriced - never MoneyKnown(0) - and no assumed-tier tokens.
//   - An absent token category yields MoneyNoData for that category and
//     contributes nothing to the total.
func PriceInvocation(inv domain.InvocationUsage, table domain.PricingTable, cacheWriteTier domain.CacheWriteTier) InvocationCost {
	result := InvocationCost{
		Model:    inv.Model,
		Provider: inv.Provider,
		Tokens:   inv.Usage,
	}

	entry, found := table.LookupFor(inv.Provider, inv.Model)
	if !found {
		// No pricing entry: all money cells are MoneyUnpriced - never MoneyKnown(0).
		unpriced := domain.UnpricedMoney()
		total, complete := domain.SumMoney(unpriced, unpriced, unpriced, unpriced)
		result.Priced = false
		result.Money = domain.CategoryMoney{
			Input:         unpriced,
			CacheRead:     unpriced,
			CacheCreation: unpriced,
			Output:        unpriced,
			Total:         total,
			Complete:      complete,
		}
		return result
	}

	result.Priced = true

	tier, _ := SelectTier(inv.Usage, entry)
	result.Tier = tier

	rates := entry.Standard
	if tier == TierLongContext {
		rates = entry.LongContext.Rates
	}

	usage := inv.Usage
	inputMoney := rates.Input.Apply(usage.Input)
	cacheReadMoney := rates.CacheRead.Apply(usage.CacheRead)
	write := priceCacheWrite(usage, rates, assumedDurationFor(entry, table, cacheWriteTier))
	outputMoney := rates.Output.Apply(usage.Output)
	result.AssumedTierCacheWrite = write.assumed
	result.AssumedTier = write.assumedAs
	if write.assumed > 0 && !entry.UsesOwnDurations() {
		// Under the old form the setting is reported as given, also when unset.
		result.AssumedTier = cacheWriteTier
	}
	result.UnpricedDurations = write.unpriced

	total, complete := domain.SumMoney(inputMoney, cacheReadMoney, write.money, outputMoney)

	result.Money = domain.CategoryMoney{
		Input:         inputMoney,
		CacheRead:     cacheReadMoney,
		CacheCreation: write.money,
		Output:        outputMoney,
		Total:         total,
		Complete:      complete && write.complete,
	}

	return result
}

// RatesFor returns the rate set that prices the request: the long-context set
// when the request selects that tier, otherwise the standard set. found is false
// when the model has no pricing entry.
func RatesFor(inv domain.InvocationUsage, table domain.PricingTable) (rates domain.RateSet, found bool) {
	entry, found := table.LookupFor(inv.Provider, inv.Model)
	if !found {
		return domain.RateSet{}, false
	}
	if tier, _ := SelectTier(inv.Usage, entry); tier == TierLongContext {
		return entry.LongContext.Rates, true
	}
	return entry.Standard, true
}

// SumCosts folds per-invocation costs into one CategoryMoney by the rules of
// domain.SumCategoryMoney.
func SumCosts(costs ...InvocationCost) domain.CategoryMoney {
	moneys := make([]domain.CategoryMoney, len(costs))
	for i, c := range costs {
		moneys[i] = c.Money
	}
	return domain.SumCategoryMoney(moneys...)
}
