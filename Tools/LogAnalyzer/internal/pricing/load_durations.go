package pricing

// Reading one file's provider cache-write settings and the form of its entries.

import (
	"fmt"
	"sort"
	"strings"

	"github.com/goccy/go-yaml"

	"mosaic-log-analyzer/internal/domain"
)

const (
	keyCacheWrite5m    = "cache_write_5m"
	keyCacheWrite1h    = "cache_write_1h"
	keyCacheWriteRates = "cache_write_rates"
	keyLongContext     = "long_context"
)

// statedCacheWrites is what one file states about a provider's cache writes.
type statedCacheWrites struct {
	durations []domain.CacheWriteTier // valid, distinct, in stated order
	assumed   domain.CacheWriteTier   // "" = not stated
}

// statedCacheWrites reads the section's settings; each invalid duration name
// gives a finding and is skipped.
func (p providerYAML) statedCacheWrites(provider string) (statedCacheWrites, []domain.Finding) {
	out := statedCacheWrites{assumed: domain.CacheWriteTier(p.AssumedDuration)}
	var findings []domain.Finding
	seen := map[domain.CacheWriteTier]bool{}
	for _, name := range p.CacheWriteDurations {
		d, ok := domain.ParseCacheWriteDuration(name)
		if !ok {
			findings = append(findings, domain.Finding{
				Kind:     domain.FindingInvalidPricingEntry,
				Severity: domain.SeverityWarning,
				Detail:   fmt.Sprintf("invalid cache-write duration %q of provider %s; it is skipped", name, provider),
			})
			continue
		}
		if !seen[d] {
			seen[d] = true
			out.durations = append(out.durations, d)
		}
	}
	return out, findings
}

// fileKeys holds the keys written in each entry of a file. The form of an entry
// is decided by the presence of keys, which the typed wire form cannot tell from
// an empty value.
type fileKeys struct {
	Models    map[string]map[string]any `yaml:"models"`
	Providers map[string]struct {
		Models map[string]map[string]any `yaml:"models"`
	} `yaml:"providers"`
}

func writtenKeys(data []byte) (fileKeys, error) {
	var keys fileKeys
	err := yaml.Unmarshal(data, &keys)
	return keys, err
}

// entry returns the keys of one entry; provider "" is the top-level section.
func (k fileKeys) entry(provider, model string) entryKeys {
	written := k.Models[model]
	if provider != "" {
		written = k.Providers[provider].Models[model]
	}
	long, _ := written[keyLongContext].(map[string]any)
	return entryKeys{standard: written, longContext: long}
}

// entryKeys are the keys written in an entry's two rate sets.
type entryKeys struct {
	standard    map[string]any
	longContext map[string]any
}

func (k entryKeys) has(key string) bool {
	_, standard := k.standard[key]
	_, long := k.longContext[key]
	return standard || long
}

// usesOwnDurations reports whether the entry is written in the own-durations
// form; it fails when that form is not allowed or is mixed with the old one.
func (k entryKeys) usesOwnDurations(provider string) (bool, error) {
	if !k.has(keyCacheWriteRates) {
		return false, nil
	}
	var old []string
	for _, key := range []string{keyCacheWrite5m, keyCacheWrite1h} {
		if k.has(key) {
			old = append(old, key)
		}
	}
	if len(old) > 0 {
		return false, fmt.Errorf("both %s and %s are given; use only one of the two forms",
			keyCacheWriteRates, strings.Join(old, ", "))
	}
	if provider == "" {
		return false, fmt.Errorf("%s is only allowed in a provider section", keyCacheWriteRates)
	}
	return true, nil
}

// sortedKeys returns the map's keys in order, so findings are deterministic.
func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}
