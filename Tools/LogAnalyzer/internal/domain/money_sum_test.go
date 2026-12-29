package domain_test

// Tests for SumCategoryMoney: a sum is complete only when every input is
// complete and no summed amount is unpriced.

import (
	"testing"

	"mosaic-log-analyzer/internal/domain"
)

func msMoney(input, cacheRead, cacheCreation, output domain.Money, complete bool) domain.CategoryMoney {
	return domain.CategoryMoney{
		Input:         domain.KnownMoney(input),
		CacheRead:     domain.KnownMoney(cacheRead),
		CacheCreation: domain.KnownMoney(cacheCreation),
		Output:        domain.KnownMoney(output),
		Total:         domain.KnownMoney(input + cacheRead + cacheCreation + output),
		Complete:      complete,
	}
}

func msNoData(complete bool) domain.CategoryMoney {
	none := domain.NoMoneyData()
	return domain.CategoryMoney{
		Input: none, CacheRead: none, CacheCreation: none, Output: none, Total: none,
		Complete: complete,
	}
}

func msAssertSum(t *testing.T, got, want domain.CategoryMoney) {
	t.Helper()
	if got != want {
		t.Errorf("sum = %+v, want %+v", got, want)
	}
}

func TestSumCategoryMoney_PartialInputWithAllAmountsKnown_MakesTheSumPartial(t *testing.T) {
	got := domain.SumCategoryMoney(msMoney(1, 2, 3, 4, false), msMoney(10, 20, 30, 40, true))

	msAssertSum(t, got, msMoney(11, 22, 33, 44, false))
}

func TestSumCategoryMoney_SinglePartialInput_StaysPartial(t *testing.T) {
	got := domain.SumCategoryMoney(msMoney(1, 2, 3, 4, false))

	msAssertSum(t, got, msMoney(1, 2, 3, 4, false))
}

func TestSumCategoryMoney_SeveralPartialInputs_StayPartialWithSummedAmounts(t *testing.T) {
	got := domain.SumCategoryMoney(msMoney(1, 2, 3, 4, false), msMoney(10, 20, 30, 40, false))

	msAssertSum(t, got, msMoney(11, 22, 33, 44, false))
}

func TestSumCategoryMoney_PartialInputWithoutAnyAmount_MakesTheSumPartial(t *testing.T) {
	got := domain.SumCategoryMoney(msNoData(false), msMoney(1, 2, 3, 4, true))

	msAssertSum(t, got, msMoney(1, 2, 3, 4, false))
}

func TestSumCategoryMoney_AllComplete_IsComplete(t *testing.T) {
	got := domain.SumCategoryMoney(msMoney(1, 2, 3, 4, true), msNoData(true), msMoney(10, 20, 30, 40, true))

	msAssertSum(t, got, msMoney(11, 22, 33, 44, true))
}

func TestSumCategoryMoney_UnpricedAmount_MakesTheSumPartialAndKeepsTheKnownPart(t *testing.T) {
	unpriced := domain.UnpricedMoney()
	in := domain.CategoryMoney{
		Input: unpriced, CacheRead: unpriced, CacheCreation: unpriced, Output: unpriced, Total: unpriced,
		// Flagged complete, so only the unpriced amounts can make the sum partial.
		Complete: true,
	}

	got := domain.SumCategoryMoney(in, msMoney(1, 2, 3, 4, true))

	msAssertSum(t, got, msMoney(1, 2, 3, 4, false))
}

func TestSumCategoryMoney_NoInputs_IsCompleteWithoutAmounts(t *testing.T) {
	got := domain.SumCategoryMoney()

	msAssertSum(t, got, msNoData(true))
}
