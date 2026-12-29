package domain

import (
	"sort"
	"strconv"
	"strings"
)

// CacheWriteTier is a cache-write retention tier of the log format, named by the
// <tier> of its cache_creation_<tier>_tokens field.
type CacheWriteTier string

const (
	CacheWriteTier5m CacheWriteTier = "5m"
	CacheWriteTier1h CacheWriteTier = "1h"
	// DefaultCacheWriteTier prices cache writes that carry no reported split when
	// no tier is configured for the harness.
	DefaultCacheWriteTier = CacheWriteTier5m
)

// cacheWriteTiers is the one list of tiers the log format defines
// (cache_creation_<tier>_tokens); adding a tier here allows it in the setting.
var cacheWriteTiers = []CacheWriteTier{CacheWriteTier5m, CacheWriteTier1h}

// CacheWriteTiers returns the tiers the log format defines, in order.
func CacheWriteTiers() []CacheWriteTier {
	return append([]CacheWriteTier(nil), cacheWriteTiers...)
}

// ParseCacheWriteTier returns the tier named s; ok is false for any s that is
// not one of CacheWriteTiers().
func ParseCacheWriteTier(s string) (CacheWriteTier, bool) {
	for _, t := range cacheWriteTiers {
		if string(t) == s {
			return t, true
		}
	}
	return "", false
}

// ParseCacheWriteDuration returns the duration named s; ok is false unless s is
// a positive whole number of 1 to 6 digits without leading zeros, followed by
// s, m, h or d.
func ParseCacheWriteDuration(s string) (CacheWriteTier, bool) {
	if _, ok := durationSeconds(s); !ok {
		return "", false
	}
	return CacheWriteTier(s), true
}

// maxDurationDigits bounds the number part of a duration name.
const maxDurationDigits = 6

// durationUnitSeconds is the length of each unit a duration name can end in.
var durationUnitSeconds = map[byte]int64{'s': 1, 'm': 60, 'h': 60 * 60, 'd': 24 * 60 * 60}

// durationSeconds returns the length of the duration named s; ok is false when s
// is not a duration name.
func durationSeconds(s string) (int64, bool) {
	if len(s) < 2 || len(s) > maxDurationDigits+1 {
		return 0, false
	}
	unit, known := durationUnitSeconds[s[len(s)-1]]
	number := s[:len(s)-1]
	if !known || number[0] == '0' || strings.Trim(number, "0123456789") != "" {
		return 0, false
	}
	n, err := strconv.ParseInt(number, 10, 64)
	if err != nil {
		return 0, false
	}
	return n * unit, true
}

// AssumedTierLabel names the tiers behind assumed cache-write tokens, in the
// order given: "assumed 1h tier", "assumed 5m/1h tiers". No tiers names the
// default tier.
func AssumedTierLabel(tiers []CacheWriteTier) string {
	if len(tiers) == 0 {
		tiers = []CacheWriteTier{DefaultCacheWriteTier}
	}
	names := make([]string, len(tiers))
	for i, t := range tiers {
		names[i] = string(t)
	}
	noun := "tier"
	if len(tiers) > 1 {
		noun = "tiers"
	}
	return "assumed " + strings.Join(names, "/") + " " + noun
}

// MergeCacheWriteTiers returns the distinct durations across lists, shortest
// first and by name for equal lengths; names that are not durations come last,
// by name. It is nil when there are none.
func MergeCacheWriteTiers(lists ...[]CacheWriteTier) []CacheWriteTier {
	present := map[CacheWriteTier]bool{}
	for _, l := range lists {
		for _, t := range l {
			present[t] = true
		}
	}
	var out []CacheWriteTier
	for t := range present {
		out = append(out, t)
	}
	sort.Slice(out, func(i, j int) bool { return shorterTier(out[i], out[j]) })
	return out
}

// shorterTier is the order of MergeCacheWriteTiers.
func shorterTier(a, b CacheWriteTier) bool {
	as, aok := durationSeconds(string(a))
	bs, bok := durationSeconds(string(b))
	if aok != bok {
		return aok
	}
	if as != bs {
		return as < bs
	}
	return a < b
}
