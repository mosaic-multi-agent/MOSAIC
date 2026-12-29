package pricing_test

// Builders and assertions for the tests of what saving an entry writes.

import (
	"context"
	"reflect"
	"sort"
	"strings"
	"testing"

	"github.com/goccy/go-yaml"

	"mosaic-log-analyzer/internal/domain"
)

// ownSet returns an own-durations rate set; writes holds "duration", "rate" pairs.
func ownSet(t *testing.T, input string, writes ...string) domain.RateSet {
	t.Helper()
	rates := map[domain.CacheWriteTier]domain.Rate{}
	for i := 0; i+1 < len(writes); i += 2 {
		rates[domain.CacheWriteTier(writes[i])] = mustRate(t, writes[i+1])
	}
	return domain.RateSet{
		Input:       mustRate(t, input),
		CacheRead:   mustRate(t, "0.10"),
		Output:      mustRate(t, "5.00"),
		CacheWrites: domain.NewDurationRates(rates),
	}
}

func ownEntry(t *testing.T, provider, model string, writes ...string) domain.ModelPricing {
	t.Helper()
	return domain.ModelPricing{
		Provider: domain.ProviderID(provider),
		Model:    domain.ModelID(model),
		Standard: ownSet(t, "2.00", writes...),
	}
}

// ownLongEntry is ownEntry with a long-context tier.
func ownLongEntry(t *testing.T, provider, model string, standard, long []string) domain.ModelPricing {
	t.Helper()
	e := ownEntry(t, provider, model, standard...)
	e.HasLongContext = true
	e.LongContext = domain.LongContextPricing{Threshold: 272001, Rates: ownSet(t, "4.00", long...)}
	return e
}

func oldEntry(t *testing.T, provider, model string) domain.ModelPricing {
	t.Helper()
	e := newMinimalEntry(t, domain.ModelID(model))
	e.Provider = domain.ProviderID(provider)
	return e
}

func mustPut(t *testing.T, l layered, level domain.ConfigLevel, entry domain.ModelPricing) {
	t.Helper()
	if _, err := l.store.Put(context.Background(), level, entry); err != nil {
		t.Fatalf("Put %s/%s: %v", entry.Provider, entry.Model, err)
	}
}

// requireLoadsAs fails unless the table holds want, loaded from level.
func requireLoadsAs(t *testing.T, table domain.PricingTable, level domain.ConfigLevel, want domain.ModelPricing) {
	t.Helper()
	want.Source = level
	got := mustLookup(t, table, string(want.Provider), string(want.Model))
	if !reflect.DeepEqual(got, want) {
		t.Errorf("loaded %s/%s = %s, want %s", want.Provider, want.Model, describe(got), describe(want))
	}
}

// describe prints an entry including its duration rates.
func describe(p domain.ModelPricing) string {
	set := func(r domain.RateSet) string {
		var sb strings.Builder
		for _, d := range r.CacheWrites.Durations() {
			rate, _ := r.CacheWrites.Rate(d)
			sb.WriteString(string(d) + "=" + rate.String() + " ")
		}
		return "in=" + r.Input.String() + " 5m=" + r.CacheWrite5m.String() + " 1h=" + r.CacheWrite1h.String() +
			" own=" + map[bool]string{true: "{" + sb.String() + "}", false: "no"}[r.CacheWrites != nil]
	}
	out := "[standard " + set(p.Standard)
	if p.HasLongContext {
		out += "; long " + set(p.LongContext.Rates)
	}
	return out + "; source " + p.Source.String() + "]"
}

// fileDoc parses a pricing file into generic maps.
func fileDoc(t *testing.T, path string) map[string]any {
	t.Helper()
	var doc map[string]any
	if err := yaml.Unmarshal([]byte(readFile(t, path)), &doc); err != nil {
		t.Fatalf("parse %s: %v", path, err)
	}
	return doc
}

// child returns the mapping under key, nil when absent.
func child(m map[string]any, key string) map[string]any {
	out, _ := m[key].(map[string]any)
	return out
}

// fileProvider returns a provider section of the file, failing when it is absent.
func fileProvider(t *testing.T, path, provider string) map[string]any {
	t.Helper()
	section := child(child(fileDoc(t, path), "providers"), provider)
	if section == nil {
		t.Fatalf("%s has no provider section %q:\n%s", path, provider, readFile(t, path))
	}
	return section
}

// fileModel returns an entry as written; provider "" is the top-level section.
func fileModel(t *testing.T, path, provider, model string) map[string]any {
	t.Helper()
	models := child(fileDoc(t, path), "models")
	if provider != "" {
		models = child(fileProvider(t, path, provider), "models")
	}
	entry := child(models, model)
	if entry == nil {
		t.Fatalf("%s has no entry %q/%q:\n%s", path, provider, model, readFile(t, path))
	}
	return entry
}

func sortedKeys(m map[string]any) string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return strings.Join(keys, ",")
}

const (
	ownFormKeys = "cache_read,cache_write_rates,input,output"
	oldFormKeys = "cache_read,cache_write_1h,cache_write_5m,input,output"
)

// requireKeys fails unless the mapping has exactly the comma-joined sorted keys.
func requireKeys(t *testing.T, label string, m map[string]any, want string) {
	t.Helper()
	if got := sortedKeys(m); got != want {
		t.Errorf("%s keys = %q, want %q", label, got, want)
	}
}

// requireFileDurations checks the provider's settings as written; assumedName ""
// means the file must state none.
func requireFileDurations(t *testing.T, path, provider, assumedName string, names ...string) {
	t.Helper()
	section := fileProvider(t, path, provider)
	var got []string
	list, _ := section["cache_write_durations"].([]any)
	for _, v := range list {
		s, _ := v.(string)
		got = append(got, s)
	}
	if strings.Join(got, ",") != strings.Join(names, ",") {
		t.Errorf("%s cache_write_durations = %v, want %v", path, got, names)
	}
	stated, has := section["assumed_cache_write_duration"]
	if assumedName == "" {
		if has {
			t.Errorf("%s states assumed_cache_write_duration %v, want none", path, stated)
		}
	} else if stated != assumedName {
		t.Errorf("%s assumed_cache_write_duration = %v, want %q", path, stated, assumedName)
	}
}
