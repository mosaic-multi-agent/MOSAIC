package pricing_test

// Merging provider durations, assumed duration and entries across the global
// and project files.

import (
	"testing"

	"mosaic-log-analyzer/internal/domain"
)

func TestMergeDurations_DurationsAndEntriesMayBeInDifferentFiles(t *testing.T) {
	settings := providersYAML(providerYAML("acme", durations("30m")+assumed("30m")))
	entries := providersYAML(providerYAML("acme", "", ownEntryYAML("m1", "1", "30m", "2")))

	cases := map[string]struct{ global, project string }{
		"durations global, entries project": {settings, entries},
		"durations project, entries global": {entries, settings},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			got := loadLayers(t, tc.global, tc.project)

			requireNoFindings(t, got.findings)
			requireDurations(t, got.table, "acme", "30m", "30m")
			requireWriteRate(t, mustLookup(t, got.table, "acme", "m1").Standard, "30m", "2")
		})
	}
}

func TestMergeDurations_ProjectListReplacesTheGlobalListAsAWhole(t *testing.T) {
	global := providersYAML(providerYAML("acme", durations("30m", "12h")+assumed("30m"),
		ownEntryYAML("m1", "1", "30m", "2", "1h", "3")))
	project := providersYAML(providerYAML("acme", durations("30m", "1h")))

	got := loadLayers(t, global, project)

	requireNoFindings(t, got.findings)
	requireDurations(t, got.table, "acme", "30m", "30m", "1h")
	requireWriteRate(t, mustLookup(t, got.table, "acme", "m1").Standard, "1h", "3")
}

func TestMergeDurations_GlobalEntryRateOfAReplacedDurationIsUndeclared(t *testing.T) {
	global := providersYAML(providerYAML("acme", durations("30m", "12h")+assumed("30m"),
		ownEntryYAML("m1", "1", "30m", "2", "12h", "3")))
	project := providersYAML(providerYAML("acme", durations("30m")))

	got := loadLayers(t, global, project)

	requireFindings(t, got.findings, domain.FindingUndeclaredDuration, parts("acme", "m1", "12h"))
	requireNoWriteRate(t, mustLookup(t, got.table, "acme", "m1").Standard, "12h")
}

func TestMergeDurations_AssumedDurationIsTakenFromWhicheverFileStatesIt(t *testing.T) {
	both := durations("30m", "12h")
	cases := map[string]struct{ global, project, want string }{
		"only global":  {both + assumed("12h"), "", "12h"},
		"only project": {both, assumed("12h"), "12h"},
		"both":         {both + assumed("30m"), assumed("12h"), "12h"},
		"project states an empty assumed duration": {both + assumed("12h"), assumed(""), "12h"},
		"project states an empty duration list": {
			both + assumed("12h"), "cache_write_durations: []\n", "12h"},
		"project states durations only": {
			both + assumed("12h"), durations("30m", "12h"), "12h"},
		"project states the assumed duration only, global durations only": {
			both, assumed("30m"), "30m"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			project := ""
			if tc.project != "" {
				project = providersYAML(providerYAML("acme", tc.project))
			}

			got := loadLayers(t, providersYAML(providerYAML("acme", tc.global)), project)

			requireNoFindings(t, got.findings)
			requireDurations(t, got.table, "acme", tc.want, "30m", "12h")
		})
	}
}

func TestMergeDurations_GlobalAssumedDurationOutsideProjectListIsReported(t *testing.T) {
	global := providersYAML(providerYAML("acme", durations("30m", "12h")+assumed("30m")))
	project := providersYAML(providerYAML("acme", durations("7d")))

	got := loadLayers(t, global, project)

	requireFindings(t, got.findings, domain.FindingAssumedDurationMissing, parts("acme", "30m"))
	requireDurations(t, got.table, "acme", "", "7d")
}

func TestMergeDurations_InvalidProjectAssumedDurationDoesNotFallBackToGlobal(t *testing.T) {
	global := providersYAML(providerYAML("acme", durations("30m", "12h")+assumed("30m")))
	project := providersYAML(providerYAML("acme", assumed("7d")))

	got := loadLayers(t, global, project)

	requireFindings(t, got.findings, domain.FindingAssumedDurationMissing, parts("acme", "7d"))
	requireDurations(t, got.table, "acme", "", "30m", "12h")
}

func TestMergeDurations_ProjectAssumedDurationMakesAnInvalidGlobalOneHarmless(t *testing.T) {
	global := providersYAML(providerYAML("acme", durations("30m")+assumed("7d")))
	project := providersYAML(providerYAML("acme", assumed("30m")))

	got := loadLayers(t, global, project)

	requireNoFindings(t, got.findings)
	requireDurations(t, got.table, "acme", "30m", "30m")
}

func TestMergeDurations_ProjectOwnEntryReplacesGlobalOldEntryWithoutHint(t *testing.T) {
	global := providersYAML(providerYAML("acme", durations("30m")+assumed("30m"),
		oldEntryYAML("m1", "7")))
	project := providersYAML(providerYAML("acme", "", ownEntryYAML("m1", "1", "30m", "2")))

	got := loadLayers(t, global, project)

	requireNoFindings(t, got.findings)
	e := mustLookup(t, got.table, "acme", "m1")
	if !e.UsesOwnDurations() || e.Source != domain.LevelProject {
		t.Errorf("entry = %+v, want the project own-durations entry", e)
	}
	requireNoWriteRate(t, e.Standard, "5m")
}

func TestMergeDurations_ProjectOldEntryReplacesGlobalOwnEntryAndGetsTheHint(t *testing.T) {
	global := providersYAML(providerYAML("acme", durations("30m")+assumed("30m"),
		ownEntryYAML("m1", "1", "30m", "2")))
	project := providersYAML(providerYAML("acme", "", oldEntryYAML("m1", "7")))

	got := loadLayers(t, global, project)

	requireFindings(t, got.findings, domain.FindingOldFormCacheWritePrice, parts("acme", "m1"))
	e := mustLookup(t, got.table, "acme", "m1")
	if e.UsesOwnDurations() || e.Source != domain.LevelProject {
		t.Errorf("entry = %+v, want the project old-form entry", e)
	}
	requireNoWriteRate(t, e.Standard, "30m")
}

func TestMergeDurations_OtherCurrencyDropsGlobalEntriesButKeepsDurations(t *testing.T) {
	global := withCurrency("USD", providersYAML(providerYAML("acme",
		durations("30m")+assumed("30m"), oldEntryYAML("global-only", "7"))))
	project := withCurrency("EUR", providersYAML(providerYAML("acme", "",
		ownEntryYAML("m1", "1", "30m", "2"))))

	got := loadLayers(t, global, project)

	requireDurations(t, got.table, "acme", "30m", "30m")
	requireWriteRate(t, mustLookup(t, got.table, "acme", "m1").Standard, "30m", "2")
	requireMissing(t, got.table, "acme", "global-only")
	if f := findingsOfKind(got.findings, domain.FindingOldFormCacheWritePrice); len(f) != 0 {
		t.Errorf("an excluded entry must give no hint: %+v", f)
	}
}
