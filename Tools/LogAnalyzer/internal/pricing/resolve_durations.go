package pricing

// Merging provider cache-write settings across the two levels and checking the
// entries in use against them.

import (
	"fmt"
	"slices"
	"sort"
	"strings"

	"mosaic-log-analyzer/internal/domain"
)

// mergedCacheWrites is one provider's settings after merging, with the file each
// value comes from. assumed is as stated and may not be one of durations.
type mergedCacheWrites struct {
	statedCacheWrites
	durationsPath string
	assumedPath   string
}

// providerFinding is a finding on the merged result with its sort position;
// model is "" for a finding about the provider as a whole.
type providerFinding struct {
	provider domain.ProviderID
	model    domain.ModelID
	finding  domain.Finding
}

// resolveCacheWrites returns the entries in use (the last one per key wins,
// without rates for undeclared durations), the settings of each provider that has
// durations, and the findings in order of provider, then model.
func resolveCacheWrites(entries []domain.ModelPricing, global, project loadedFile, globalPath, projectPath string) (
	[]domain.ModelPricing, []domain.ProviderCacheWrites, []domain.Finding) {
	settings := mergeCacheWrites(global, project, globalPath, projectPath)
	writes, found := checkProviders(settings)

	byKey := make(map[domain.PricingKey]domain.ModelPricing, len(entries))
	for _, e := range entries {
		byKey[domain.PricingKey{Provider: e.Provider, Model: e.Model}] = e
	}
	inUse := make([]domain.ModelPricing, 0, len(byKey))
	for _, e := range byKey {
		path := projectPath
		if e.Source == domain.LevelGlobal {
			path = globalPath
		}
		checked, entryFindings := checkEntry(e, settings[e.Provider].durations, path)
		inUse = append(inUse, checked)
		found = append(found, entryFindings...)
	}

	sort.Slice(found, func(i, j int) bool {
		a, b := found[i], found[j]
		if a.provider != b.provider {
			return a.provider < b.provider
		}
		return a.model < b.model
	})
	findings := make([]domain.Finding, len(found))
	for i, f := range found {
		findings[i] = f.finding
	}
	return inUse, writes, findings
}

// mergeCacheWrites takes each value from the project file when it states one,
// else from the global file, the two values independently of each other.
func mergeCacheWrites(global, project loadedFile, globalPath, projectPath string) map[domain.ProviderID]mergedCacheWrites {
	out := map[domain.ProviderID]mergedCacheWrites{}
	apply := func(file loadedFile, path string) {
		for provider, stated := range file.cacheWrites {
			m := out[provider]
			if len(stated.durations) > 0 {
				m.durations, m.durationsPath = stated.durations, path
			}
			if stated.assumed != "" {
				m.assumed, m.assumedPath = stated.assumed, path
			}
			out[provider] = m
		}
	}
	apply(global, globalPath)
	apply(project, projectPath)
	return out
}

// checkProviders returns the settings of the providers with durations, with an
// assumed duration only when it is one of them.
func checkProviders(settings map[domain.ProviderID]mergedCacheWrites) ([]domain.ProviderCacheWrites, []providerFinding) {
	var writes []domain.ProviderCacheWrites
	var findings []providerFinding
	report := func(provider domain.ProviderID, path, detail string) {
		findings = append(findings, providerFinding{provider: provider,
			finding: warning(domain.FindingAssumedDurationMissing, path, detail)})
	}
	for provider, m := range settings {
		applies := slices.Contains(m.durations, m.assumed)
		switch {
		case m.assumed == "" && len(m.durations) > 0:
			report(provider, m.durationsPath, fmt.Sprintf(
				"provider %s states cache-write durations (%s) but no assumed_cache_write_duration",
				provider, joinDurations(m.durations)))
		case m.assumed != "" && len(m.durations) == 0:
			report(provider, m.assumedPath, fmt.Sprintf(
				"provider %s states assumed_cache_write_duration %q but no cache-write durations; it is not applied",
				provider, m.assumed))
		case m.assumed != "" && !applies:
			report(provider, m.assumedPath, fmt.Sprintf(
				"provider %s: assumed_cache_write_duration %q is not one of its durations (%s); it is not applied",
				provider, m.assumed, joinDurations(m.durations)))
		}
		if len(m.durations) == 0 {
			continue
		}
		w := domain.ProviderCacheWrites{Provider: provider, Durations: m.durations}
		if applies {
			w.Assumed = m.assumed
		}
		writes = append(writes, w)
	}
	return writes, findings
}

// checkEntry checks an entry in use against its provider's durations.
func checkEntry(e domain.ModelPricing, durations []domain.CacheWriteTier, path string) (domain.ModelPricing, []providerFinding) {
	if e.Provider == "" {
		return e, nil
	}
	label := entryLabel(string(e.Provider), string(e.Model))
	report := func(kind domain.FindingKind, detail string) []providerFinding {
		return []providerFinding{{provider: e.Provider, model: e.Model, finding: warning(kind, path, detail)}}
	}
	if !e.UsesOwnDurations() {
		if len(durations) == 0 {
			return e, nil
		}
		return e, report(domain.FindingOldFormCacheWritePrice, fmt.Sprintf(
			"%s uses cache_write_5m and cache_write_1h but provider %s has durations %s; rewrite it with %s",
			label, e.Provider, joinDurations(durations), keyCacheWriteRates))
	}

	var undeclared []domain.CacheWriteTier
	declaredOnly := func(set domain.RateSet) domain.RateSet {
		rates := map[domain.CacheWriteTier]domain.Rate{}
		for _, d := range set.CacheWrites.Durations() {
			if slices.Contains(durations, d) {
				rates[d], _ = set.CacheWrites.Rate(d)
			} else {
				undeclared = append(undeclared, d)
			}
		}
		set.CacheWrites = domain.NewDurationRates(rates)
		return set
	}
	e.Standard = declaredOnly(e.Standard)
	if e.HasLongContext {
		e.LongContext.Rates = declaredOnly(e.LongContext.Rates)
	}
	if len(undeclared) == 0 {
		return e, nil
	}
	return e, report(domain.FindingUndeclaredDuration, fmt.Sprintf(
		"%s has rates for durations provider %s does not state: %s; they are ignored",
		label, e.Provider, joinDurations(domain.MergeCacheWriteTiers(undeclared))))
}

func warning(kind domain.FindingKind, path, detail string) domain.Finding {
	return domain.Finding{Kind: kind, Severity: domain.SeverityWarning, Path: path, Detail: detail}
}

func joinDurations(durations []domain.CacheWriteTier) string {
	names := make([]string, len(durations))
	for i, d := range durations {
		names[i] = string(d)
	}
	return strings.Join(names, ", ")
}
