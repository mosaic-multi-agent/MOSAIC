package analysis_test

// Tests for the cost, token and likely-rework figures of the group comparison.
// An input-only dispatch of N tokens costs N*3000 nanodollars.

import (
	"testing"

	"mosaic-log-analyzer/internal/domain"
)

func gcCostRuns() []gcRun {
	first := gcOf(1,
		srCoded("c#1", "coder", "SUCCESS", 1000),
		srCoded("c#2", "coder", "SUCCESS", 2000),
		srCoded("t#3", "tester", "SUCCESS", 500),
	)
	first.orchTokens = 9000
	return []gcRun{first, gcOf(2, srCoded("c#1", "coder", "SUCCESS", 5000))}
}

func TestCompareGroups_TotalsAndAveragesPerRunAndPerDispatch(t *testing.T) {
	report := gcReport(t, gcCostRuns()...)

	cmp := gcCompare(t, report, gcGroup("a", 1, 2), gcGroup("b", 2))
	coder := gcIn(t, cmp, "coder", 0)

	assertMoneyKnown(t, "total", coder.Figures.Figures.Totals.Money.Total, 24_000_000)
	assertShare(t, "tokens per run", coder.Figures.PerRunTokens, 4000, 1)
	assertMoneyStats(t, "per run", coder.Figures.PerRunMoney, 2, 9_000_000, 15_000_000, 12_000_000, true)
	assertShare(t, "tokens per dispatch", coder.PerDispatchTokens, 8000, 3)
	assertMoneyStats(t, "per dispatch", coder.PerDispatchMoney, 3, 3_000_000, 15_000_000, 8_000_000, true)
}

func TestCompareGroups_GroupSubagentFiguresCoverAllTypesWithoutTheOrchestrator(t *testing.T) {
	report := gcReport(t, gcCostRuns()...)

	cmp := gcCompare(t, report, gcGroup("a", 1, 2), gcGroup("b", 2))

	assertMoneyKnown(t, "subagent cost", cmp.Groups[0].Subagents.Totals.Money.Total, 25_500_000)
	if got := cmp.Groups[0].Subagents.Invocations; got != 4 {
		t.Errorf("subagent dispatches = %d, want 4", got)
	}
}

func TestCompareGroups_UnpricedModelMarksCostsIncomplete(t *testing.T) {
	unpriced := srUsing(srCoded("c#2", "coder", "SUCCESS", 0), rwUnpricedUsage("c#2", 100)...)
	report := gcReport(t, gcOf(1, srCoded("c#1", "coder", "SUCCESS", 1000), unpriced))

	cmp := gcCompare(t, report, gcGroup("a", 1), gcGroup("b", 1))
	coder := gcIn(t, cmp, "coder", 0)

	if coder.Figures.Figures.Totals.Money.Complete || len(coder.Figures.Figures.UnpricedModels) != 1 {
		t.Errorf("totals complete %v, unpriced %v, want incomplete with one model",
			coder.Figures.Figures.Totals.Money.Complete, coder.Figures.Figures.UnpricedModels)
	}
	if coder.Figures.PerRunMoney.Complete {
		t.Error("average per run must be marked incomplete")
	}
	assertMoneyStats(t, "per dispatch", coder.PerDispatchMoney, 1, 3_000_000, 3_000_000, 3_000_000, false)
	if cmp.Groups[0].Subagents.Totals.Money.Complete {
		t.Error("group subagent cost must be marked incomplete")
	}
}

func TestCompareGroups_DispatchWithoutUsageIsCountedAndMarksCostsIncomplete(t *testing.T) {
	silent := srUsing(srCoded("c#2", "coder", "SUCCESS", 0), srNoUsage(ctxModel))
	report := gcReport(t, gcOf(1, srCoded("c#1", "coder", "SUCCESS", 1000), silent))

	cmp := gcCompare(t, report, gcGroup("a", 1), gcGroup("b", 1))
	coder := gcIn(t, cmp, "coder", 0)

	if got := coder.Figures.Figures.MissingUsage; got != 1 {
		t.Errorf("missing usage = %d, want 1", got)
	}
	assertShare(t, "tokens per dispatch", coder.PerDispatchTokens, 500, 1)
	assertMoneyStats(t, "per dispatch", coder.PerDispatchMoney, 1, 3_000_000, 3_000_000, 3_000_000, false)
}

func TestCompareGroups_AssumedCacheWriteDurationStaysMarked(t *testing.T) {
	written := srUsing(srCoded("c#1", "coder", "SUCCESS", 0), ctxCall("rec-cw", 0, 0, 0, 100, 0))
	report := gcReport(t, gcOf(1, written))

	cmp := gcCompare(t, report, gcGroup("a", 1), gcGroup("b", 1))

	coder := gcIn(t, cmp, "coder", 0)
	if got := coder.Figures.Figures.Totals.AssumedTierCacheWrite; got != 100 {
		t.Errorf("assumed cache-write tokens of the type = %d, want 100", got)
	}
	if got := cmp.Groups[0].Subagents.Totals.AssumedTierCacheWrite; got != 100 {
		t.Errorf("assumed cache-write tokens of the group = %d, want 100", got)
	}
}

// gcReworkRun holds a coder that did not succeed, its likely-rework repeat of
// the given dispatch, and a tester.
func gcReworkRun(n int, repeat, tester srDispatch) gcRun {
	run := gcOf(n, srAt("c#1", "coder", "BLOCKED", 0, 10, 1000), repeat, tester)
	run.orchTokens = 9000
	return run
}

func gcRepeatDispatch() srDispatch { return srAt("c#2", "coder", "SUCCESS", 20, 30, 500) }

func gcTester() srDispatch { return srAt("t#3", "tester", "SUCCESS", 40, 50, 2000) }

func gcRework(t *testing.T, agentType string, runs ...gcRun) domain.AgentTypeInGroup {
	t.Helper()
	group := gcGroup("g")
	for _, r := range runs {
		group.RunIDs = append(group.RunIDs, r.id)
	}
	return gcIn(t, gcCompare(t, gcReport(t, runs...), group), agentType, 0)
}

func TestCompareGroups_ReworkShareIsOfTheGroupsSubagentCost(t *testing.T) {
	rework := gcRework(t, "coder", gcReworkRun(1, gcRepeatDispatch(), gcTester())).LikelyRework

	if rework.Figures.Invocations != 1 {
		t.Errorf("rework dispatches = %d, want 1", rework.Figures.Invocations)
	}
	assertMoneyKnown(t, "rework cost", rework.Figures.Totals.Money.Total, 1_500_000)
	assertShare(t, "rework share", rework.Share, 1_500_000, 10_500_000)
	if !rework.Complete {
		t.Error("share over complete costs must be complete")
	}
}

func TestCompareGroups_TypeWithoutReworkHasAZeroShare(t *testing.T) {
	rework := gcRework(t, "tester", gcReworkRun(1, gcRepeatDispatch(), gcTester())).LikelyRework

	if rework.Figures.Invocations != 0 {
		t.Errorf("rework dispatches = %d, want 0", rework.Figures.Invocations)
	}
	assertShare(t, "rework share", rework.Share, 0, 1)
}

func TestCompareGroups_ReworkMarksAreNotRecomputedOverTheGroup(t *testing.T) {
	first := gcOf(1, srAt("c#1", "coder", "BLOCKED", 0, 10, 1000))
	second := gcOf(2, srAt("c#1", "coder", "SUCCESS", 20, 30, 500))

	rework := gcRework(t, "coder", first, second).LikelyRework

	if rework.Figures.Invocations != 0 {
		t.Errorf("rework dispatches = %d, want 0", rework.Figures.Invocations)
	}
	assertShare(t, "rework share", rework.Share, 0, 1)
}

func TestCompareGroups_ReworkShareIsUndefinedWithoutAUsableBase(t *testing.T) {
	unpriced := func(id domain.AgentInstanceID, start int) srDispatch {
		d := srAt(id, "coder", "BLOCKED", start, start+10, 0)
		return srUsing(d, rwUnpricedUsage(id, 100)...)
	}
	cases := []struct {
		name      string
		run       gcRun
		reworked  int
		baseKnown bool
		baseNanos int64
	}{
		{"subagent cost unknown", gcOf(1, unpriced("c#1", 0)), 0, false, 0},
		{"subagent cost zero", gcOf(1, srAt("c#1", "coder", "SUCCESS", 0, 10, 0)), 0, true, 0},
		{"rework cost unknown",
			gcOf(1, srAt("c#1", "coder", "BLOCKED", 0, 10, 1000), unpriced("c#2", 20)), 1, true, 3_000_000},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cmp := gcCompare(t, gcReport(t, tc.run), gcGroup("g", 1))
			rework := gcIn(t, cmp, "coder", 0).LikelyRework
			base := cmp.Groups[0].Subagents.Totals.Money.Total

			if rework.Figures.Invocations != tc.reworked {
				t.Errorf("rework dispatches = %d, want %d", rework.Figures.Invocations, tc.reworked)
			}
			if tc.baseKnown {
				assertMoneyKnown(t, "subagent cost", base, tc.baseNanos)
			} else if base.State == domain.MoneyKnown {
				t.Errorf("subagent cost = %d nanos, want unknown", base.Amount.Nanos())
			}
			assertUndefined(t, "rework share", rework.Share)
		})
	}
}

func TestCompareGroups_ReworkShareOverIncompleteCostsIsMarked(t *testing.T) {
	unpricedTester := srUsing(gcTester(), rwUnpricedUsage("t#3", 100)...)
	silentTester := srUsing(gcTester(), srNoUsage(ctxModel))
	silentRepeat := srAt("c#4", "coder", "SUCCESS", 60, 70, 0)
	silentRepeat = srUsing(silentRepeat, srNoUsage(ctxModel))
	partRework := gcOf(1,
		srAt("c#1", "coder", "BLOCKED", 0, 10, 1000),
		srAt("c#2", "coder", "BLOCKED", 20, 30, 500),
		silentRepeat,
	)
	cases := []struct {
		name     string
		run      gcRun
		num, den int64
	}{
		{"unpriced model in the base", gcReworkRun(1, gcRepeatDispatch(), unpricedTester), 1_500_000, 4_500_000},
		{"missing usage in the base", gcReworkRun(1, gcRepeatDispatch(), silentTester), 1_500_000, 4_500_000},
		{"missing usage in the rework", partRework, 1_500_000, 4_500_000},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rework := gcRework(t, "coder", tc.run).LikelyRework

			assertShare(t, "rework share", rework.Share, tc.num, tc.den)
			if rework.Complete {
				t.Error("share over incomplete costs must be marked incomplete")
			}
		})
	}
}
