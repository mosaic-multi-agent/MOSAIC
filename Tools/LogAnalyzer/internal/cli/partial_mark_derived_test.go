package cli_test

// The partial mark of the figures derived from single calls: the text report's
// context rewrite line and the completeness keys of the JSON report.

import (
	"testing"

	"mosaic-log-analyzer/internal/domain"
)

func pmRewriteLine(t *testing.T, cost, extra domain.MoneyValue, complete bool) string {
	t.Helper()
	f := domain.RewriteFigures{
		ColdIdle: 1, Tokens: domain.Tokens(100_000), Cost: cost, ExtraCost: extra, Complete: complete,
	}
	report := domain.Report{Currency: domain.Currency, Runs: []domain.RunReport{textRewriteRun(f)}}
	return textRewriteLine(t, encodeTextString(t, report))
}

func TestEncodeText_RewriteLineMarksEveryKnownAmountOfIncompleteFigures(t *testing.T) {
	cost := domain.KnownMoney(domain.Money(6_370_000_000))
	extra := domain.KnownMoney(domain.Money(5_910_000_000))
	const head = "Context rewrites: 1 (model changed 0, cold after idle 1, partial 0), 100,000 tokens, "
	for _, c := range []struct {
		name        string
		cost, extra domain.MoneyValue
		complete    bool
		want        string
	}{
		{"complete", cost, extra, true, "cost $6.37, extra $5.91"},
		{"incomplete", cost, extra, false, "cost $6.37 (partial), extra $5.91 (partial)"},
		{"extra unpriced", cost, domain.UnpricedMoney(), false, "cost $6.37 (partial), extra unpriced"},
		{"both unpriced", domain.UnpricedMoney(), domain.UnpricedMoney(), false, "cost unpriced, extra unpriced"},
	} {
		t.Run(c.name, func(t *testing.T) {
			got := pmRewriteLine(t, c.cost, c.extra, c.complete)

			if got != head+c.want {
				t.Errorf("line = %q\nwant   %q", got, head+c.want)
			}
		})
	}
}

func pmAssertKey(t *testing.T, name string, obj map[string]any, key string, want bool) {
	t.Helper()
	if got, ok := obj[key]; !ok || got != want {
		t.Errorf("%s.%s = %v (present %v), want %v", name, key, got, ok, want)
	}
}

func TestEncodeReport_Context_EachRewriteStatesItsCompleteness(t *testing.T) {
	a := jrContext()
	a.Rewrites[1].CostPartial = true

	list := vwList(t, jcOrchestratorObj(t, jcRun(a, jcAgentContext())), "rewrites")

	if len(list) != 3 {
		t.Fatalf("rewrites has %d entries, want 3", len(list))
	}
	for i, want := range []bool{true, false, true} {
		pmAssertKey(t, "rewrite", vwObj(t, list[i]), "complete", want)
	}
}

func TestEncodeReport_Context_CompactionCallSumsStateTheirCompleteness(t *testing.T) {
	for _, c := range []struct {
		name             string
		total, unapplied bool // true = partial
	}{
		{"both complete", false, false},
		{"total partial", true, false},
		{"unapplied partial", false, true},
		{"both partial", true, true},
	} {
		t.Run(c.name, func(t *testing.T) {
			a := jccContext()
			a.CompactionCalls.CostPartial = c.total
			a.CompactionCalls.UnappliedCostPartial = c.unapplied

			calls := objectAt(t, jcOrchestratorObj(t, jcRun(a, jcAgentContext())), "compaction_calls")

			pmAssertKey(t, "compaction_calls", calls, "cost_complete", !c.total)
			pmAssertKey(t, "compaction_calls", calls, "unapplied_cost_complete", !c.unapplied)
		})
	}
}

func TestEncodeReport_Context_EachDetectedCompactionStatesItsCallCostCompleteness(t *testing.T) {
	a := jccContext()
	a.Compactions[2].CallCostPartial = true // the harness compaction, second detected entry

	list := vwList(t, jcOrchestratorObj(t, jcRun(a, jcAgentContext())), "detected_compactions")

	if len(list) != 3 {
		t.Fatalf("detected_compactions has %d entries, want 3", len(list))
	}
	for i, want := range []bool{true, false, true} {
		pmAssertKey(t, "detected_compactions", vwObj(t, list[i]), "compaction_call_cost_complete", want)
	}
}
