package pricing_test

// Tests for saving into files that hold old-form entries, own-durations entries
// and provider durations: what is written, what stays as it was, and what the
// next load returns.

import (
	"reflect"
	"testing"

	"mosaic-log-analyzer/internal/domain"
)

var saveLevels = []domain.ConfigLevel{domain.LevelGlobal, domain.LevelProject}

// fileOf returns the pricing file of level.
func (l layered) fileOf(level domain.ConfigLevel) string {
	if level == domain.LevelGlobal {
		return l.globalFile
	}
	return l.projFile
}

// mixedDoc holds every kind of entry a save must keep.
func mixedDoc() string {
	long := "long_context:\n  threshold: 272001\n  input: \"4\"\n  cache_read: \"0.2\"\n" +
		indent(writeRatesYAML("30m", "5", "12h", "10"), 2) + "  output: \"15\"\n"
	ownWithLong := indent("own-long:\n"+indent(
		"input: \"2\"\ncache_read: \"0.1\"\n"+writeRatesYAML("30m", "2.5", "12h", "0")+"output: \"10\"\n"+long, 2), 6)
	return "currency: \"USD\"\n" +
		"models:\n" + modelEntry("plain", "1.00", 2) +
		providersYAML(
			providerYAML("openai", durations("30m", "12h")+assumed("30m"),
				ownWithLong,
				ownEntryYAML("own-gap", "2.00", "30m", "2.50"),
				oldEntryYAML("legacy", "3.00")),
			providerYAML("anthropic", "", oldEntryYAML("claude", "4.00")),
		)
}

var mixedKeys = []domain.PricingKey{
	{Model: "plain"},
	{Provider: "openai", Model: "own-long"},
	{Provider: "openai", Model: "own-gap"},
	{Provider: "openai", Model: "legacy"},
	{Provider: "anthropic", Model: "claude"},
}

func TestPut_KeepsDurationsAndEveryOtherEntryInItsOwnForm(t *testing.T) {
	saves := []struct {
		name  string
		entry func(t *testing.T) domain.ModelPricing
	}{
		{"new top-level entry", func(t *testing.T) domain.ModelPricing { return oldEntry(t, "", "added") }},
		{"new own-durations entry", func(t *testing.T) domain.ModelPricing {
			return ownEntry(t, "openai", "added", "30m", "1.00", "12h", "2.00")
		}},
		{"replacing an old-form entry", func(t *testing.T) domain.ModelPricing { return oldEntry(t, "anthropic", "claude") }},
	}
	for _, level := range saveLevels {
		for _, save := range saves {
			t.Run(level.String()+"/"+save.name, func(t *testing.T) {
				l := newLayered(t)
				path := l.fileOf(level)
				writeFileAt(t, path, mixedDoc())
				before := loadFiles(t, l)
				saved := save.entry(t)
				written := map[domain.PricingKey]map[string]any{}
				for _, k := range mixedKeys {
					written[k] = fileModel(t, path, string(k.Provider), string(k.Model))
				}

				mustPut(t, l, level, saved)
				after := loadFiles(t, l)

				requireLoadsAs(t, after.table, level, saved)
				for _, k := range mixedKeys {
					if k.Provider == saved.Provider && k.Model == saved.Model {
						continue
					}
					requireLoadsAs(t, after.table, level, mustLookup(t, before.table, string(k.Provider), string(k.Model)))
					now := fileModel(t, path, string(k.Provider), string(k.Model))
					if !reflect.DeepEqual(now, written[k]) {
						t.Errorf("%v written as %v, was %v", k, now, written[k])
					}
				}
				requireDurations(t, after.table, "openai", "30m", "30m", "12h")
				requireFileDurations(t, path, "openai", "30m", "30m", "12h")
				requireFileDurations(t, path, "anthropic", "")
			})
		}
	}
}

// An entry whose duration map is empty must not lose it, or it would be read as
// an old-form entry with missing rates.
func TestPut_KeepsAnOwnDurationsEntryWithoutAnyRate(t *testing.T) {
	l := newLayered(t)
	writeFileAt(t, l.projFile, providersYAML(providerYAML("openai", durations("30m")+assumed("30m"),
		ownEntryYAML("no-rates", "2.00"))))

	mustPut(t, l, domain.LevelProject, ownEntry(t, "openai", "added", "30m", "1.00"))

	got := loadFiles(t, l)
	requireLoadsAs(t, got.table, domain.LevelProject, ownEntry(t, "openai", "no-rates"))
}

func TestPut_OwnDurationsEntry_WritesTheDurationMapAndNoOldKeys(t *testing.T) {
	for _, level := range saveLevels {
		t.Run(level.String(), func(t *testing.T) {
			l := newLayered(t)
			path := l.fileOf(level)
			writeFileAt(t, path, providersYAML(providerYAML("openai", durations("30m", "12h")+assumed("30m"))))
			entry := ownLongEntry(t, "openai", "gpt", []string{"30m", "2.5", "12h", "5"}, []string{"30m", "5", "12h", "10"})

			mustPut(t, l, level, entry)

			written := fileModel(t, path, "openai", "gpt")
			long := child(written, "long_context")
			requireKeys(t, "entry", written, "cache_read,cache_write_rates,input,long_context,output")
			requireKeys(t, "long_context", long, "cache_read,cache_write_rates,input,output,threshold")
			requireKeys(t, "cache_write_rates", child(written, "cache_write_rates"), "12h,30m")
			requireKeys(t, "long_context cache_write_rates", child(long, "cache_write_rates"), "12h,30m")
			requireLoadsAs(t, loadFiles(t, l).table, level, entry)
		})
	}
}

func TestPut_MissingDurationRate_IsNotWrittenAndAZeroRateIs(t *testing.T) {
	cases := []struct {
		name     string
		standard []string
		long     []string
		wantStd  string
		wantLong string
	}{
		{"missing rate", []string{"30m", "2.5"}, []string{"12h", "10"}, "30m", "12h"},
		{"zero rate", []string{"30m", "0", "12h", "5"}, []string{"30m", "5", "12h", "0"}, "12h,30m", "12h,30m"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			l := newLayered(t)
			writeFileAt(t, l.projFile, providersYAML(providerYAML("openai", durations("30m", "12h")+assumed("30m"))))
			entry := ownLongEntry(t, "openai", "gpt", c.standard, c.long)

			mustPut(t, l, domain.LevelProject, entry)

			written := fileModel(t, l.projFile, "openai", "gpt")
			requireKeys(t, "standard rates", child(written, "cache_write_rates"), c.wantStd)
			requireKeys(t, "long rates", child(child(written, "long_context"), "cache_write_rates"), c.wantLong)
			got := loadFiles(t, l)
			requireLoadsAs(t, got.table, domain.LevelProject, entry)
			requireNoFindings(t, got.findings)
		})
	}
}

func TestPut_OwnDurationsEntryWithoutAnyRate_LoadsInTheOwnForm(t *testing.T) {
	l := newLayered(t)
	writeFileAt(t, l.projFile, providersYAML(providerYAML("openai", durations("30m")+assumed("30m"))))
	entry := ownLongEntry(t, "openai", "gpt", nil, nil)

	mustPut(t, l, domain.LevelProject, entry)

	requireLoadsAs(t, loadFiles(t, l).table, domain.LevelProject, entry)
}

func TestPut_ReplacingAnOldFormEntryWithTheOwnForm_RemovesTheOldKeys(t *testing.T) {
	for _, level := range saveLevels {
		t.Run(level.String(), func(t *testing.T) {
			l := newLayered(t)
			path := l.fileOf(level)
			writeFileAt(t, path, providersYAML(providerYAML("openai", durations("30m", "12h")+assumed("30m"),
				oldEntryYAML("gpt", "3.00"))))
			entry := ownEntry(t, "openai", "gpt", "30m", "2.5", "12h", "5")

			mustPut(t, l, level, entry)

			requireKeys(t, "entry", fileModel(t, path, "openai", "gpt"), ownFormKeys)
			got := loadFiles(t, l)
			requireLoadsAs(t, got.table, level, entry)
			requireNoFindings(t, got.findings)
		})
	}
}

func TestPut_ReplacingAnOwnFormEntryWithTheOldForm_RemovesTheDurationMap(t *testing.T) {
	l := newLayered(t)
	writeFileAt(t, l.projFile, providersYAML(providerYAML("openai", "", ownEntryYAML("gpt", "3.00", "30m", "1"))))
	entry := oldEntry(t, "openai", "gpt")

	mustPut(t, l, domain.LevelProject, entry)

	requireKeys(t, "entry", fileModel(t, l.projFile, "openai", "gpt"), oldFormKeys)
	requireLoadsAs(t, loadFiles(t, l).table, domain.LevelProject, entry)
}
