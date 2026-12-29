package screens_test

// The partial mark on the figures derived from single calls: the per-call table,
// the Context table's compaction cost, the compaction lines and findings of the
// Session screen, and the net cache benefit in the dispatch table.

import (
	"strings"
	"testing"

	"mosaic-log-analyzer/internal/domain"
)

// pmCallRun is the Context run with the first builder#1 call marked partial.
func pmCallRun(cost domain.MoneyValue) domain.RunReport {
	run := contextRun()
	run.Context.Invocations[0].Calls[0].Cost = cost
	run.Context.Invocations[0].Calls[0].CostPartial = true
	return run
}

func TestCallTable_OnlyAPartialCallCostCarriesTheMark(t *testing.T) {
	for name, width := range map[string]int{"wide": tableW, "medium": wideW} {
		t.Run(name, func(t *testing.T) {
			view := stripStyling(ctxDrill(t, pmCallRun(known(50)), "builder#1", width, tallH).View(width, tallH))

			assertContains(t, ctxCallRow(t, view, 10), money(50)+partialText)
			assertNotContains(t, ctxCallRow(t, view, 70), "(partial)")
			assertFitsWidth(t, view, width)
		})
	}
}

func TestCallTable_AnUnpricedCallCostGetsNoMark(t *testing.T) {
	view := stripStyling(ctxDrill(t, pmCallRun(domain.UnpricedMoney()), "builder#1", tableW, tallH).View(tableW, tallH))

	assertNotContains(t, ctxCallRow(t, view, 10), "(partial)")
}

func TestContextTable_PartialCompactionCostCarriesTheMark(t *testing.T) {
	run := compactionRun()
	for i, a := range run.Context.Invocations {
		if a.Actor.Label() == "harn#1" {
			run.Context.Invocations[i].CompactionCalls.CostPartial = true
		}
	}

	view := ctxView(t, run, tableW, tallH)

	ccAssertCell(t, view, "harn#1", "model-h", "cost", money(10)+partialText)
	ccAssertCell(t, view, "mixed#1", "model-m", "cost", money(24))
}

func TestCompactionLines_EachPartialSumCarriesItsOwnMark(t *testing.T) {
	for _, c := range []struct {
		name                   string
		mark, total, unapplied bool
	}{
		{"all complete", false, false, false},
		{"harness compaction partial", true, false, false},
		{"total partial", false, true, false},
		{"unapplied partial", false, false, true},
	} {
		for widthName, width := range map[string]int{"wide": tableW, "narrow": pmNarrowW} {
			t.Run(c.name+" "+widthName, func(t *testing.T) {
				run := contextRun()
				actor := ccMixedActor()
				actor.Compactions[0].CallCostPartial = c.mark
				actor.CompactionCalls.CostPartial = c.total
				actor.CompactionCalls.UnappliedCostPartial = c.unapplied
				run.Context.Invocations = append(run.Context.Invocations, actor)

				view := stripStyling(ctxDrill(t, run, "mixed#1", width, legendOverlayH).View(width, legendOverlayH))

				pmAssertMarked(t, view, "1 compaction call, "+money(4), c.mark)
				pmAssertMarked(t, view, "Unapplied compaction calls: 2, "+money(20), c.unapplied)
				pmAssertMarked(t, view, "Compaction calls in total: 3, "+money(24), c.total)
			})
		}
	}
}

// pmAssertMarked requires the text in the view, followed by the mark or not.
func pmAssertMarked(t *testing.T, view, text string, partial bool) {
	t.Helper()
	assertContains(t, view, text)
	if got := strings.Contains(view, text+partialText); got != partial {
		t.Errorf("%q marked partial = %v, want %v\n%s", text, got, partial, view)
	}
}

// pmFindingsRun is the findings run with the CostPartial flag of every
// builder#1 finding of the given kind set.
func pmFindingsRun(kind domain.ActorFindingKind) domain.RunReport {
	run := sessionFindingsRun()
	for i, s := range run.ActorSessions {
		if s.Actor != sessRef("builder#1") {
			continue
		}
		for j, f := range s.Findings {
			if f.Kind == kind {
				run.ActorSessions[i].Findings[j].CostPartial = true
			}
		}
	}
	return run
}

func TestSessionFindings_PartialCostsCarryTheMarkOnTheirOwnLine(t *testing.T) {
	costliest := "costliest call #1: " + money(50)
	rewrites := "context rewrites: 2, extra cost " + money(7)
	compactions := "compactions: 3 (1 unapplied), compaction cost " + money(9)
	for _, c := range []struct {
		name                             string
		kind                             domain.ActorFindingKind
		costliest, rewrites, compactions bool
	}{
		{"costliest call", domain.ActorFindingCostliestCall, true, false, false},
		{"rewrites", domain.ActorFindingRewrites, false, true, false},
		{"compactions", domain.ActorFindingCompactions, false, false, true},
	} {
		for widthName, width := range map[string]int{"header": headerW, "narrow": pmNarrowW} {
			t.Run(c.name+" "+widthName, func(t *testing.T) {
				view := sessFindingsViewOf(t, pmFindingsRun(c.kind), "builder#1", width)

				pmAssertMarked(t, view, costliest, c.costliest)
				pmAssertMarked(t, view, rewrites, c.rewrites)
				pmAssertMarked(t, view, compactions, c.compactions)
				assertFitsWidth(t, view, width)
			})
		}
	}
}

func TestSessionFindings_AnUnpricedRewriteExtraGetsNoMark(t *testing.T) {
	run := pmFindingsRun(domain.ActorFindingRewrites)
	for i, s := range run.ActorSessions {
		for j, f := range s.Findings {
			if f.Kind == domain.ActorFindingRewrites {
				run.ActorSessions[i].Findings[j].Cost = domain.UnpricedMoney()
			}
		}
	}

	view := sessFindingsViewOf(t, run, "builder#1", headerW)

	assertContains(t, view, "context rewrites: 2, extra cost unpriced")
	assertNotContains(t, view, "unpriced"+partialText)
}

func TestDispatches_NegativeNetBenefitIsMarkedOnlyForAnIncompleteScope(t *testing.T) {
	for name, complete := range map[string]bool{"incomplete scope": false, "complete scope": true} {
		t.Run(name, func(t *testing.T) {
			colourOff(t)
			run := withDispatch(dispatchRun(), "builder#1", func(d *domain.Dispatch) {
				d.Cache.NetBenefit = known(-111)
				d.Cache.Complete = complete
			})

			view := dispatchesView(run, tableW, tallH)

			row := rowFor(t, view, "builder#1")
			assertContains(t, row, "-"+money(111))
			if got := strings.Contains(row, "-"+money(111)+partialText); got == complete {
				t.Errorf("net benefit marked partial = %v, want %v: %q", got, !complete, row)
			}
		})
	}
}
