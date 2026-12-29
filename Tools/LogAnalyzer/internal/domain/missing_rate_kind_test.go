package domain_test

// The finding kind for a cache write whose duration has no rate.

import (
	"slices"
	"testing"

	"mosaic-log-analyzer/internal/domain"
)

func TestMissingCacheWriteRateKind_HasAnExplanationAndIsListed(t *testing.T) {
	kind := domain.FindingMissingCacheWriteRate

	if got := kind.Explanation(); got == string(kind) {
		t.Errorf("Explanation() = %q, want a plain-language text", got)
	}
	if !slices.Contains(domain.KnownFindingKinds(), kind) {
		t.Errorf("KnownFindingKinds() does not list %q", kind)
	}
}

func TestMissingCacheWriteRateKind_IsNotADataLossKind(t *testing.T) {
	summary := domain.NewQualitySummary([]domain.Finding{{
		Kind: domain.FindingMissingCacheWriteRate, Severity: domain.SeverityWarning,
	}})

	if summary.Incomplete() {
		t.Error("a missing rate must not mark the underlying data as partial")
	}
}
