package screens_test

// The TUI screens name the durations really assumed, for one provider and for a
// mix, including the runs notice that merges in unattributable usage. The
// reports are priced, not hand-built.

import (
	"strconv"
	"testing"

	"mosaic-log-analyzer/internal/analysis"
	"mosaic-log-analyzer/internal/domain"
	"mosaic-log-analyzer/internal/tui/screens"
)

func duRate(t *testing.T, s string) domain.Rate {
	t.Helper()
	r, err := domain.ParseRate(s)
	if err != nil {
		t.Fatalf("ParseRate(%q): %v", s, err)
	}
	return r
}

func duTable(t *testing.T) domain.PricingTable {
	t.Helper()
	durations := map[domain.ProviderID]domain.CacheWriteTier{"anthropic": "5m", "openai": "30m"}
	var entries []domain.ModelPricing
	for p, d := range durations {
		entries = append(entries, domain.ModelPricing{Provider: p, Model: "m", Standard: domain.RateSet{
			Input: duRate(t, "3"), CacheRead: duRate(t, "0.3"), Output: duRate(t, "15"),
			CacheWrites: domain.NewDurationRates(map[domain.CacheWriteTier]domain.Rate{d: duRate(t, "4")}),
		}})
	}
	table := domain.NewPricingTable(entries)
	for p, d := range durations {
		table = table.WithCacheWrites(domain.ProviderCacheWrites{
			Provider: p, Durations: []domain.CacheWriteTier{d}, Assumed: d,
		})
	}
	return table
}

// duUsage is one request per provider with 4,000 cache-write tokens each.
func duUsage(prefix string, providers []domain.ProviderID) []domain.InvocationUsage {
	var out []domain.InvocationUsage
	for i, p := range providers {
		out = append(out, domain.InvocationUsage{
			Provider: p, Model: "m", Harness: domain.HarnessOpenCode, RecordID: prefix + strconv.Itoa(i),
			Usage: domain.TokenUsage{
				Input: domain.Tokens(1000), CacheCreation: domain.Tokens(4000), Output: domain.Tokens(100),
			},
		})
	}
	return out
}

// duReport prices one run with an agent of type coder that made one request per
// provider in run, plus unattributable requests for the providers in outside.
func duReport(t *testing.T, run, outside []domain.ProviderID) domain.Report {
	t.Helper()
	usage := duUsage("r", run)
	actor := domain.ActorRef{Kind: domain.ActorAgentInstance, Instance: "coder#1", Type: "coder"}
	agg := domain.Aggregate{Runs: []domain.RunAggregate{{
		Run:          domain.NamedRun(runIDOne),
		Orchestrator: domain.ActorAggregate{Actor: domain.Orchestrator()},
		Agents:       []domain.ActorAggregate{{Actor: actor, Invocations: usage}},
		Activity: domain.RunActivity{Invocations: []domain.Invocation{{
			Actor: actor, State: domain.InvocationClosed, StatusCode: "SUCCESS", Usage: usage,
		}}},
	}}}
	if len(outside) > 0 {
		agg.Unattributable = &domain.RunAggregate{
			Run:          domain.UnattributableRun(),
			Orchestrator: domain.ActorAggregate{Actor: domain.Orchestrator(), Invocations: duUsage("x", outside)},
		}
	}
	report, _ := analysis.Price(agg, duTable(t), domain.DefaultAnalysisSettings(), domain.Source{})
	return report
}

var (
	duOpenAI = []domain.ProviderID{"openai"}
	duMix    = []domain.ProviderID{"openai", "anthropic"}
	du30m    = []domain.CacheWriteTier{"30m"}
	duBoth   = []domain.CacheWriteTier{"5m", "30m"}
)

func TestDurationNames_RunScreens(t *testing.T) {
	cases := []struct {
		name      string
		providers []domain.ProviderID
		tokens    int64
		tiers     []domain.CacheWriteTier
	}{
		{"one provider", duOpenAI, 4_000, du30m},
		{"mix", duMix, 8_000, duBoth},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			colourOff(t)
			run := duReport(t, c.providers, nil).Runs[0]
			label := screens.AssumedTierLabel(c.tiers)

			detail := dispatchesView(run, tableW, tallH)

			assertContains(t, detail, screens.AssumedTierNotice(c.tokens, c.tiers))
			assertContains(t, rowFor(t, detail, "coder#1"), screens.FormatAssumedTier(c.tokens, c.tiers))
			assertContains(t, typesView(run, tallH), label)
			assertContains(t, overviewView(run, tallH), label)
		})
	}
}

func TestDurationNames_RunsScreen(t *testing.T) {
	cases := []struct {
		name         string
		run, outside []domain.ProviderID
		tokens       int64
		tiers        []domain.CacheWriteTier
	}{
		{"one provider", duOpenAI, nil, 4_000, du30m},
		{"mix", duMix, nil, 8_000, duBoth},
		{"unattributable adds one", []domain.ProviderID{"anthropic"}, duOpenAI, 8_000, duBoth},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			colourOff(t)

			view := runsView(duReport(t, c.run, c.outside), tableW, tallH)

			assertContains(t, view, screens.AssumedTierNotice(c.tokens, c.tiers))
		})
	}
}
