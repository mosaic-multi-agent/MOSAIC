package screens_test

// The partial mark on the Overview's total, cost-share labels and by-model rows,
// and on the Session screen's cost comparison with the type average.

import (
	"strings"
	"testing"

	tuicommon "mosaic-common/tui"

	"mosaic-log-analyzer/internal/analysis"
	"mosaic-log-analyzer/internal/domain"
	"mosaic-log-analyzer/internal/tui/screens"
)

const partialText = " (partial)"

// pmShareRun is the Overview run with an unattributed share of $1.00 and the
// given completeness of the three cost shares.
func pmShareRun(orch, sub, unattributed bool) domain.RunReport {
	run := analysesRun()
	run.Overview.Orchestrator.Money.Complete = orch
	run.Overview.Subagents.Totals.Money.Complete = sub
	run.Overview.Unattributed = &domain.Totals{
		Money: domain.CategoryMoney{Total: known(100), Complete: unattributed},
	}
	run.Overview.UnattributedShare = domain.Ratio{Numerator: 1, Denominator: 10}
	return run
}

func pmAssertShareLabel(t *testing.T, view, label string, amount int64, partial bool) {
	t.Helper()
	plain := label + " " + money(amount)
	assertContains(t, view, plain)
	if got := strings.Contains(view, plain+partialText); got != partial {
		t.Errorf("label %q marked partial = %v, want %v\n%s", plain, got, partial, view)
	}
}

func TestOverviewCostShare_EachPartialShareCarriesItsOwnMark(t *testing.T) {
	colourOff(t)
	for _, c := range []struct {
		name                      string
		orch, sub, unattributedOK bool
	}{
		{"orchestrator partial", false, true, true},
		{"subagents partial", true, false, true},
		{"unattributed partial", true, true, false},
		{"all complete", true, true, true},
	} {
		t.Run(c.name, func(t *testing.T) {
			view := stripStyling(overviewView(pmShareRun(c.orch, c.sub, c.unattributedOK), overviewTallH))

			pmAssertShareLabel(t, view, "orchestrator", 400, !c.orch)
			pmAssertShareLabel(t, view, "subagents", 600, !c.sub)
			pmAssertShareLabel(t, view, "unattributed", 100, !c.unattributedOK)
		})
	}
}

func TestOverviewCostShare_UnpricedShareGetsNoMark(t *testing.T) {
	colourOff(t)
	run := analysesRun()
	run.Overview.Orchestrator.Money = domain.CategoryMoney{Total: domain.UnpricedMoney()}

	view := stripStyling(overviewView(run, overviewTallH))

	assertContains(t, view, "orchestrator "+screens.UnpricedMarker)
	assertNotContains(t, view, "orchestrator "+screens.UnpricedMarker+partialText)
}

// pmModelRun is the Overview run whose second model row has the given figures.
func pmModelRun(priced bool, total domain.MoneyValue, complete bool) domain.RunReport {
	run := analysesRun()
	run.Overview.ByModel[1] = domain.ModelFigures{
		Model: "model-b", Priced: priced, Requests: 2,
		Totals: domain.Totals{Money: domain.CategoryMoney{Total: total, Complete: complete}},
	}
	return run
}

func TestOverviewModels_PricedModelWithAnIncompleteTotalIsMarked(t *testing.T) {
	colourOff(t)
	for _, v := range overviewVersions() {
		view := stripStyling(v.view(pmModelRun(true, known(275), false), overviewTallH))

		assertContains(t, rowFor(t, view, "model-b"), money(275)+partialText)
		assertNotContains(t, rowFor(t, view, "model-a"), "(partial)")
	}
}

func TestOverviewModels_PartialCostIsDrawnInTheWarningRole(t *testing.T) {
	colourOn(t)
	view := overviewView(pmModelRun(true, known(275), false), overviewTallH)

	line := rawLineWith(t, view, money(275)+partialText)

	assertDrawnInRole(t, line, money(275), tuicommon.RoleSignalWarning)
}

func TestOverviewModels_ModelWithoutAPriceEntryKeepsItsUnpricedText(t *testing.T) {
	colourOff(t)
	view := stripStyling(overviewView(pmModelRun(false, known(275), false), overviewTallH))

	row := rowFor(t, view, "model-b")

	assertContains(t, row, money(275)+" "+screens.UnpricedMarker)
	assertNotContains(t, row, "(partial)")
}

func TestOverviewModels_PricedModelWithoutAKnownAmountGetsNoMark(t *testing.T) {
	colourOff(t)
	view := stripStyling(overviewView(pmModelRun(true, domain.UnpricedMoney(), false), overviewTallH))

	assertNotContains(t, rowFor(t, view, "model-b"), "(partial)")
}

func TestSessionFindings_CostAgainstTypeAverageMarksEachPartialFigure(t *testing.T) {
	for _, c := range []struct {
		name                  string
		costPartial, typePart bool
		want                  string
	}{
		{"both complete", false, false, "cost " + money(1000) + " vs builder average " + money(600) + " (3 agents)"},
		{"agent total partial", true, false,
			"cost " + money(1000) + partialText + " vs builder average " + money(600) + " (3 agents)"},
		{"type average partial", false, true,
			"cost " + money(1000) + " vs builder average " + money(600) + partialText + " (3 agents)"},
		{"both partial", true, true,
			"cost " + money(1000) + partialText + " vs builder average " + money(600) + partialText + " (3 agents)"},
	} {
		t.Run(c.name, func(t *testing.T) {
			run := sessionFindingsRun()
			for i, s := range run.ActorSessions {
				for j, f := range s.Findings {
					if f.Kind == domain.ActorFindingCostVsType {
						run.ActorSessions[i].Findings[j].CostPartial = c.costPartial
						run.ActorSessions[i].Findings[j].TypeCostPartial = c.typePart
					}
				}
			}

			view := sessFindingsViewOf(t, run, "builder#1", headerW)

			assertContains(t, view, c.want)
		})
	}
}

// pmNarrowW is a common terminal width at which the marks must not be clipped.
const pmNarrowW = 80

// The cost-share labels belong to the default, visual version of the Overview.
func TestOverviewCostShare_PartialMarksStayVisibleAtANarrowWidth(t *testing.T) {
	colourOff(t)
	visual := overviewVersions()[0]
	shares := pmShareRun(false, false, false)

	view := stripStyling(visual.open(shares, pmNarrowW, overviewTallH).View(pmNarrowW, overviewTallH))

	pmAssertShareLabel(t, view, "orchestrator", 400, true)
	pmAssertShareLabel(t, view, "subagents", 600, true)
	pmAssertShareLabel(t, view, "unattributed", 100, true)
	assertFitsWidth(t, view, pmNarrowW)
}

func TestOverviewModels_PartialMarkStaysVisibleAtANarrowWidth(t *testing.T) {
	colourOff(t)
	for _, v := range overviewVersions() {
		t.Run(v.name, func(t *testing.T) {
			models := pmModelRun(true, known(275), false)
			modelView := stripStyling(v.open(models, pmNarrowW, overviewTallH).View(pmNarrowW, overviewTallH))

			assertContains(t, rowFor(t, modelView, "model-b"), money(275)+partialText)
			assertFitsWidth(t, modelView, pmNarrowW)
		})
	}
}

func TestSessionFindings_CostAgainstTypeAverageMarksStayVisibleAtANarrowWidth(t *testing.T) {
	run := sessionFindingsRun()
	for i, s := range run.ActorSessions {
		for j, f := range s.Findings {
			if f.Kind == domain.ActorFindingCostVsType {
				run.ActorSessions[i].Findings[j].CostPartial = true
				run.ActorSessions[i].Findings[j].TypeCostPartial = true
			}
		}
	}

	view := sessFindingsViewOf(t, run, "builder#1", pmNarrowW)

	assertContains(t, view, "cost "+money(1000)+partialText+" vs builder average "+money(600)+partialText)
	assertFitsWidth(t, view, pmNarrowW)
}

// pmPricedOverviewRun is a run priced by the analysis: one agent with one
// request to a priced and one to an unpriced model.
func pmPricedOverviewRun(t *testing.T) domain.RunReport {
	t.Helper()
	rate := func(s string) domain.Rate {
		r, err := domain.ParseRate(s)
		if err != nil {
			t.Fatalf("ParseRate(%q): %v", s, err)
		}
		return r
	}
	call := func(model domain.ModelID) domain.InvocationUsage {
		return domain.InvocationUsage{Model: model, RecordID: "rec-" + string(model), Usage: domain.TokenUsage{
			Input: domain.Tokens(1_000_000), CacheRead: domain.Tokens(1_000_000),
			CacheCreation: domain.Tokens(1_000_000), Output: domain.Tokens(1_000_000),
		}}
	}
	usage := []domain.InvocationUsage{call("model-priced"), call("model-unpriced")}
	actor := ctxAgent("coder#1", "coder")
	agg := domain.Aggregate{Runs: []domain.RunAggregate{{
		Run:          domain.NamedRun("20260101T120000Z-abcd"),
		Orchestrator: domain.ActorAggregate{Actor: domain.Orchestrator()},
		Agents:       []domain.ActorAggregate{{Actor: actor, Invocations: usage}},
		Activity: domain.RunActivity{Invocations: []domain.Invocation{{
			Actor: actor, State: domain.InvocationClosed, StatusCode: "SUCCESS", Usage: usage,
		}}},
	}}}
	table := domain.NewPricingTable([]domain.ModelPricing{{Model: "model-priced", Standard: domain.RateSet{
		Input: rate("1.00"), CacheRead: rate("2.00"), CacheWrite5m: rate("3.00"),
		CacheWrite1h: rate("5.00"), Output: rate("4.00"),
	}}})
	report, _ := analysis.Price(agg, table, domain.DefaultAnalysisSettings(), domain.Source{})
	return report.Runs[0]
}

func TestOverview_PartiallyPricedRunIsMarkedInTotalAndSubagentShare(t *testing.T) {
	colourOff(t)
	run := pmPricedOverviewRun(t)

	view := stripStyling(overviewView(run, overviewTallH))

	// 1 + 2 + 3 + 4 dollars for the priced request.
	assertContains(t, view, "Total  "+money(1000)+partialText, "subagents "+money(1000)+partialText)
}
