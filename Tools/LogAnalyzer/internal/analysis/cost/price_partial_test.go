package cost_test

// Tests that summing request costs keeps the partial mark of figures that are
// already partial but have a known amount in every category.

import (
	"testing"

	"mosaic-log-analyzer/internal/analysis/cost"
	"mosaic-log-analyzer/internal/domain"
)

// knownCost is a request cost with a known amount in every category.
func knownCost(amount domain.Money, complete bool) cost.InvocationCost {
	k := domain.KnownMoney(amount)
	return cost.InvocationCost{
		Priced: true,
		Money: domain.CategoryMoney{
			Input: k, CacheRead: k, CacheCreation: k, Output: k,
			Total: domain.KnownMoney(4 * amount), Complete: complete,
		},
	}
}

func assertSumPartial(t *testing.T, got domain.CategoryMoney, wantTotal domain.Money) {
	t.Helper()
	if got.Complete {
		t.Errorf("sum is marked complete, want partial: %+v", got)
	}
	if got.Total != domain.KnownMoney(wantTotal) {
		t.Errorf("total = %+v, want known %d", got.Total, wantTotal)
	}
}

func TestSumCosts_PartialInputWithKnownAmounts_StaysPartial(t *testing.T) {
	sum := cost.SumCosts(knownCost(100, false), knownCost(10, true))

	assertSumPartial(t, sum, 440)
}

func TestSumCosts_OnlyPartialInputsWithKnownAmounts_StaysPartial(t *testing.T) {
	sum := cost.SumCosts(knownCost(100, false), knownCost(10, false))

	assertSumPartial(t, sum, 440)
}

func TestSumCosts_CompleteInputs_StayComplete(t *testing.T) {
	sum := cost.SumCosts(knownCost(100, true), knownCost(10, true))

	if !sum.Complete || sum.Total != domain.KnownMoney(440) {
		t.Errorf("sum = %+v, want complete with total 440", sum)
	}
}
