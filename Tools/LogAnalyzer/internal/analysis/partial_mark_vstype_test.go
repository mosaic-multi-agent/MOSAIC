package analysis_test

// The finding that compares an agent's cost with the average of its type marks
// the agent's total and the type average, each on its own condition.

import (
	"testing"

	"mosaic-log-analyzer/internal/domain"
)

func pmVsType(t *testing.T, run domain.RunReport, id domain.AgentInstanceID) domain.ActorFinding {
	t.Helper()
	return afOne(t, afSession(t, run, afRef(id, "coder")), domain.ActorFindingCostVsType)
}

func pmAssertMarks(t *testing.T, name string, f domain.ActorFinding, wantCost, wantType bool) {
	t.Helper()
	if f.CostPartial != wantCost {
		t.Errorf("%s: CostPartial = %v, want %v", name, f.CostPartial, wantCost)
	}
	if f.TypeCostPartial != wantType {
		t.Errorf("%s: TypeCostPartial = %v, want %v", name, f.TypeCostPartial, wantType)
	}
}

func TestPartialMark_VsType_PartialAgentTotalIsMarked(t *testing.T) {
	run := rwPriceRun(t,
		pmDispatch("coder#1", "coder", "SUCCESS", 0, pmMixed("coder#1")),
		pmDispatch("coder#2", "coder", "SUCCESS", 20, pmFull("coder#2")),
	)

	pmAssertMarks(t, "partial agent", pmVsType(t, run, "coder#1"), true, true)
}

func TestPartialMark_VsType_CompleteAgentAgainstAPartialTypeAverageMarksOnlyTheAverage(t *testing.T) {
	run := rwPriceRun(t,
		pmDispatch("coder#1", "coder", "SUCCESS", 0, pmMixed("coder#1")),
		pmDispatch("coder#2", "coder", "SUCCESS", 20, pmFull("coder#2")),
	)

	f := pmVsType(t, run, "coder#2")

	pmAssertMarks(t, "complete agent", f, false, true)
	afMoney(t, "cost", f.Cost, pmCallNanos)
	afMoney(t, "type average", f.TypeCost, pmCallNanos)
}

// A dispatch whose requests are all unpriced is outside the average's basis but
// still makes the average partial.
func TestPartialMark_VsType_WhollyUnpricedMemberMarksTheTypeAverage(t *testing.T) {
	run := rwPriceRun(t,
		pmDispatch("coder#1", "coder", "SUCCESS", 0, pmFull("coder#1")),
		pmDispatch("coder#2", "coder", "SUCCESS", 20, pmFull("coder#2")),
		pmDispatch("coder#3", "coder", "SUCCESS", 40, []domain.InvocationUsage{pmUnpricedCall("u3")}),
	)

	f := pmVsType(t, run, "coder#1")

	pmAssertMarks(t, "complete agent", f, false, true)
	if f.TypeMembers != 2 {
		t.Errorf("basis = %d, want the 2 priced agents", f.TypeMembers)
	}
}

// Unpriced requests outside the type mark the run but not the type average.
func TestPartialMark_VsType_PartialOtherTypeAndOrchestratorDoNotMarkTheType(t *testing.T) {
	run := rwPrice(t, rwAggregate(rwRun{
		id: ctxRunID, orch: pmMixed("orch"),
		dispatches: []rwDispatch{
			pmDispatch("coder#1", "coder", "SUCCESS", 0, pmFull("coder#1")),
			pmDispatch("coder#2", "coder", "SUCCESS", 20, pmFull("coder#2")),
			pmDispatch("tester#1", "tester", "SUCCESS", 40, pmMixed("tester#1")),
		},
	}), ctxRunID)

	pmAssertMarks(t, "coder", pmVsType(t, run, "coder#1"), false, false)
	pmAssert(t, "coder group", rwTypeGroup(t, run, "coder").Figures.Totals.Money, true, 2*pmCallNanos)
	pmAssert(t, "run", run.Totals.Money, false, 4*pmCallNanos)
}

func TestPartialMark_VsType_MemberWithoutUsageMarksNothing(t *testing.T) {
	run := rwPriceRun(t,
		pmDispatch("coder#1", "coder", "SUCCESS", 0, pmFull("coder#1")),
		pmDispatch("coder#2", "coder", "SUCCESS", 20, pmFull("coder#2")),
		pmDispatch("coder#3", "coder", "SUCCESS", 40, nil),
	)

	pmAssertMarks(t, "complete agent", pmVsType(t, run, "coder#1"), false, false)
}
