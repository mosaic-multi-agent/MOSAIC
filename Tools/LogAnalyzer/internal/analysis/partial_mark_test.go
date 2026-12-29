package analysis_test

// A total is complete only when everything in it is complete, at every level:
// dispatch, group of dispatches, agent, run and all runs. Amounts are not
// affected by the mark.

import (
	"testing"

	"mosaic-log-analyzer/internal/domain"
)

// pmMixedReport is one run with one agent that made one priced and one unpriced
// request.
func pmMixedReport(t *testing.T) domain.Report {
	t.Helper()
	return rwPriceReport(t, rwAggregate(rwRun{id: ctxRunID, dispatches: []rwDispatch{
		pmDispatch("coder#1", "coder", "SUCCESS", 0, pmMixed("coder#1")),
	}}))
}

func pmMixedRun(t *testing.T) domain.RunReport {
	t.Helper()
	return requireRunReport(t, pmMixedReport(t), ctxRunID)
}

func TestPartialMark_DispatchAndAgent_ArePartialWithPricedAmounts(t *testing.T) {
	run := pmMixedRun(t)

	pmAssert(t, "dispatch", rwDispatchOf(t, run, "coder#1").Totals.Money, false, pmCallNanos)
	agent := requireActorReport(t, run, "coder#1").Totals.Money
	pmAssert(t, "agent", agent, false, pmCallNanos)
	assertMoneyKnown(t, "input", agent.Input, 3_000_000)
	assertMoneyKnown(t, "cache read", agent.CacheRead, 600_000)
	assertMoneyKnown(t, "cache write", agent.CacheCreation, 1_500_000)
	assertMoneyKnown(t, "output", agent.Output, 1_500_000)
}

func TestPartialMark_Run_IsPartial(t *testing.T) {
	run := pmMixedRun(t)

	pmAssert(t, "run", run.Totals.Money, false, pmCallNanos)
	pmAssert(t, "overview total", run.Overview.Totals.Money, false, pmCallNanos)
	pmAssert(t, "overview subagents", run.Overview.Subagents.Totals.Money, false, pmCallNanos)
	pmAssert(t, "successful outcome", run.Overview.Outcomes.Success.Totals.Money, false, pmCallNanos)
}

func TestPartialMark_AgentTypeGroup_IsPartial(t *testing.T) {
	group := rwTypeGroup(t, pmMixedRun(t), "coder")

	pmAssert(t, "group", group.Figures.Totals.Money, false, pmCallNanos)
	if group.PerInvocation.Complete {
		t.Error("per-invocation statistics are marked complete, want partial")
	}
}

func TestPartialMark_StatusGroups_ArePartial(t *testing.T) {
	run := pmMixedRun(t)

	if len(run.ByStatus.Run) != 1 || len(run.ByStatus.ByAgentType) != 1 || len(run.ByStatus.ByAgentType[0].Groups) != 1 {
		t.Fatalf("by-status view = %+v, want one group for the run and one for the type", run.ByStatus)
	}
	pmAssert(t, "status group of the run", run.ByStatus.Run[0].Figures.Totals.Money, false, pmCallNanos)
	pmAssert(t, "status group of the type", run.ByStatus.ByAgentType[0].Groups[0].Figures.Totals.Money, false, pmCallNanos)
}

func TestPartialMark_AllRunsAndAcrossRunsView_ArePartialWhenOneRunIs(t *testing.T) {
	report := rwPriceReport(t, rwAggregate(
		rwRun{id: ctxRunID, dispatches: []rwDispatch{pmDispatch("coder#1", "coder", "SUCCESS", 0, pmMixed("coder#1"))}},
		rwRun{id: pmOtherRun, dispatches: []rwDispatch{pmDispatch("coder#1", "coder", "SUCCESS", 0, pmFull("coder#1"))}},
	))

	pmAssert(t, "all runs", report.AllRuns.Money, false, 2*pmCallNanos)
	pmAssert(t, "the priced run", requireRunReport(t, report, pmOtherRun).Totals.Money, true, pmCallNanos)
	if len(report.AcrossRuns.Runs) != 2 || len(report.AcrossRuns.ByAgentType) != 1 {
		t.Fatalf("across-runs view = %+v, want two runs and one agent type", report.AcrossRuns)
	}
	for _, r := range report.AcrossRuns.Runs {
		partial := r.Run.ID == ctxRunID
		pmAssert(t, "across runs, run "+r.Run.ID, r.Totals.Money, !partial, pmCallNanos)
		pmAssert(t, "across runs, subagents of "+r.Run.ID, r.Subagents.Totals.Money, !partial, pmCallNanos)
	}
	byType := report.AcrossRuns.ByAgentType[0]
	pmAssert(t, "across runs, type figures", byType.Figures.Totals.Money, false, 2*pmCallNanos)
	if byType.PerRunMoney.Complete {
		t.Error("per-run statistics across runs are marked complete, want partial")
	}
}

func TestPartialMark_SumOfTwoPartialDispatches_IsPartialAtEveryLevel(t *testing.T) {
	report := rwPriceReport(t, rwAggregate(rwRun{id: ctxRunID, dispatches: []rwDispatch{
		pmDispatch("coder#1", "coder", "SUCCESS", 0, pmMixed("coder#1")),
		pmDispatch("coder#2", "coder", "SUCCESS", 20, pmMixed("coder#2")),
	}}))
	run := requireRunReport(t, report, ctxRunID)

	pmAssert(t, "group", rwTypeGroup(t, run, "coder").Figures.Totals.Money, false, 2*pmCallNanos)
	pmAssert(t, "run", run.Totals.Money, false, 2*pmCallNanos)
	pmAssert(t, "all runs", report.AllRuns.Money, false, 2*pmCallNanos)
}

func TestPartialMark_ReworkGroups_ArePartial(t *testing.T) {
	run := rwPriceRun(t,
		pmDispatch("coder#1", "coder", "PARTIALLY_DONE", 0, pmFull("coder#1")),
		pmDispatch("coder#2", "coder", "SUCCESS", 20, pmMixed("coder#2")),
	)

	pmAssert(t, "repeats", run.Rework.Repeats.Totals.Money, false, pmCallNanos)
	pmAssert(t, "likely rework", run.Rework.LikelyRework.Totals.Money, false, pmCallNanos)
	group := rwTypeGroup(t, run, "coder")
	pmAssert(t, "repeats of the type", group.Rework.Repeats.Totals.Money, false, pmCallNanos)
	pmAssert(t, "likely rework of the type", group.Rework.LikelyRework.Totals.Money, false, pmCallNanos)
	pmAssert(t, "other-status outcome stays complete", run.Overview.Outcomes.OtherStatus.Totals.Money, true, pmCallNanos)
}

func TestPartialMark_PartialOrchestrator_MakesTheRunPartial(t *testing.T) {
	report := rwPriceReport(t, rwAggregate(rwRun{
		id: ctxRunID, orch: pmMixed("orch"),
		dispatches: []rwDispatch{pmDispatch("coder#1", "coder", "SUCCESS", 0, pmFull("coder#1"))},
	}))
	run := requireRunReport(t, report, ctxRunID)

	pmAssert(t, "orchestrator", run.Orchestrator.Totals.Money, false, pmCallNanos)
	pmAssert(t, "run", run.Totals.Money, false, 2*pmCallNanos)
	pmAssert(t, "all runs", report.AllRuns.Money, false, 2*pmCallNanos)
	pmAssert(t, "subagents stay complete", run.Overview.Subagents.Totals.Money, true, pmCallNanos)
}

func TestPartialMark_PartialUnattributedUsage_MakesTheRunPartial(t *testing.T) {
	agg := rwAggregate(rwRun{
		id:         ctxRunID,
		dispatches: []rwDispatch{pmDispatch("coder#1", "coder", "SUCCESS", 0, pmFull("coder#1"))},
	})
	agg.Runs[0].Unattributed = &domain.ActorAggregate{Invocations: pmMixed("unattributed")}

	report := rwPriceReport(t, agg)

	pmAssert(t, "run", requireRunReport(t, report, ctxRunID).Totals.Money, false, 2*pmCallNanos)
	pmAssert(t, "all runs", report.AllRuns.Money, false, 2*pmCallNanos)
}

// Every request is priced; one dispatch is open and has no usage at all.
func TestPartialMark_FullyPricedRunWithAnActorWithoutUsage_IsComplete(t *testing.T) {
	report := rwPriceReport(t, rwAggregate(rwRun{
		id: ctxRunID, orch: pmFull("orch"),
		dispatches: []rwDispatch{
			pmDispatch("coder#1", "coder", "SUCCESS", 0, pmFull("coder#1")),
			{id: "coder#2", typ: "coder", state: domain.InvocationOpen, start: 20, end: rwNoTime},
		},
	}))
	run := requireRunReport(t, report, ctxRunID)

	pmAssert(t, "group", rwTypeGroup(t, run, "coder").Figures.Totals.Money, true, pmCallNanos)
	pmAssert(t, "run", run.Totals.Money, true, 2*pmCallNanos)
	pmAssert(t, "all runs", report.AllRuns.Money, true, 2*pmCallNanos)
}
