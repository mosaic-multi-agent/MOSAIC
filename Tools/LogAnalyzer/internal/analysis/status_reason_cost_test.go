package analysis_test

import (
	"reflect"
	"testing"

	"mosaic-log-analyzer/internal/domain"
)

func TestStatusReasonCost_FullCostUnderEachReasonAndOnceInASharedLevel(t *testing.T) {
	f := srFigures(t,
		srCoded("w#1", "writer", "BLOCKED", 100, "tests.false_green", "tests.missing_case", "plan.unclear"),
		srCoded("w#2", "writer", "BLOCKED", 10, "tests.false_green"),
	)

	rwAssertGroup(t, "tests", srLevel(t, f, "tests").Returns, 2, 110*3000)
	rwAssertGroup(t, "tests.false_green", srLevel(t, f, "tests.false_green").Returns, 2, 110*3000)
	rwAssertGroup(t, "tests.missing_case", srLevel(t, f, "tests.missing_case").Returns, 1, 100*3000)
	rwAssertGroup(t, "plan", srLevel(t, f, "plan").Returns, 1, 100*3000)
	rwAssertGroup(t, "plan.unclear", srLevel(t, f, "plan.unclear").Returns, 1, 100*3000)
}

// srPartialReturns mix a priced return, an unpriced model, an assumed cache
// tier and a return without token usage, all under "a".
func srPartialReturns() []srDispatch {
	return []srDispatch{
		srCoded("w#1", "writer", "BLOCKED", 100, "a.x", "a.y"),
		srUsing(srCoded("w#2", "writer", "BLOCKED", 0, "a.x"),
			srCall("rec-2", "", rwUnpricedModel, 10)),
		srUsing(srCoded("w#3", "writer", "BLOCKED", 0, "a.y"), ctxCall("rec-3", 0, 5, 0, 7, 1)),
		srUsing(srCoded("w#4", "writer", "BLOCKED", 0, "a.y"), srNoUsage(ctxModel)),
	}
}

func TestStatusReasonCost_LevelFiguresEqualTheGroupFiguresOfItsReturns(t *testing.T) {
	want := srPrice(t, srPartialReturns()...).Overview.Subagents
	others := append(srPartialReturns(), srCoded("o#1", "writer", "BLOCKED", 5000, "b.other"))

	level := srLevel(t, srFigures(t, others...), "a")

	if !reflect.DeepEqual(level.Returns, want) {
		t.Errorf("figures of a = %+v, want %+v", level.Returns, want)
	}
}

func TestStatusReasonCost_PartialCostsStayMarked(t *testing.T) {
	f := srFigures(t, srPartialReturns()...)

	x := srLevel(t, f, "a.x").Returns
	if x.Totals.Money.Complete {
		t.Error("a.x: cost is marked complete although a model is unpriced")
	}
	wantUnpriced := []domain.PricingKey{{Model: rwUnpricedModel}}
	if !reflect.DeepEqual(x.UnpricedModels, wantUnpriced) {
		t.Errorf("a.x: unpriced models = %v, want %v", x.UnpricedModels, wantUnpriced)
	}

	y := srLevel(t, f, "a.y").Returns
	if y.MissingUsage != 1 {
		t.Errorf("a.y: missing usage = %d, want 1", y.MissingUsage)
	}
	if y.Totals.AssumedTierCacheWrite != 7 {
		t.Errorf("a.y: assumed tier cache write = %d, want 7", y.Totals.AssumedTierCacheWrite)
	}
}

func TestStatusReasonCost_PartialCostsOfReturnsWithoutCodeStayMarked(t *testing.T) {
	f := srFigures(t,
		srCoded("w#1", "writer", "SUCCESS", 100),
		srUsing(srCoded("w#2", "writer", "SUCCESS", 0), srCall("rec-2", "", rwUnpricedModel, 10)),
		srUsing(srCoded("w#3", "writer", "SUCCESS", 0), srNoUsage(ctxModel)),
	)

	got := f.WithoutCode.Figures
	if got.Invocations != 3 || got.MissingUsage != 1 {
		t.Errorf("returns = %d, missing usage = %d, want 3 and 1", got.Invocations, got.MissingUsage)
	}
	if got.Totals.Money.Complete {
		t.Error("cost is marked complete although a model is unpriced")
	}
	wantUnpriced := []domain.PricingKey{{Model: rwUnpricedModel}}
	if !reflect.DeepEqual(got.UnpricedModels, wantUnpriced) {
		t.Errorf("unpriced models = %v, want %v", got.UnpricedModels, wantUnpriced)
	}
}
