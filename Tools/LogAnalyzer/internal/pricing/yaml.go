package pricing

import (
	"fmt"
	"strings"

	"mosaic-log-analyzer/internal/domain"
)

// pricingFileYAML is the top-level wire type for the pricing YAML file.
//
// Wire schema:
//
//	models:
//	  <model-id>:
//	    input: "3.00"
//	    cache_read: "0.30"
//	    cache_write_5m: "3.75"
//	    cache_write_1h: "6.00"
//	    output: "15.00"
//	    long_context:            # optional, one tier per model
//	      threshold: 200000
//	      input: "6.00"
//	      cache_read: "0.60"
//	      cache_write_5m: "7.50"
//	      cache_write_1h: "12.00"
//	      output: "22.50"
//
// A providers block prices requests that carry a provider (provider IDs follow
// models.dev); the top-level models section prices only requests without one:
//
//	providers:
//	  <provider-id>:
//	    models:
//	      <model-id>: { same fields as above }
//
// An optional top-level currency key ("USD" or "EUR") states the currency of all
// rates in the file; without it the rates are read in the effective currency.
//
// A provider may state its own cache-write durations. Its entries then give one
// rate per duration instead of cache_write_5m and cache_write_1h:
//
//	providers:
//	  <provider-id>:
//	    cache_write_durations: ["30m", "12h"]
//	    assumed_cache_write_duration: "30m"
//	    models:
//	      <model-id>:
//	        input: "2.00"
//	        cache_read: "0.10"
//	        cache_write_rates: { 30m: "2.50", 12h: "5.00" }
//	        output: "10.00"
//
// All rate values are decimal amounts per 1,000,000 tokens stored as quoted strings
// so YAML float parsing cannot silently lose precision.
type pricingFileYAML struct {
	// Currency is the optional currency of every rate in the file ("USD" or "EUR").
	Currency  *string                   `yaml:"currency,omitempty"`
	Models    map[string]modelEntryYAML `yaml:"models"`
	Providers map[string]providerYAML   `yaml:"providers,omitempty"`
}

// providerYAML is one provider section: its cache-write settings and the models
// priced for that provider.
type providerYAML struct {
	CacheWriteDurations []string                  `yaml:"cache_write_durations,omitempty"`
	AssumedDuration     string                    `yaml:"assumed_cache_write_duration,omitempty"`
	Models              map[string]modelEntryYAML `yaml:"models"`
}

// RateSetYAML is the rate wire group shared by the standard and the
// long-context tier.
type RateSetYAML struct {
	Input        string `yaml:"input"`
	CacheRead    string `yaml:"cache_read"`
	CacheWrite5m string `yaml:"cache_write_5m,omitempty"`
	CacheWrite1h string `yaml:"cache_write_1h,omitempty"`
	// An empty map is written: the key alone marks the own-durations form.
	CacheWriteRates map[string]string `yaml:"cache_write_rates,omitzero"`
	Output          string            `yaml:"output"`
}

// longContextYAML is the optional long-context block: a threshold plus its own
// rate set.
type longContextYAML struct {
	Threshold   int64 `yaml:"threshold"`
	RateSetYAML `yaml:",inline"`
}

// modelEntryYAML is the per-model wire type. The retired-schema keys are decoded
// only to recognise an old-format entry; they are never written for new entries.
type modelEntryYAML struct {
	RateSetYAML `yaml:",inline"`
	LongContext *longContextYAML `yaml:"long_context,omitempty"`

	OldCachedInput    any `yaml:"cached_input,omitempty"`
	OldCacheWrite     any `yaml:"cache_write,omitempty"`
	OldOutputUnder    any `yaml:"output_under_threshold,omitempty"`
	OldOutputAt       any `yaml:"output_at_threshold,omitempty"`
	OldContextLengthT any `yaml:"context_length_threshold,omitempty"`
}

// oldKeys returns the retired-schema keys present on the entry.
func (e modelEntryYAML) oldKeys() []string {
	candidates := []struct {
		name string
		val  any
	}{
		{"cached_input", e.OldCachedInput},
		{"cache_write", e.OldCacheWrite},
		{"output_under_threshold", e.OldOutputUnder},
		{"output_at_threshold", e.OldOutputAt},
		{"context_length_threshold", e.OldContextLengthT},
	}
	var found []string
	for _, c := range candidates {
		if c.val != nil {
			found = append(found, c.name)
		}
	}
	return found
}

// toDomain converts the wire entry to a domain.ModelPricing. It returns an error
// if the entry uses the old format, mixes the two cache-write forms or has an
// unparseable rate string, so the caller can emit a per-entry finding and skip
// without aborting the whole load. keys are the keys written in the entry.
func (e modelEntryYAML) toDomain(provider, modelID string, keys entryKeys) (domain.ModelPricing, error) {
	if old := e.oldKeys(); len(old) > 0 {
		return domain.ModelPricing{}, fmt.Errorf(
			"old pricing format (retired keys: %s); use input, cache_read, cache_write_5m, cache_write_1h, output and an optional long_context block",
			strings.Join(old, ", "))
	}
	own, err := keys.usesOwnDurations(provider)
	if err != nil {
		return domain.ModelPricing{}, err
	}
	standard, err := e.RateSetYAML.toDomain("", own)
	if err != nil {
		return domain.ModelPricing{}, err
	}
	p := domain.ModelPricing{Provider: domain.ProviderID(provider), Model: domain.ModelID(modelID), Standard: standard}
	if e.LongContext != nil {
		rates, err := e.LongContext.RateSetYAML.toDomain("long_context.", own)
		if err != nil {
			return domain.ModelPricing{}, err
		}
		p.HasLongContext = true
		p.LongContext = domain.LongContextPricing{Threshold: e.LongContext.Threshold, Rates: rates}
	}
	return p, nil
}

// toDomain parses the rates; errors name the wire field with the prefix. With own
// set, the set gets duration rates, leaving out durations with an empty rate.
func (r RateSetYAML) toDomain(prefix string, own bool) (domain.RateSet, error) {
	var out domain.RateSet
	fields := []struct {
		name string
		raw  string
		dst  *domain.Rate
	}{
		{"input", r.Input, &out.Input},
		{"cache_read", r.CacheRead, &out.CacheRead},
		{"cache_write_5m", r.CacheWrite5m, &out.CacheWrite5m},
		{"cache_write_1h", r.CacheWrite1h, &out.CacheWrite1h},
		{"output", r.Output, &out.Output},
	}
	for _, f := range fields {
		if own && (f.name == keyCacheWrite5m || f.name == keyCacheWrite1h) {
			continue
		}
		rate, err := domain.ParseRate(f.raw)
		if err != nil {
			return domain.RateSet{}, fmt.Errorf("%s%s: %w", prefix, f.name, err)
		}
		*f.dst = rate
	}
	if own {
		rates := make(map[domain.CacheWriteTier]domain.Rate, len(r.CacheWriteRates))
		for name, raw := range r.CacheWriteRates {
			if raw == "" {
				continue
			}
			rate, err := domain.ParseRate(raw)
			if err != nil {
				return domain.RateSet{}, fmt.Errorf("%scache_write_rates.%s: %w", prefix, name, err)
			}
			rates[domain.CacheWriteTier(name)] = rate
		}
		out.CacheWrites = domain.NewDurationRates(rates)
	}
	return out, nil
}

// fromDomain converts a domain.ModelPricing to the wire type for YAML serialisation.
// Rate values are written using Rate.String() so the round-trip through
// ParseRate is lossless in nanodollar terms.
func fromDomain(p domain.ModelPricing) modelEntryYAML {
	e := modelEntryYAML{RateSetYAML: rateSetToYAML(p.Standard)}
	if p.HasLongContext {
		e.LongContext = &longContextYAML{
			Threshold:   p.LongContext.Threshold,
			RateSetYAML: rateSetToYAML(p.LongContext.Rates),
		}
	}
	return e
}

// rateSetToYAML writes the set in its own form: duration rates for the durations
// that have one, else the 5m and 1h rates.
func rateSetToYAML(r domain.RateSet) RateSetYAML {
	out := RateSetYAML{
		Input:     r.Input.String(),
		CacheRead: r.CacheRead.String(),
		Output:    r.Output.String(),
	}
	if r.CacheWrites == nil {
		out.CacheWrite5m = r.CacheWrite5m.String()
		out.CacheWrite1h = r.CacheWrite1h.String()
		return out
	}
	out.CacheWriteRates = map[string]string{}
	for _, d := range r.CacheWrites.Durations() {
		rate, _ := r.CacheWrites.Rate(d)
		out.CacheWriteRates[string(d)] = rate.String()
	}
	return out
}
