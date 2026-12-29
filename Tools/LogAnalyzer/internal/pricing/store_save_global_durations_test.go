package pricing_test

// Tests for saving at a level whose file does not state the provider's
// durations, and for what another project (same global folder, other project
// root) then loads.

import (
	"testing"

	"mosaic-log-analyzer/internal/domain"
	"mosaic-log-analyzer/internal/pricing"
)

// otherProject returns a store sharing l's global folder with its own project
// root, whose pricing file holds content ("" writes no file).
func otherProject(t *testing.T, l layered, content string) layered {
	t.Helper()
	other := newLayered(t)
	other.globalDir, other.globalFile = l.globalDir, l.globalFile
	other.store = pricing.NewStore(l.globalDir, other.root)
	if content != "" {
		writeFileAt(t, other.projFile, content)
	}
	return other
}

// projectStating returns layers in which only the project file has a provider
// section with the given settings; global is the global file ("" = no file).
func projectStating(t *testing.T, global, settings string) layered {
	t.Helper()
	l := newLayered(t)
	if global != "" {
		writeFileAt(t, l.globalFile, global)
	}
	writeFileAt(t, l.projFile, providersYAML(providerYAML("openai", settings)))
	return l
}

func gptEntry(t *testing.T) domain.ModelPricing {
	t.Helper()
	return ownEntry(t, "openai", "gpt", "30m", "2.5", "12h", "5")
}

func TestPutGlobal_OnlyProjectStatesDurations_EntryWorksInAnotherProject(t *testing.T) {
	globals := []struct{ name, doc string }{
		{"no global file", ""},
		{"global file without the provider", modelYAML("plain", "1.00")},
		{"global provider without durations", providersYAML(providerYAML("openai", "", oldEntryYAML("legacy", "3.00")))},
	}
	for _, g := range globals {
		t.Run(g.name, func(t *testing.T) {
			l := projectStating(t, g.doc, durations("30m", "12h")+assumed("30m"))
			entry := gptEntry(t)

			mustPut(t, l, domain.LevelGlobal, entry)

			requireFileDurations(t, l.globalFile, "openai", "30m", "30m", "12h")
			got := loadFiles(t, otherProject(t, l, ""))
			requireLoadsAs(t, got.table, domain.LevelGlobal, entry)
			requireDurations(t, got.table, "openai", "30m", "30m", "12h")
		})
	}
}

func TestPutGlobal_ExistingOldFormEntryKeepsItsFormWhenDurationsAreAdded(t *testing.T) {
	l := projectStating(t, providersYAML(providerYAML("openai", "", oldEntryYAML("legacy", "3.00"))),
		durations("30m", "12h")+assumed("30m"))
	before := loadFiles(t, l)

	mustPut(t, l, domain.LevelGlobal, gptEntry(t))

	requireKeys(t, "legacy", fileModel(t, l.globalFile, "openai", "legacy"), oldFormKeys)
	got := loadFiles(t, otherProject(t, l, ""))
	requireLoadsAs(t, got.table, domain.LevelGlobal, mustLookup(t, before.table, "openai", "legacy"))
	requireFileDurations(t, l.globalFile, "openai", "30m", "30m", "12h")
}

func TestPutGlobal_NoAssumedDurationInEffect_AddsOnlyTheDurations(t *testing.T) {
	cases := []struct{ name, settings string }{
		{"none stated", durations("30m", "12h")},
		{"stated one is not a duration of the provider", durations("30m", "12h") + assumed("5m")},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			l := projectStating(t, "", c.settings)

			mustPut(t, l, domain.LevelGlobal, gptEntry(t))

			requireFileDurations(t, l.globalFile, "openai", "", "30m", "12h")
			got := loadFiles(t, otherProject(t, l, ""))
			requireLoadsAs(t, got.table, domain.LevelGlobal, gptEntry(t))
			requireDurations(t, got.table, "openai", "", "30m", "12h")
		})
	}
}

func TestPutGlobal_WritesTheMergedDurationsWithoutInvalidOrRepeatedNames(t *testing.T) {
	l := projectStating(t, "", durations("7d", "nonsense", "7d")+assumed("7d"))
	entry := ownEntry(t, "openai", "gpt", "7d", "9")

	mustPut(t, l, domain.LevelGlobal, entry)

	requireFileDurations(t, l.globalFile, "openai", "7d", "7d")
	got := loadFiles(t, otherProject(t, l, ""))
	requireLoadsAs(t, got.table, domain.LevelGlobal, entry)
	requireNoFindings(t, got.findings)
}

func TestPutGlobal_GlobalFileAlreadyStatesAnAssumedDuration_LeavesIt(t *testing.T) {
	cases := []struct{ name, settings string }{
		{"project states another one", durations("30m", "12h") + assumed("30m")},
		{"global one is in effect", durations("30m", "12h")},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			l := projectStating(t, providersYAML(providerYAML("openai", assumed("12h"))), c.settings)

			mustPut(t, l, domain.LevelGlobal, gptEntry(t))

			requireFileDurations(t, l.globalFile, "openai", "12h", "30m", "12h")
			got := loadFiles(t, otherProject(t, l, ""))
			requireDurations(t, got.table, "openai", "12h", "30m", "12h")
		})
	}
}

func TestPutGlobal_GlobalFileAlreadyStatesDurations_ChangesNoSettings(t *testing.T) {
	cases := []struct {
		name, globalSettings, assumedInGlobal string
	}{
		{"with an assumed duration", durations("7d") + assumed("7d"), "7d"},
		{"without an assumed duration", durations("7d"), ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			l := projectStating(t, providersYAML(providerYAML("openai", c.globalSettings)),
				durations("30m", "12h")+assumed("30m"))

			mustPut(t, l, domain.LevelGlobal, gptEntry(t))

			requireFileDurations(t, l.globalFile, "openai", c.assumedInGlobal, "7d")
			requireKeys(t, "entry", fileModel(t, l.globalFile, "openai", "gpt"), ownFormKeys)
		})
	}
}

func TestPutGlobal_OtherProjectsOwnStatementsStillWin(t *testing.T) {
	l := projectStating(t, "", durations("30m", "12h")+assumed("30m"))
	mustPut(t, l, domain.LevelGlobal, gptEntry(t))
	other := otherProject(t, l, providersYAML(providerYAML("openai", assumed("12h"))))

	got := loadFiles(t, other)

	requireDurations(t, got.table, "openai", "12h", "30m", "12h")
	requireLoadsAs(t, got.table, domain.LevelGlobal, gptEntry(t))
}

func TestPutGlobal_OldFormEntry_AddsNoDurations(t *testing.T) {
	l := projectStating(t, "", durations("30m", "12h")+assumed("30m"))

	mustPut(t, l, domain.LevelGlobal, oldEntry(t, "openai", "gpt"))

	requireFileDurations(t, l.globalFile, "openai", "")
}

func TestPutProject_NeverCopiesGlobalDurations(t *testing.T) {
	l := newLayered(t)
	writeFileAt(t, l.globalFile, providersYAML(providerYAML("openai", durations("30m", "12h")+assumed("30m"))))
	before := readFile(t, l.globalFile)

	mustPut(t, l, domain.LevelProject, gptEntry(t))

	requireFileDurations(t, l.projFile, "openai", "")
	if readFile(t, l.globalFile) != before {
		t.Error("a project save must not change the global file")
	}
	requireLoadsAs(t, loadFiles(t, l).table, domain.LevelProject, gptEntry(t))
}
