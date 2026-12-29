package analysis_test

// The warning about a cache-write duration without a rate.

import (
	"strings"
	"testing"

	"mosaic-log-analyzer/internal/analysis"
	"mosaic-log-analyzer/internal/domain"
)

func analysisPriceWith(t *testing.T, agg domain.Aggregate, table domain.PricingTable, setting domain.CacheWriteTier) (domain.Report, []domain.Finding) {
	t.Helper()
	return analysis.Price(agg, table, settingsWithTier(domain.HarnessOpenCode, setting), testSource())
}

func pdUnattributable(usage ...domain.InvocationUsage) *domain.RunAggregate {
	return &domain.RunAggregate{
		Run:          domain.UnattributableRun(),
		Orchestrator: domain.ActorAggregate{Actor: domain.Orchestrator(), Invocations: usage},
	}
}

func pdMissingRate(findings []domain.Finding) []domain.Finding {
	var out []domain.Finding
	for _, f := range findings {
		if f.Kind == domain.FindingMissingCacheWriteRate {
			out = append(out, f)
		}
	}
	return out
}

func pdAssertNames(t *testing.T, f domain.Finding, parts ...string) {
	t.Helper()
	for _, p := range parts {
		if !strings.Contains(f.Detail, p) {
			t.Errorf("detail %q does not name %q", f.Detail, p)
		}
	}
}

func TestMissingRate_IsReportedAsAWarningNamingProviderModelAndDuration(t *testing.T) {
	spec := ctxRunSpec{orchUsage: []domain.InvocationUsage{pdNoRateCall("o1")}}

	_, findings := pdPrice(t, ctxAggregate(spec), "")

	got := pdMissingRate(findings)
	if len(got) != 1 {
		t.Fatalf("missing-rate findings = %+v, want exactly one", got)
	}
	if got[0].Severity != domain.SeverityWarning || got[0].Run != (domain.RunRef{}) || got[0].Actor != (domain.ActorRef{}) {
		t.Errorf("finding = %+v, want a warning without run or actor", got[0])
	}
	pdAssertNames(t, got[0], "openai", string(pdNoRate), "30m")
}

func TestMissingRate_IsReportedOncePerModelAndDurationForTheWholeReport(t *testing.T) {
	agg := ctxAggregate(ctxRunSpec{
		orchUsage: []domain.InvocationUsage{pdNoRateCall("o1"), pdNoRateCall("o2")},
		agents:    []ctxAgent{pdAgent("coder#1", "coder", pdNoRateCall("c1"))},
	})
	second := ctxAggregate(ctxRunSpec{orchUsage: []domain.InvocationUsage{pdNoRateCall("s1")}}).Runs[0]
	second.Run = domain.NamedRun(pmOtherRun)
	agg.Runs = append(agg.Runs, second)
	agg.Unattributable = pdUnattributable(pdNoRateCall("x1"))

	_, findings := pdPrice(t, agg, "")

	if got := pdMissingRate(findings); len(got) != 1 {
		t.Errorf("missing-rate findings = %d, want 1: %+v", len(got), got)
	}
}

func TestMissingRate_EachDurationAndModelIsNamedSeparately(t *testing.T) {
	split := pdNoRateCall("o1")
	split.Usage.CacheCreation5m = domain.Tokens(100)
	split.Usage.CacheCreation1h = domain.Tokens(300)
	claude := pdClaudeCall("o2")
	claude.Model = "claude-norate"
	table := pdTable(t).With(pdEntry(t, pdAnthropic, "claude-norate", "3", "0.3", "15", nil))

	_, findings := analysisPriceWith(t, ctxAggregate(ctxRunSpec{
		orchUsage: []domain.InvocationUsage{split, claude},
	}), table, domain.CacheWriteTier5m)

	got := pdMissingRate(findings)
	if len(got) != 3 {
		t.Fatalf("missing-rate findings = %+v, want 5m and 1h of gpt-norate and 5m of claude-norate", got)
	}
	for _, want := range [][]string{{string(pdNoRate), "5m"}, {string(pdNoRate), "1h"}, {"claude-norate", "5m"}} {
		found := false
		for _, f := range got {
			found = found || strings.Contains(f.Detail, want[0]) && strings.Contains(f.Detail, want[1])
		}
		if !found {
			t.Errorf("no finding names %v in %+v", want, got)
		}
	}
}

func TestMissingRate_SameModelUnderTwoProvidersIsReportedForEach(t *testing.T) {
	openai := pdNoRateCall("o1")
	openai.Usage.CacheCreation5m = domain.Tokens(400)
	anthropic := pdCall(pdAnthropic, pdNoRate, "o2")
	anthropic.Usage.CacheCreation5m = domain.Tokens(400)
	table := pdTable(t).With(pdEntry(t, pdAnthropic, pdNoRate, "3", "0.3", "15", nil))

	_, findings := analysisPriceWith(t, ctxAggregate(ctxRunSpec{
		orchUsage: []domain.InvocationUsage{openai, anthropic},
	}), table, domain.CacheWriteTier5m)

	got := pdMissingRate(findings)
	if len(got) != 2 {
		t.Fatalf("missing-rate findings = %+v, want one per provider", got)
	}
	for _, provider := range []domain.ProviderID{pdOpenAI, pdAnthropic} {
		if !strings.Contains(got[0].Detail, string(provider)) && !strings.Contains(got[1].Detail, string(provider)) {
			t.Errorf("no finding names provider %q in %+v", provider, got)
		}
	}
}

func TestMissingRate_UnattributableUsageAloneIsReported(t *testing.T) {
	agg := domain.Aggregate{Unattributable: pdUnattributable(pdNoRateCall("x1"))}

	_, findings := pdPrice(t, agg, "")

	if got := pdMissingRate(findings); len(got) != 1 {
		t.Errorf("missing-rate findings = %+v, want exactly one", got)
	}
}

func TestMissingRate_IsInTheQualitySummaryOfAnAnalysis(t *testing.T) {
	report, findings := pdPrice(t, ctxAggregate(ctxRunSpec{
		orchUsage: []domain.InvocationUsage{pdNoRateCall("o1")},
	}), "")

	summary := domain.NewQualitySummary(findings)
	if summary.Counts[domain.FindingMissingCacheWriteRate] != 1 {
		t.Errorf("counts = %v, want one missing-rate finding", summary.Counts)
	}
	if len(report.UnpricedModels) != 0 {
		t.Errorf("unpriced models = %v, want none", report.UnpricedModels)
	}
}

func TestMissingRate_NotReportedWhereNoDurationLacksARate(t *testing.T) {
	zero := pdNoRateCall("o1")
	zero.Usage.CacheCreation = domain.Tokens(0)
	cases := []struct {
		name string
		call domain.InvocationUsage
	}{
		{"no cache-write tokens", zero},
		{"no assumed duration", pdCall(pdAcme, pdAcmeM, "o1")},
		{"priced call", pdGPTCall("o1")},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, findings := pdPrice(t, ctxAggregate(ctxRunSpec{orchUsage: []domain.InvocationUsage{c.call}}), "")

			if got := pdMissingRate(findings); len(got) != 0 {
				t.Errorf("missing-rate findings = %+v, want none", got)
			}
		})
	}
}
