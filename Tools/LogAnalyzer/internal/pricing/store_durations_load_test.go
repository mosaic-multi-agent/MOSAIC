package pricing_test

// Loading a provider's cache-write durations, assumed duration and rates.

import (
	"testing"

	"mosaic-log-analyzer/internal/domain"
)

const openAIDurationsYAML = `
providers:
  openai:
    cache_write_durations: ["30m", "12h"]
    assumed_cache_write_duration: "30m"
    models:
      example-model:
        input: "2"
        cache_read: "0.1"
        cache_write_rates:
          30m: "2.5"
          12h: "5"
        output: "10"
        long_context:
          threshold: 272001
          input: "4"
          cache_read: "0.2"
          cache_write_rates:
            30m: "6"
            12h: "11"
          output: "15"
`

func TestLoadDurations_ProviderDurationsAndAssumedDurationAreHeld(t *testing.T) {
	got := loadOne(t, openAIDurationsYAML)

	requireNoFindings(t, got.findings)
	requireDurations(t, got.table, "openai", "30m", "30m", "12h")
}

func TestLoadDurations_StandardRatesByDuration(t *testing.T) {
	got := loadOne(t, openAIDurationsYAML)

	e := mustLookup(t, got.table, "openai", "example-model")
	if !e.UsesOwnDurations() {
		t.Fatal("entry should be in the own-durations form")
	}
	requireWriteRate(t, e.Standard, "30m", "2.5")
	requireWriteRate(t, e.Standard, "12h", "5")
	requireNoWriteRate(t, e.Standard, "1h")
	if e.Standard.Input != mustRate(t, "2") || e.Standard.CacheRead != mustRate(t, "0.1") ||
		e.Standard.Output != mustRate(t, "10") {
		t.Errorf("standard input/cache read/output = %+v", e.Standard)
	}
}

func TestLoadDurations_LongContextRatesByDuration(t *testing.T) {
	got := loadOne(t, openAIDurationsYAML)

	e := mustLookup(t, got.table, "openai", "example-model")
	if !e.HasLongContext || e.LongContext.Threshold != 272001 {
		t.Fatalf("long context = %v, threshold %d", e.HasLongContext, e.LongContext.Threshold)
	}
	requireWriteRate(t, e.LongContext.Rates, "30m", "6")
	requireWriteRate(t, e.LongContext.Rates, "12h", "11")
	if e.LongContext.Rates.Input != mustRate(t, "4") || e.LongContext.Rates.Output != mustRate(t, "15") {
		t.Errorf("long-context rates = %+v", e.LongContext.Rates)
	}
}

func TestLoadDurations_ProviderWithDurationsUnknownToTheCodeLoads(t *testing.T) {
	content := providersYAML(providerYAML("acme-cloud", durations("90s", "7d")+assumed("7d"),
		ownEntryYAML("m1", "1", "90s", "1.5", "7d", "4")))

	got := loadOne(t, content)

	requireNoFindings(t, got.findings)
	requireDurations(t, got.table, "acme-cloud", "7d", "90s", "7d")
	e := mustLookup(t, got.table, "acme-cloud", "m1")
	requireWriteRate(t, e.Standard, "90s", "1.5")
	requireWriteRate(t, e.Standard, "7d", "4")
}

func TestLoadDurations_StatedOrderIsKeptAndRepeatedNamesCountOnce(t *testing.T) {
	content := providersYAML(providerYAML("acme", durations("12h", "30m", "12h")+assumed("30m")))

	got := loadOne(t, content)

	requireDurations(t, got.table, "acme", "30m", "12h", "30m")
}

func TestLoadDurations_EntriesOfOtherProvidersHaveNoDurations(t *testing.T) {
	content := providersYAML(
		providerYAML("acme", durations("30m")+assumed("30m")),
		providerYAML("plain", "", oldEntryYAML("m1", "1")))

	got := loadOne(t, content)

	requireDurations(t, got.table, "acme", "30m", "30m")
	if w, found := got.table.CacheWritesFor("plain"); found {
		t.Errorf("plain has durations %+v, want none", w)
	}
}

func TestLoadDurations_MissingDurationRateLoadsAndIsNotZero(t *testing.T) {
	content := providersYAML(providerYAML("acme", durations("30m", "12h")+assumed("30m"),
		ownEntryYAML("missing", "1", "30m", "2"),
		ownEntryYAML("empty", "1", "30m", "2", "12h", ""),
		ownEntryYAML("free", "1", "30m", "2", "12h", "0"),
		ownEntryYAML("none", "1")))

	got := loadOne(t, content)

	requireNoFindings(t, got.findings)
	requireNoWriteRate(t, mustLookup(t, got.table, "acme", "missing").Standard, "12h")
	requireNoWriteRate(t, mustLookup(t, got.table, "acme", "empty").Standard, "12h")
	requireWriteRate(t, mustLookup(t, got.table, "acme", "free").Standard, "12h", "0")
	none := mustLookup(t, got.table, "acme", "none")
	if !none.UsesOwnDurations() {
		t.Error("an empty rate map still makes the entry own-durations")
	}
	requireNoWriteRate(t, none.Standard, "30m")
}

func TestLoadDurations_LongContextWithoutRateMapLoadsAsOwnDurations(t *testing.T) {
	content := providersYAML(providerYAML("acme", durations("30m")+assumed("30m"),
		ownEntryYAML("m1", "1", "30m", "2")+indent(`long_context:
  threshold: 1000
  input: "2"
  cache_read: "0.2"
  output: "8"
`, 8)))

	got := loadOne(t, content)

	requireNoFindings(t, got.findings)
	e := mustLookup(t, got.table, "acme", "m1")
	if !e.HasLongContext || e.LongContext.Rates.CacheWrites == nil {
		t.Fatalf("long context = %+v, want an own-durations set", e.LongContext)
	}
	requireNoWriteRate(t, e.LongContext.Rates, "30m")
}

func TestLoadDurations_OwnFormOnlyInLongContextIsOwnDurations(t *testing.T) {
	content := providersYAML(providerYAML("acme", durations("30m")+assumed("30m"),
		indent(`m1:
  input: "1"
  cache_read: "0.1"
  output: "5"
  long_context:
    threshold: 1000
    input: "2"
    cache_read: "0.2"
    cache_write_rates:
      30m: "3"
    output: "8"
`, 6)))

	got := loadOne(t, content)

	requireNoFindings(t, got.findings)
	e := mustLookup(t, got.table, "acme", "m1")
	if !e.UsesOwnDurations() {
		t.Fatal("entry should be own-durations")
	}
	requireNoWriteRate(t, e.Standard, "30m")
	requireWriteRate(t, e.LongContext.Rates, "30m", "3")
}

func TestLoadDurations_InvalidDurationNameIsReportedAndSkipped(t *testing.T) {
	content := providersYAML(providerYAML("acme", durations("30m", "half-hour")+assumed("30m"),
		ownEntryYAML("m1", "1", "30m", "2")))

	got := loadOne(t, content)

	requireFindings(t, got.findings, domain.FindingInvalidPricingEntry, parts("acme", "half-hour"))
	requireDurations(t, got.table, "acme", "30m", "30m")
}

func TestLoadDurations_ListWithoutAnyValidNameCountsAsNotStated(t *testing.T) {
	global := providersYAML(providerYAML("acme", durations("30m")+assumed("30m")))
	project := providersYAML(providerYAML("acme", durations("0m")))

	got := loadLayers(t, global, project)

	requireFindings(t, got.findings, domain.FindingInvalidPricingEntry, parts("acme", "0m"))
	requireDurations(t, got.table, "acme", "30m", "30m")
}

func TestLoadDurations_DurationListOfTheWrongShapeIsAnError(t *testing.T) {
	_, err := loadFrom(t, providersYAML(providerYAML("acme", "cache_write_durations: \"30m\"\n")))

	if err == nil {
		t.Fatal("Load = nil error, want a parse error")
	}
}
