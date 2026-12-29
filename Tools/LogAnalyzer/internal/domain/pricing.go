package domain

import (
	"errors"
	"fmt"
	"sort"
)

// RateSet holds the per-category rates of one tier.
type RateSet struct {
	Input        Rate
	CacheRead    Rate
	CacheWrite5m Rate // old form only
	CacheWrite1h Rate // old form only
	Output       Rate
	// CacheWrites holds the rates of an own-durations entry; nil in the old form.
	CacheWrites *DurationRates
}

// LongContextPricing is the optional single long-context tier.
type LongContextPricing struct {
	Threshold int64 // tokens per request (input + cache read + cache write); > 0
	Rates     RateSet
}

// ModelPricing is the entry for one model: a standard rate set plus an optional
// long-context tier.
type ModelPricing struct {
	Provider       ProviderID // "" = top-level models section
	Model          ModelID
	Standard       RateSet
	LongContext    LongContextPricing // meaningful only when HasLongContext
	HasLongContext bool
	Source         ConfigLevel // level the entry was loaded from
}

// HasLongContextTier reports whether tier selection applies to this model.
func (p ModelPricing) HasLongContextTier() bool { return p.HasLongContext }

// Validate reports why an entry is unusable. An old-form entry requires all five
// rates; an own-durations entry requires input, cache read and output, a provider
// and no 5m or 1h rate. A long-context block additionally needs a positive
// threshold and the same rates in the same form. Errors name the model and the
// offending wire field.
func (p ModelPricing) Validate() error {
	if p.Model.IsEmpty() {
		return errors.New("pricing entry has empty model ID")
	}
	if p.UsesOwnDurations() && p.Provider == "" {
		return fmt.Errorf("pricing entry for %s has cache_write_rates but no provider", p.Model)
	}
	if p.Standard.mixesForms() {
		return fmt.Errorf("pricing entry for %s has both cache_write_rates and cache_write_5m/cache_write_1h", p.Model)
	}
	if field := p.Standard.firstMissing(""); field != "" {
		return fmt.Errorf("pricing entry for %s has zero %s rate", p.Model, field)
	}
	if !p.HasLongContext {
		return nil
	}
	if p.LongContext.Threshold <= 0 {
		return fmt.Errorf("pricing entry for %s has non-positive long_context.threshold", p.Model)
	}
	if p.LongContext.Rates.mixesForms() || (p.LongContext.Rates.CacheWrites != nil) != p.UsesOwnDurations() {
		return fmt.Errorf("pricing entry for %s mixes cache_write_rates and cache_write_5m/cache_write_1h", p.Model)
	}
	if field := p.LongContext.Rates.firstMissing("long_context."); field != "" {
		return fmt.Errorf("pricing entry for %s has zero %s rate", p.Model, field)
	}
	return nil
}

// mixesForms reports whether the set has both duration rates and 5m or 1h rates.
func (r RateSet) mixesForms() bool {
	return r.CacheWrites != nil && (r.CacheWrite5m != 0 || r.CacheWrite1h != 0)
}

// firstMissing returns the wire name (with prefix) of the first required rate
// that is zero, or "" when all are set. Duration rates are never required.
func (r RateSet) firstMissing(prefix string) string {
	fields := []struct {
		name string
		rate Rate
	}{
		{"input", r.Input},
		{"cache_read", r.CacheRead},
		{"cache_write_5m", r.CacheWrite5m},
		{"cache_write_1h", r.CacheWrite1h},
		{"output", r.Output},
	}
	for _, f := range fields {
		isOldWrite := f.name == "cache_write_5m" || f.name == "cache_write_1h"
		if r.CacheWrites != nil && isOldWrite {
			continue
		}
		if f.rate == 0 {
			return prefix + f.name
		}
	}
	return ""
}

// PricingTable is an immutable lookup keyed by (provider, model). Lookup is strict:
// a provider never falls back to the provider-less entries, nor the reverse.
type PricingTable struct {
	entries  map[PricingKey]ModelPricing
	currency CurrencyCode // "" reads as DefaultCurrency
	excluded map[PricingKey]ExcludedPrice

	cacheWrites map[ProviderID]ProviderCacheWrites
}

// NewPricingTable builds a PricingTable from a slice of entries.
func NewPricingTable(entries []ModelPricing) PricingTable {
	m := make(map[PricingKey]ModelPricing, len(entries))
	for _, e := range entries {
		m[PricingKey{e.Provider, e.Model}] = e
	}
	return PricingTable{entries: m}
}

// EmptyPricingTable returns a table with no entries.
func EmptyPricingTable() PricingTable {
	return PricingTable{entries: make(map[PricingKey]ModelPricing)}
}

// Lookup resolves a model in the provider-less (top-level models) section.
func (t PricingTable) Lookup(m ModelID) (entry ModelPricing, found bool) {
	return t.LookupFor("", m)
}

// LookupFor resolves (provider, model) strictly. found=false is the explicit
// not-configured outcome and is never represented by a zero-valued ModelPricing.
func (t PricingTable) LookupFor(p ProviderID, m ModelID) (entry ModelPricing, found bool) {
	entry, found = t.entries[PricingKey{p, m}]
	return
}

// Models returns the distinct model IDs in sorted order.
func (t PricingTable) Models() []ModelID {
	if len(t.entries) == 0 {
		return nil
	}
	seen := make(map[ModelID]struct{}, len(t.entries))
	models := make([]ModelID, 0, len(t.entries))
	for k := range t.entries {
		if _, dup := seen[k.Model]; dup {
			continue
		}
		seen[k.Model] = struct{}{}
		models = append(models, k.Model)
	}
	sort.Slice(models, func(i, j int) bool {
		return string(models[i]) < string(models[j])
	})
	return models
}

// Len returns the number of entries in the table.
func (t PricingTable) Len() int { return len(t.entries) }

// With returns a copy of the table with the entry added or replaced. The table is
// never mutated in place, so a re-price cannot race a render.
func (t PricingTable) With(entry ModelPricing) PricingTable {
	m := make(map[PricingKey]ModelPricing, len(t.entries)+1)
	for k, e := range t.entries {
		m[k] = e
	}
	key := PricingKey{entry.Provider, entry.Model}
	m[key] = entry
	out := PricingTable{entries: m, currency: t.currency, cacheWrites: t.cacheWrites}
	if len(t.excluded) > 0 {
		out.excluded = make(map[PricingKey]ExcludedPrice, len(t.excluded))
		for k, e := range t.excluded {
			if k != key {
				out.excluded[k] = e
			}
		}
	}
	return out
}
