package pricing_test

// Warnings about provider durations: assumed duration, the old-form hint and
// rates for durations the provider does not state.

import (
	"testing"

	"mosaic-log-analyzer/internal/domain"
)

func TestDurationWarnings_NoAssumedDurationNamesTheProviderOnce(t *testing.T) {
	content := providersYAML(providerYAML("acme", durations("30m", "12h"),
		ownEntryYAML("m1", "1", "30m", "2", "12h", "3"),
		ownEntryYAML("m2", "1", "30m", "2", "12h", "3")))

	got := loadOne(t, content)

	requireFindings(t, got.findings, domain.FindingAssumedDurationMissing, parts("acme"))
	requireDurations(t, got.table, "acme", "", "30m", "12h")
	mustLookup(t, got.table, "acme", "m1")
}

func TestDurationWarnings_AssumedDurationOutsideTheListIsReportedAndNotApplied(t *testing.T) {
	content := providersYAML(providerYAML("acme", durations("30m", "12h")+assumed("1h")))

	got := loadOne(t, content)

	requireFindings(t, got.findings, domain.FindingAssumedDurationMissing, parts("acme", "1h"))
	requireDurations(t, got.table, "acme", "", "30m", "12h")
}

func TestDurationWarnings_AssumedDurationWithoutDurationsIsReported(t *testing.T) {
	content := providersYAML(providerYAML("acme", assumed("30m"), oldEntryYAML("m1", "1")))

	got := loadOne(t, content)

	requireFindings(t, got.findings, domain.FindingAssumedDurationMissing, parts("acme", "30m"))
	if _, found := got.table.CacheWritesFor("acme"); found {
		t.Error("an assumed duration alone must not give a provider durations")
	}
	if f := findingsOfKind(got.findings, domain.FindingOldFormCacheWritePrice); len(f) != 0 {
		t.Errorf("unexpected hint: %+v", f)
	}
}

func TestDurationWarnings_OldFormEntryOfProviderWithDurationsGetsAHint(t *testing.T) {
	content := providersYAML(providerYAML("openai", durations("30m", "12h")+assumed("30m"),
		oldEntryYAML("old-one", "3"),
		ownEntryYAML("new-one", "1", "30m", "2", "12h", "3")))

	got := loadOne(t, content)

	requireFindings(t, got.findings, domain.FindingOldFormCacheWritePrice,
		parts("openai", "old-one", "30m", "12h", "cache_write_rates"))
	e := mustLookup(t, got.table, "openai", "old-one")
	if e.UsesOwnDurations() {
		t.Error("the old-form entry must stay old-form")
	}
	requireWriteRate(t, e.Standard, "5m", "1.25")
	requireWriteRate(t, e.Standard, "1h", "2.00")
}

func TestDurationWarnings_HintAppliesToAnthropicWithStatedDurations(t *testing.T) {
	content := providersYAML(providerYAML("anthropic", durations("5m", "1h")+assumed("5m"),
		oldEntryYAML("claude-x", "3")))

	got := loadOne(t, content)

	requireFindings(t, got.findings, domain.FindingOldFormCacheWritePrice, parts("anthropic", "claude-x"))
}

func TestDurationWarnings_HintOnlyForTheProviderThatStatesDurations(t *testing.T) {
	content := modelYAML("top-model", "3") + providersYAML(
		providerYAML("anthropic", "", oldEntryYAML("claude-x", "3")),
		providerYAML("acme", durations("30m")+assumed("30m"), oldEntryYAML("acme-model", "3")))

	got := loadOne(t, content)

	requireFindings(t, got.findings, domain.FindingOldFormCacheWritePrice, parts("acme", "acme-model"))
	if len(got.findings) != 1 {
		t.Errorf("findings = %+v, want only the hint", got.findings)
	}
}

func TestDurationWarnings_NoHintWithoutStatedDurations(t *testing.T) {
	content := modelYAML("top-model", "3") + providersYAML(
		providerYAML("anthropic", "", oldEntryYAML("claude-x", "3")),
		providerYAML("github-copilot", "cache_write_durations: []\n", oldEntryYAML("m1", "3")),
		providerYAML("acme", durations("30m")+assumed("30m")))

	got := loadOne(t, content)

	requireNoFindings(t, got.findings)
}

func TestDurationWarnings_OwnDurationsEntryWithFiveMinuteNamesGetsNoHint(t *testing.T) {
	content := providersYAML(providerYAML("anthropic", durations("5m", "1h")+assumed("5m"),
		ownEntryYAML("claude-x", "3", "5m", "4", "1h", "6")))

	got := loadOne(t, content)

	requireNoFindings(t, got.findings)
	requireWriteRate(t, mustLookup(t, got.table, "anthropic", "claude-x").Standard, "5m", "4")
}

func TestDurationWarnings_AreOrderedByProviderThenModelAndNameTheFile(t *testing.T) {
	l := newLayered(t)
	writeFileAt(t, l.globalFile, providersYAML(
		providerYAML("zeta", durations("30m")+assumed("30m"),
			oldEntryYAML("z2-model", "3"), oldEntryYAML("z1-model", "3")),
		providerYAML("delta", durations("30m")+assumed("30m"),
			oldEntryYAML("d2-model", "3"), oldEntryYAML("d1-model", "3"))))
	writeFileAt(t, l.projFile, providersYAML(
		providerYAML("beta", durations("30m")+assumed("30m"),
			oldEntryYAML("c-model", "3"), oldEntryYAML("b-model", "3"), oldEntryYAML("a-model", "3"))))

	got := loadFiles(t, l)

	requireFindings(t, got.findings, domain.FindingOldFormCacheWritePrice,
		parts("beta", "a-model"), parts("beta", "b-model"), parts("beta", "c-model"),
		parts("delta", "d1-model"), parts("delta", "d2-model"),
		parts("zeta", "z1-model"), parts("zeta", "z2-model"))
	hints := findingsOfKind(got.findings, domain.FindingOldFormCacheWritePrice)
	for i, want := range []string{
		l.projFile, l.projFile, l.projFile, l.globalFile, l.globalFile, l.globalFile, l.globalFile} {
		if hints[i].Path != want {
			t.Errorf("hint %d path = %q, want %q", i, hints[i].Path, want)
		}
	}
}

func TestDurationWarnings_UndeclaredRatesAreReportedPerModelAndLeftOut(t *testing.T) {
	content := providersYAML(providerYAML("acme", durations("30m")+assumed("30m"),
		ownEntryYAML("m1", "1", "30m", "2", "1h", "3", "7d", "4")))

	got := loadOne(t, content)

	requireFindings(t, got.findings, domain.FindingUndeclaredDuration, parts("acme", "m1", "1h", "7d"))
	e := mustLookup(t, got.table, "acme", "m1")
	requireWriteRate(t, e.Standard, "30m", "2")
	requireNoWriteRate(t, e.Standard, "1h")
	requireNoWriteRate(t, e.Standard, "7d")
}

func TestDurationWarnings_UndeclaredLongContextRatesAreReportedAndLeftOut(t *testing.T) {
	content := providersYAML(providerYAML("acme", durations("30m")+assumed("30m"),
		ownEntryYAML("m1", "1", "30m", "2", "1h", "3")+indent(`long_context:
  threshold: 1000
  input: "2"
  cache_read: "0.2"
  cache_write_rates:
    30m: "4"
    1h: "5"
    7d: "6"
  output: "8"
`, 8)))

	got := loadOne(t, content)

	requireFindings(t, got.findings, domain.FindingUndeclaredDuration, parts("acme", "m1", "1h", "7d"))
	if path := findingsOfKind(got.findings, domain.FindingUndeclaredDuration)[0].Path; path == "" {
		t.Error("the finding should name the file of the entry")
	}
	e := mustLookup(t, got.table, "acme", "m1")
	requireWriteRate(t, e.Standard, "30m", "2")
	requireNoWriteRate(t, e.Standard, "1h")
	requireWriteRate(t, e.LongContext.Rates, "30m", "4")
	requireNoWriteRate(t, e.LongContext.Rates, "1h")
	requireNoWriteRate(t, e.LongContext.Rates, "7d")
}

func TestDurationWarnings_UndeclaredRateFindingNamesTheFileOfTheEntry(t *testing.T) {
	l := newLayered(t)
	writeFileAt(t, l.globalFile, providersYAML(providerYAML("acme", "",
		ownEntryYAML("m1", "1", "30m", "2", "7d", "4"))))
	writeFileAt(t, l.projFile, providersYAML(
		providerYAML("acme", durations("30m")+assumed("30m"))))

	got := loadFiles(t, l)

	requireFindings(t, got.findings, domain.FindingUndeclaredDuration, parts("acme", "m1", "7d"))
	if path := findingsOfKind(got.findings, domain.FindingUndeclaredDuration)[0].Path; path != l.globalFile {
		t.Errorf("path = %q, want %q", path, l.globalFile)
	}
}

func TestDurationWarnings_HintForGlobalOldEntryWhenOnlyTheProjectStatesDurations(t *testing.T) {
	l := newLayered(t)
	writeFileAt(t, l.globalFile, providersYAML(providerYAML("acme", "", oldEntryYAML("m1", "7"))))
	writeFileAt(t, l.projFile, providersYAML(
		providerYAML("acme", durations("30m")+assumed("30m"))))

	got := loadFiles(t, l)

	requireFindings(t, got.findings, domain.FindingOldFormCacheWritePrice, parts("acme", "m1", "30m"))
	if path := findingsOfKind(got.findings, domain.FindingOldFormCacheWritePrice)[0].Path; path != l.globalFile {
		t.Errorf("path = %q, want %q", path, l.globalFile)
	}
}

func TestDurationWarnings_ProviderWithoutDurationsReportsEveryRate(t *testing.T) {
	content := providersYAML(providerYAML("acme", "",
		ownEntryYAML("m1", "1", "30m", "2", "12h", "3")))

	got := loadOne(t, content)

	requireFindings(t, got.findings, domain.FindingUndeclaredDuration, parts("acme", "m1", "30m", "12h"))
	e := mustLookup(t, got.table, "acme", "m1")
	requireNoWriteRate(t, e.Standard, "30m")
	requireNoWriteRate(t, e.Standard, "12h")
}
