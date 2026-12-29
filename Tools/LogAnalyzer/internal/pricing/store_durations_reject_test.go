package pricing_test

// Own-durations and mixed entries that are rejected.

import (
	"strings"
	"testing"

	"mosaic-log-analyzer/internal/domain"
)

// rejectedEntry loads one "bad" entry of provider acme next to a valid sibling
// and returns the result.
func rejectedEntry(t *testing.T, body string) tableAndFindings {
	t.Helper()
	content := providersYAML(providerYAML("acme", durations("30m")+assumed("30m"),
		indent("bad-model:\n"+indent(body, 2), 6),
		ownEntryYAML("good-model", "1", "30m", "2")))
	got := loadOne(t, content)
	requireWriteRate(t, mustLookup(t, got.table, "acme", "good-model").Standard, "30m", "2")
	return got
}

func TestDurationEntries_MixedFormsAreRejected(t *testing.T) {
	cases := map[string]string{
		"both in the standard set": `input: "1"
cache_read: "0.1"
cache_write_5m: "1"
cache_write_rates:
  30m: "2"
output: "5"
`,
		"old standard, own long context": `input: "1"
cache_read: "0.1"
cache_write_5m: "1"
cache_write_1h: "2"
output: "5"
long_context:
  threshold: 1000
  input: "2"
  cache_read: "0.2"
  cache_write_rates:
    30m: "3"
  output: "8"
`,
		"own standard, old long context": `input: "1"
cache_read: "0.1"
cache_write_rates:
  30m: "2"
output: "5"
long_context:
  threshold: 1000
  input: "2"
  cache_read: "0.2"
  cache_write_1h: "3"
  output: "8"
`,
	}
	for name, body := range cases {
		t.Run(name, func(t *testing.T) {
			got := rejectedEntry(t, body)

			requireFindings(t, got.findings, domain.FindingInvalidPricingEntry,
				parts("bad-model", "cache_write_rates"))
			detail := findingsOfKind(got.findings, domain.FindingInvalidPricingEntry)[0].Detail
			if !contains(strings.ReplaceAll(detail, "cache_write_rates", ""), "cache_write_") {
				t.Errorf("detail %q should also name the old-form key", detail)
			}
			requireMissing(t, got.table, "acme", "bad-model")
		})
	}
}

func TestDurationEntries_IncompleteOrUnusableEntriesAreRejected(t *testing.T) {
	const longBase = "input: \"1\"\ncache_read: \"0.1\"\ncache_write_rates: {}\noutput: \"5\"\nlong_context:\n"
	cases := map[string]string{
		"no input":      "cache_read: \"0.1\"\ncache_write_rates: {30m: \"2\"}\noutput: \"5\"\n",
		"no cache read": "input: \"1\"\ncache_write_rates: {30m: \"2\"}\noutput: \"5\"\n",
		"no output":     "input: \"1\"\ncache_read: \"0.1\"\ncache_write_rates: {30m: \"2\"}\n",
		"rate is not a number": "input: \"1\"\ncache_read: \"0.1\"\n" +
			"cache_write_rates: {30m: \"cheap\"}\noutput: \"5\"\n",
		"no long-context output": longBase + "  threshold: 1000\n  input: \"2\"\n  cache_read: \"0.2\"\n",
		"no long-context threshold": longBase +
			"  input: \"2\"\n  cache_read: \"0.2\"\n  output: \"8\"\n",
		"long-context rate is not a number": longBase +
			"  threshold: 1000\n  input: \"2\"\n  cache_read: \"0.2\"\n" +
			"  cache_write_rates: {30m: \"cheap\"}\n  output: \"8\"\n",
		"retired cache_write key": "input: \"1\"\ncache_read: \"0.1\"\ncache_write: \"2\"\n" +
			"cache_write_rates: {30m: \"2\"}\noutput: \"5\"\n",
	}
	for name, body := range cases {
		t.Run(name, func(t *testing.T) {
			got := rejectedEntry(t, body)

			requireFindings(t, got.findings, domain.FindingInvalidPricingEntry, parts("bad-model"))
			requireMissing(t, got.table, "acme", "bad-model")
		})
	}
}

func TestDurationEntries_RateMapInTopLevelSectionIsRejected(t *testing.T) {
	content := "models:\n" + indent(`bad-model:
  input: "1"
  cache_read: "0.1"
  cache_write_rates:
    30m: "2"
  output: "5"
`, 2) + modelEntry("good-model", "3", 2)

	got := loadOne(t, content)

	requireFindings(t, got.findings, domain.FindingInvalidPricingEntry,
		parts("bad-model", "cache_write_rates"))
	requireMissing(t, got.table, "", "bad-model")
	mustLookup(t, got.table, "", "good-model")
}

func TestDurationEntries_RejectedProjectEntryDoesNotReplaceTheGlobalOne(t *testing.T) {
	global := providersYAML(providerYAML("acme", durations("30m")+assumed("30m"),
		ownEntryYAML("m1", "7", "30m", "8")))
	project := providersYAML(providerYAML("acme", "", ownEntryYAML("m1", "0", "30m", "2")))

	got := loadLayers(t, global, project)

	requireFindings(t, got.findings, domain.FindingInvalidPricingEntry, parts("m1"))
	e := mustLookup(t, got.table, "acme", "m1")
	if e.Source != domain.LevelGlobal {
		t.Errorf("source = %v, want global", e.Source)
	}
	requireWriteRate(t, e.Standard, "30m", "8")
}
