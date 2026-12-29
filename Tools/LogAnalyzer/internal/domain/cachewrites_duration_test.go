package domain_test

// Cache-write duration names, their ordering, and the findings about them.

import (
	"reflect"
	"strings"
	"testing"

	"mosaic-log-analyzer/internal/domain"
)

func TestParseCacheWriteDuration_WellFormedNamesParseToThemselves(t *testing.T) {
	for _, s := range []string{"5m", "1h", "30m", "12h", "7d", "45s", "999999d"} {
		t.Run(s, func(t *testing.T) {
			got, ok := domain.ParseCacheWriteDuration(s)

			if !ok || got != domain.CacheWriteTier(s) {
				t.Errorf("ParseCacheWriteDuration(%q) = %q, %v; want %q, true", s, got, ok, s)
			}
		})
	}
}

func TestParseCacheWriteDuration_OtherTextIsRejected(t *testing.T) {
	for _, s := range []string{
		"", "0m", "05m", "1234567m", "30", "m", "30x", "30M", " 30m", "30m ", "1.5h", "-1h", "+1h", "1h30m",
	} {
		t.Run("["+s+"]", func(t *testing.T) {
			if got, ok := domain.ParseCacheWriteDuration(s); ok {
				t.Errorf("ParseCacheWriteDuration(%q) = %q, true; want rejected", s, got)
			}
		})
	}
}

func TestMergeCacheWriteTiers_OrdersByLengthThenName(t *testing.T) {
	cases := []struct {
		name  string
		lists [][]domain.CacheWriteTier
		want  []domain.CacheWriteTier
	}{
		{"log tiers and provider durations",
			[][]domain.CacheWriteTier{{"12h", "5m"}, {"1h", "30m"}},
			[]domain.CacheWriteTier{"5m", "30m", "1h", "12h"}},
		{"all units",
			[][]domain.CacheWriteTier{{"7d", "90s", "2m"}},
			[]domain.CacheWriteTier{"90s", "2m", "7d"}},
		{"equal lengths by name",
			[][]domain.CacheWriteTier{{"60m", "24h"}, {"1h", "1d"}},
			[]domain.CacheWriteTier{"1h", "60m", "1d", "24h"}},
		{"duplicates once",
			[][]domain.CacheWriteTier{{"30m", "30m"}, {"30m"}},
			[]domain.CacheWriteTier{"30m"}},
		{"invalid names are kept, last, by name",
			[][]domain.CacheWriteTier{{"zz", "7d"}, {"aa"}},
			[]domain.CacheWriteTier{"7d", "aa", "zz"}},
		{"nothing", [][]domain.CacheWriteTier{{}, nil}, nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := domain.MergeCacheWriteTiers(tc.lists...)

			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("MergeCacheWriteTiers = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestCacheWriteFindingKinds_UseTheSpecifiedNames(t *testing.T) {
	want := map[domain.FindingKind]string{
		domain.FindingAssumedDurationMissing: "assumed_cache_write_duration_missing",
		domain.FindingOldFormCacheWritePrice: "old_form_cache_write_price",
		domain.FindingUndeclaredDuration:     "undeclared_cache_write_duration",
	}

	for kind, name := range want {
		if string(kind) != name {
			t.Errorf("kind = %q, want %q", kind, name)
		}
	}
}

func TestCacheWriteFindingKinds_DoNotMakeAReportIncomplete(t *testing.T) {
	for _, k := range []domain.FindingKind{
		domain.FindingAssumedDurationMissing,
		domain.FindingOldFormCacheWritePrice,
		domain.FindingUndeclaredDuration,
	} {
		q := domain.QualitySummary{Findings: []domain.Finding{{Kind: k, Severity: domain.SeverityWarning}}}

		if q.Incomplete() {
			t.Errorf("finding %q must not count as data loss", k)
		}
	}
}

func TestExplanation_OldFormPriceSaysCostsAreUnchanged(t *testing.T) {
	got := domain.FindingOldFormCacheWritePrice.Explanation()

	if !strings.Contains(got, "unchanged") {
		t.Errorf("Explanation() = %q, want it to say that costs and labels are unchanged", got)
	}
}
