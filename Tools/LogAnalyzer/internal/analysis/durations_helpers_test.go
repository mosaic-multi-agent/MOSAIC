package analysis_test

// Shared builders for runs that mix providers with their own cache-write
// durations on OpenCode. Every call has 1000 input, 2000 cache-read, 400
// cache-write (no duration logged) and 100 output tokens.
//
//   - anthropic: durations 5m and 1h, assumed 5m; a call costs 6,600,000.
//   - openai: duration 30m, assumed 30m; a call costs 4,200,000.
//   - openai model without a 30m rate: a call costs 3,200,000 and is partial.
//   - acme: duration 7d with a rate, none assumed; a call costs 3,200,000 and
//     is partial.

import (
	"testing"

	"mosaic-log-analyzer/internal/analysis"
	"mosaic-log-analyzer/internal/domain"
)

const (
	pdAnthropic = domain.ProviderID("anthropic")
	pdOpenAI    = domain.ProviderID("openai")
	pdAcme      = domain.ProviderID("acme")

	pdClaude = domain.ModelID("claude-x")
	pdGPT    = domain.ModelID("gpt-x")
	pdNoRate = domain.ModelID("gpt-norate")
	pdAcmeM  = domain.ModelID("acme-x")

	pdClaudeNanos = 6_600_000
	pdGPTNanos    = 4_200_000
	pdNoRateNanos = 3_200_000
)

func pdEntry(t *testing.T, p domain.ProviderID, m domain.ModelID, in, read, out string,
	writes map[domain.CacheWriteTier]string) domain.ModelPricing {
	t.Helper()
	rates := map[domain.CacheWriteTier]domain.Rate{}
	for d, s := range writes {
		rates[d] = mustParseRateAnalyze(t, s)
	}
	return domain.ModelPricing{Provider: p, Model: m, Standard: domain.RateSet{
		Input: mustParseRateAnalyze(t, in), CacheRead: mustParseRateAnalyze(t, read),
		Output: mustParseRateAnalyze(t, out), CacheWrites: domain.NewDurationRates(rates),
	}}
}

func pdTable(t *testing.T) domain.PricingTable {
	t.Helper()
	entries := []domain.ModelPricing{
		pdEntry(t, pdAnthropic, pdClaude, "3", "0.3", "15", map[domain.CacheWriteTier]string{"5m": "3.75", "1h": "6"}),
		pdEntry(t, pdOpenAI, pdGPT, "2", "0.1", "10", map[domain.CacheWriteTier]string{"30m": "2.5"}),
		pdEntry(t, pdOpenAI, pdNoRate, "2", "0.1", "10", nil),
		pdEntry(t, pdAcme, pdAcmeM, "2", "0.1", "10", map[domain.CacheWriteTier]string{"7d": "1"}),
	}
	return domain.NewPricingTable(entries).
		WithCacheWrites(domain.ProviderCacheWrites{Provider: pdAnthropic, Durations: []domain.CacheWriteTier{"5m", "1h"}, Assumed: "5m"}).
		WithCacheWrites(domain.ProviderCacheWrites{Provider: pdOpenAI, Durations: []domain.CacheWriteTier{"30m"}, Assumed: "30m"}).
		WithCacheWrites(domain.ProviderCacheWrites{Provider: pdAcme, Durations: []domain.CacheWriteTier{"7d"}})
}

func pdCall(p domain.ProviderID, m domain.ModelID, recordID string) domain.InvocationUsage {
	u := ctxCall(recordID, 0, 1000, 2000, 400, 100)
	u.Provider, u.Model, u.Harness = p, m, domain.HarnessOpenCode
	return u
}

func pdClaudeCall(id string) domain.InvocationUsage { return pdCall(pdAnthropic, pdClaude, id) }
func pdGPTCall(id string) domain.InvocationUsage    { return pdCall(pdOpenAI, pdGPT, id) }
func pdNoRateCall(id string) domain.InvocationUsage { return pdCall(pdOpenAI, pdNoRate, id) }

func pdAgent(id domain.AgentInstanceID, typ string, usage ...domain.InvocationUsage) ctxAgent {
	return ctxAgent{id: id, typ: typ, usage: usage}
}

func pdPrice(t *testing.T, agg domain.Aggregate, setting domain.CacheWriteTier) (domain.Report, []domain.Finding) {
	t.Helper()
	settings := domain.DefaultAnalysisSettings()
	if setting != "" {
		settings = settingsWithTier(domain.HarnessOpenCode, setting)
	}
	return analysis.Price(agg, pdTable(t), settings, testSource())
}

// pdMixedRun has a Claude orchestrator and one GPT agent of type coder.
func pdMixedRun() ctxRunSpec {
	return ctxRunSpec{
		orchUsage: []domain.InvocationUsage{pdClaudeCall("o1")},
		agents:    []ctxAgent{pdAgent("coder#1", "coder", pdGPTCall("c1"))},
	}
}
