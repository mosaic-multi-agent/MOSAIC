package cli_test

// The text and JSON reports name the durations really assumed, for one provider
// and for a mix, including the note that merges in unattributable usage. The
// reports are priced, not hand-built.

import (
	"reflect"
	"strconv"
	"strings"
	"testing"

	"mosaic-log-analyzer/internal/analysis"
	"mosaic-log-analyzer/internal/domain"
)

// duDurations is the assumed duration of each provider of duReport.
var duDurations = map[domain.ProviderID]domain.CacheWriteTier{
	"anthropic": "5m", "openai": "30m", "acme": "1h",
}

func duTable(t *testing.T) domain.PricingTable {
	t.Helper()
	var entries []domain.ModelPricing
	for p, d := range duDurations {
		entries = append(entries, domain.ModelPricing{Provider: p, Model: "m", Standard: domain.RateSet{
			Input: pmRate(t, "3"), CacheRead: pmRate(t, "0.3"), Output: pmRate(t, "15"),
			CacheWrites: domain.NewDurationRates(map[domain.CacheWriteTier]domain.Rate{d: pmRate(t, "4")}),
		}})
	}
	table := domain.NewPricingTable(entries)
	for p, d := range duDurations {
		table = table.WithCacheWrites(domain.ProviderCacheWrites{
			Provider: p, Durations: []domain.CacheWriteTier{d}, Assumed: d,
		})
	}
	return table
}

func duUsage(providers []domain.ProviderID, prefix string) []domain.InvocationUsage {
	var out []domain.InvocationUsage
	for i, p := range providers {
		u := pmUsage("m", prefix+strconv.Itoa(i))
		u.Provider, u.Harness = p, domain.HarnessOpenCode
		out = append(out, u)
	}
	return out
}

// duReport prices one run whose orchestrator made one request per provider in
// run, plus unattributable requests for the providers in outside.
func duReport(t *testing.T, run, outside []domain.ProviderID) domain.Report {
	t.Helper()
	agg := domain.Aggregate{Runs: []domain.RunAggregate{{
		Run:          cliTestRunRef,
		Orchestrator: domain.ActorAggregate{Actor: domain.Orchestrator(), Invocations: duUsage(run, "r")},
	}}}
	if len(outside) > 0 {
		agg.Unattributable = &domain.RunAggregate{
			Run:          domain.UnattributableRun(),
			Orchestrator: domain.ActorAggregate{Actor: domain.Orchestrator(), Invocations: duUsage(outside, "x")},
		}
	}
	report, _ := analysis.Price(agg, duTable(t), domain.DefaultAnalysisSettings(), domain.Source{})
	return report
}

func duProviders(p ...domain.ProviderID) []domain.ProviderID { return p }

func TestDurationNames_TextReport(t *testing.T) {
	cases := []struct {
		name         string
		run, outside []domain.ProviderID
		want         string
	}{
		{"one provider", duProviders("openai"), nil, "assumed 30m tier"},
		{"mix in one run", duProviders("openai", "anthropic"), nil, "assumed 5m/30m tiers"},
		{"mix of three", duProviders("acme", "openai", "anthropic"), nil, "assumed 5m/30m/1h tiers"},
		{"unattributable adds one", duProviders("anthropic"), duProviders("openai"), "assumed 5m/30m tiers"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			out := encodeTextString(t, duReport(t, c.run, c.outside))

			noteAt := strings.LastIndex(out, "Note:")
			if noteAt < 0 || !strings.Contains(out[noteAt:], c.want) {
				t.Errorf("no note naming %q; output:\n%s", c.want, out)
			}
		})
	}
}

func TestDurationNames_TextReportOfOneProviderNamesNoOtherDuration(t *testing.T) {
	out := encodeTextString(t, duReport(t, duProviders("openai"), nil))

	if strings.Contains(out, "assumed 5m") || strings.Contains(out, "assumed 1h") {
		t.Errorf("an openai-only report names another duration; output:\n%s", out)
	}
}

func TestDurationNames_JSONReport(t *testing.T) {
	report := duReport(t, duProviders("openai", "anthropic"), duProviders("acme"))

	m := decodeReportJSON(t, report)

	run := firstRun(t, m)
	got := map[string][]string{
		"all_runs":       decodeTiers(t, "all_runs", objectAt(t, m, "all_runs")),
		"run":            decodeTiers(t, "run", objectAt(t, run, "totals")),
		"orchestrator":   decodeTiers(t, "orchestrator", objectAt(t, objectAt(t, run, "orchestrator"), "totals")),
		"unattributable": decodeTiers(t, "unattributable", objectAt(t, objectAt(t, m, "unattributable"), "totals")),
	}
	want := map[string][]string{
		"all_runs":       {"5m", "30m"},
		"run":            {"5m", "30m"},
		"orchestrator":   {"5m", "30m"},
		"unattributable": {"1h"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("assumed tiers = %v, want %v", got, want)
	}
}
