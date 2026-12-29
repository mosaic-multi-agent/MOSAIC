package analysis_test

// The partial mark of the figures built from single calls: the cost of a call,
// the sums over compaction calls, the cost of a harness compaction and the
// Session findings built from them. The entry has a 1h write rate only, so a
// call writing at 5m and 1h is partly priced and its known amount is the 1h part.

import (
	"testing"

	"mosaic-log-analyzer/internal/domain"
)

const (
	// Input 10 tokens at 3000 and output 10 tokens at 15000 nanodollars.
	pcBaseNanos = 10*3000 + 10*15000
	// pcPartlyNanos is the known cost of pcPartly: its 60,000 1h tokens and base.
	pcPartlyNanos = 60_000*6000 + pcBaseNanos
)

// pcPriced writes the given tokens at 1h; pcPartly writes 40,000 at 5m, which
// has no rate, and 60,000 at 1h.
func pcPriced(id string, sec int, write int64) domain.InvocationUsage {
	return pdSplitCall(id, sec, 0, write)
}

func pcPartly(id string, sec int) domain.InvocationUsage {
	return pdSplitCall(id, sec, 40_000, 60_000)
}

func pcCompaction(u domain.InvocationUsage) domain.InvocationUsage {
	return ctxKinded(u, domain.CallCompaction, "summarizeConversationHistory")
}

// pcDropSpec is a large context, the given compaction calls, a drop to 40,000
// tokens (a harness compaction) and then the unapplied compaction calls.
func pcDropSpec(applied []domain.InvocationUsage, unapplied ...domain.InvocationUsage) ctxRunSpec {
	calls := []domain.InvocationUsage{pcPriced("m1", 0, 200_000)}
	calls = append(calls, applied...)
	calls = append(calls, pcPriced("m2", 100, 40_000))
	calls = append(calls, unapplied...)
	return ctxRunSpec{orchUsage: calls}
}

func pcApplied(u ...domain.InvocationUsage) []domain.InvocationUsage {
	for i := range u {
		u[i] = pcCompaction(u[i])
	}
	return u
}

func TestCallCost_IsMarkedWhenTheCallIsNotFullyPriced(t *testing.T) {
	run := pdOneHourPrice(t, ctxRunSpec{orchUsage: []domain.InvocationUsage{
		pcPriced("o1", 0, 1000), pcPartly("o2", 10), ccUnpriced(pcPriced("o3", 20, 1000)),
	}})

	calls := run.Context.Orchestrator.Calls
	if len(calls) != 3 {
		t.Fatalf("calls = %d, want 3", len(calls))
	}
	for i, want := range []bool{false, true, true} {
		if calls[i].CostPartial != want {
			t.Errorf("call %d CostPartial = %v, want %v", i, calls[i].CostPartial, want)
		}
	}
	assertMoneyKnown(t, "partly priced call cost", calls[1].Cost, pcPartlyNanos)
	assertMoneyState(t, "unpriced call cost", calls[2].Cost, domain.MoneyUnpriced)
}

func TestCompactionSums_AreMarkedByTheCallsTheyHold(t *testing.T) {
	priced := func(id string, sec int) domain.InvocationUsage { return pcPriced(id, sec, 1000) }
	unpriced := func(id string, sec int) domain.InvocationUsage { return ccUnpriced(pcPriced(id, sec, 1000)) }
	for _, c := range []struct {
		name                     string
		applied                  []domain.InvocationUsage
		unapplied                domain.InvocationUsage
		mark, total, unappliedOK bool // true = partial
	}{
		{"all priced", pcApplied(priced("c1", 30), priced("c2", 40)), priced("c3", 110), false, false, false},
		{"partly priced applied call", pcApplied(priced("c1", 30), pcPartly("c2", 40)), priced("c3", 110), true, true, false},
		{"unpriced model applied call", pcApplied(priced("c1", 30), unpriced("c2", 40)), priced("c3", 110), true, true, false},
		{"partly priced unapplied call", pcApplied(priced("c1", 30), priced("c2", 40)), pcPartly("c3", 110), false, true, true},
		{"unpriced model unapplied call", pcApplied(priced("c1", 30), priced("c2", 40)), unpriced("c3", 110), false, true, true},
	} {
		t.Run(c.name, func(t *testing.T) {
			run := pdOneHourPrice(t, pcDropSpec(c.applied, pcCompaction(c.unapplied)))

			orch := run.Context.Orchestrator
			mark := hcRequireOneDrop(t, orch)
			if !mark.Harness || mark.CallCount != 2 {
				t.Fatalf("drop = %+v, want a harness compaction of 2 calls", mark)
			}
			if mark.CallCostPartial != c.mark {
				t.Errorf("CallCostPartial = %v, want %v", mark.CallCostPartial, c.mark)
			}
			got := orch.CompactionCalls
			if got.CostPartial != c.total {
				t.Errorf("CostPartial = %v, want %v", got.CostPartial, c.total)
			}
			if got.UnappliedCostPartial != c.unappliedOK {
				t.Errorf("UnappliedCostPartial = %v, want %v", got.UnappliedCostPartial, c.unappliedOK)
			}
		})
	}
}

func TestCompactionMarks_OnlyTheCompactionHoldingThePartialCallIsMarked(t *testing.T) {
	calls := []domain.InvocationUsage{
		pcPriced("m1", 0, 200_000), pcCompaction(pcPartly("c1", 30)), pcPriced("m2", 100, 40_000),
		pcPriced("m3", 200, 200_000), pcCompaction(pcPriced("c2", 230, 1000)), pcPriced("m4", 300, 40_000),
	}

	run := pdOneHourPrice(t, ctxRunSpec{orchUsage: calls})

	marks := detDetected(run.Context.Orchestrator)
	if len(marks) != 2 {
		t.Fatalf("detected marks = %d, want 2", len(marks))
	}
	for i, want := range []bool{true, false} {
		if !marks[i].Harness || marks[i].CallCount != 1 {
			t.Fatalf("drop %d = %+v, want a harness compaction of 1 call", i, marks[i])
		}
		if marks[i].CallCostPartial != want {
			t.Errorf("drop %d CallCostPartial = %v, want %v", i, marks[i].CallCostPartial, want)
		}
	}
}

func TestCompactionSums_WithAnUnpricedCallKeepThePricedAmount(t *testing.T) {
	run := pdOneHourPrice(t, pcDropSpec(pcApplied(pcPriced("c1", 30, 1000), ccUnpriced(pcPriced("c2", 40, 1000)))))

	orch := run.Context.Orchestrator

	want := int64(1000*6000 + pcBaseNanos)
	assertMoneyKnown(t, "compaction cost", orch.CompactionCalls.Cost, want)
	assertMoneyKnown(t, "harness compaction cost", hcRequireOneDrop(t, orch).CallCost, want)
}

func pcFindings(t *testing.T, usage ...domain.InvocationUsage) domain.ActorSession {
	t.Helper()
	run := pdOneHourPrice(t, ctxRunSpec{orchUsage: usage})
	return afSession(t, run, domain.Orchestrator())
}

func TestFindings_CostliestCallsAreMarkedPerCallAndRankedByKnownAmounts(t *testing.T) {
	session := pcFindings(t, pcPriced("o1", 0, 1000), pcPartly("o2", 10), pcPriced("o3", 20, 2000))

	got := afKind(session, domain.ActorFindingCostliestCall)

	if len(got) != 3 {
		t.Fatalf("costliest calls = %d, want 3", len(got))
	}
	for i, want := range []struct {
		call    int
		partial bool
	}{{1, true}, {2, false}, {0, false}} {
		if got[i].Call != want.call || got[i].CostPartial != want.partial {
			t.Errorf("finding %d: call %d partial %v, want call %d partial %v",
				i, got[i].Call, got[i].CostPartial, want.call, want.partial)
		}
	}
}

func TestFindings_CompactionCostFollowsTheCompactionCallSum(t *testing.T) {
	for _, c := range []struct {
		name    string
		call    domain.InvocationUsage
		partial bool
	}{
		{"priced", pcPriced("c1", 10, 1000), false},
		{"partly priced", pcPartly("c1", 10), true},
		{"unpriced model", ccUnpriced(pcPriced("c1", 10, 1000)), true},
	} {
		t.Run(c.name, func(t *testing.T) {
			session := pcFindings(t, pcPriced("o1", 0, 1000), pcCompaction(c.call))

			got := afOne(t, session, domain.ActorFindingCompactions)

			if got.CostPartial != c.partial {
				t.Errorf("CostPartial = %v, want %v", got.CostPartial, c.partial)
			}
		})
	}
}

func TestFindings_ARewriteByAModelWithoutAPriceMarksItAndTheFinding(t *testing.T) {
	run := pdOneHourPrice(t, ctxRunSpec{orchUsage: []domain.InvocationUsage{
		pcPriced("o1", 0, 100_000), pcPriced("o2", 600, 100_000), ccUnpriced(pcPriced("o3", 1200, 100_000)),
	}})

	orch := run.Context.Orchestrator
	crRequireRewrites(t, orch, 2)
	got := afOne(t, afSession(t, run, domain.Orchestrator()), domain.ActorFindingRewrites)

	if orch.Rewrites[0].CostPartial || !orch.Rewrites[1].CostPartial {
		t.Errorf("rewrite CostPartial = %v, %v, want false, true",
			orch.Rewrites[0].CostPartial, orch.Rewrites[1].CostPartial)
	}
	if got.Count != 2 || !got.CostPartial {
		t.Errorf("finding = %+v, want 2 rewrites with CostPartial true", got)
	}
	assertMoneyKnown(t, "finding extra cost", got.Cost, 100_000*(6000-300))
}

func TestFindings_RewritesAreMarkedWhenOneRewriteIsNotFullyPriced(t *testing.T) {
	for _, c := range []struct {
		name    string
		second  domain.InvocationUsage
		partial bool
	}{
		{"priced", pcPriced("o3", 1200, 100_000), false},
		{"partly priced", pcPartly("o3", 1200), true},
	} {
		t.Run(c.name, func(t *testing.T) {
			session := pcFindings(t, pcPriced("o1", 0, 100_000), pcPriced("o2", 600, 100_000), c.second)

			got := afOne(t, session, domain.ActorFindingRewrites)

			if got.Count != 2 || got.CostPartial != c.partial {
				t.Errorf("finding = %+v, want 2 rewrites with CostPartial %v", got, c.partial)
			}
		})
	}
}
