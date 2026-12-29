package pricing_test

// Old-form files load as before; stated durations only add the hint.

import (
	"reflect"
	"testing"

	"mosaic-log-analyzer/internal/domain"
)

const compatGlobalYAML = `
models:
  top-model:
    input: "3"
    cache_read: "0.3"
    cache_write_5m: "3.75"
    cache_write_1h: "6"
    output: "15"
providers:
  anthropic:
    models:
      claude-x:
        input: "5"
        cache_read: "0.5"
        cache_write_5m: "6.25"
        cache_write_1h: "10"
        output: "25"
        long_context:
          threshold: 200000
          input: "10"
          cache_read: "1"
          cache_write_5m: "12.5"
          cache_write_1h: "20"
          output: "37.5"
`

const compatProjectYAML = `
providers:
  openai:
    models:
      gpt-x:
        input: "2"
        cache_read: "0.2"
        cache_write_5m: "2.5"
        cache_write_1h: "4"
        output: "8"
      broken-model:
        input: "2"
        cache_read: "0.2"
        cache_write_5m: "2.5"
        output: "8"
`

// compatEntries are the entries the two files above give.
func compatEntries(t *testing.T) []domain.ModelPricing {
	t.Helper()
	set := func(in, read, w5m, w1h, out string) domain.RateSet {
		return domain.RateSet{
			Input: mustRate(t, in), CacheRead: mustRate(t, read),
			CacheWrite5m: mustRate(t, w5m), CacheWrite1h: mustRate(t, w1h), Output: mustRate(t, out),
		}
	}
	return []domain.ModelPricing{
		{Model: "top-model", Standard: set("3", "0.3", "3.75", "6", "15"), Source: domain.LevelGlobal},
		{Provider: "anthropic", Model: "claude-x", Standard: set("5", "0.5", "6.25", "10", "25"),
			HasLongContext: true,
			LongContext:    domain.LongContextPricing{Threshold: 200000, Rates: set("10", "1", "12.5", "20", "37.5")},
			Source:         domain.LevelGlobal},
		asProject(domain.ModelPricing{Provider: "openai", Model: "gpt-x", Standard: set("2", "0.2", "2.5", "4", "8")}),
	}
}

func requireCompatEntries(t *testing.T, table domain.PricingTable) {
	t.Helper()
	want := compatEntries(t)
	if table.Len() != len(want) {
		t.Errorf("table has %d entries, want %d", table.Len(), len(want))
	}
	for _, w := range want {
		got := mustLookup(t, table, string(w.Provider), string(w.Model))
		if !reflect.DeepEqual(got, w) {
			t.Errorf("entry %s/%s = %+v, want %+v", w.Provider, w.Model, got, w)
		}
	}
}

func TestCompatibility_OldFormFilesLoadWithTheSameRatesAndFindings(t *testing.T) {
	got := loadLayers(t, compatGlobalYAML, compatProjectYAML)

	requireCompatEntries(t, got.table)
	if len(got.findings) != 1 {
		t.Fatalf("findings = %+v, want only the rejected entry", got.findings)
	}
	const want = "openai/broken-model: cache_write_1h"
	if f := got.findings[0]; f.Kind != domain.FindingInvalidPricingEntry || !contains(f.Detail, want) {
		t.Errorf("finding = %+v, want invalid_pricing_entry with %q", f, want)
	}
}

func TestCompatibility_StatedDurationsAddOnlyTheHint(t *testing.T) {
	settings := providersYAML(providerYAML("openai", durations("30m", "12h")+assumed("30m")))
	before := loadLayers(t, compatGlobalYAML, compatProjectYAML)
	// The durations come from the global file, so both files keep their entries.
	global := compatGlobalYAML + settings[len("providers:\n"):]

	after := loadLayers(t, global, compatProjectYAML)

	requireCompatEntries(t, after.table)
	requireFindings(t, after.findings, domain.FindingOldFormCacheWritePrice, parts("openai", "gpt-x"))
	var others []domain.Finding
	for _, f := range after.findings {
		if f.Kind != domain.FindingOldFormCacheWritePrice {
			others = append(others, f)
		}
	}
	if len(others) != len(before.findings) || others[0].Detail != before.findings[0].Detail {
		t.Errorf("other findings = %+v, want those of the file without durations %+v", others, before.findings)
	}
}
