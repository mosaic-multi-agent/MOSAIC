package pricing_test

// Fixtures and assertions for the provider cache-write duration tests.

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"mosaic-log-analyzer/internal/domain"
)

// ownEntryYAML renders one own-durations model entry under a provider's models.
// writes holds "duration", "rate" pairs.
func ownEntryYAML(model, input string, writes ...string) string {
	body := "input: \"" + input + "\"\ncache_read: \"0.10\"\noutput: \"5.00\"\n" + writeRatesYAML(writes...)
	return indent(model+":\n"+indent(body, 2), 6)
}

// writeRatesYAML renders a cache_write_rates map from "duration", "rate" pairs.
func writeRatesYAML(writes ...string) string {
	if len(writes) == 0 {
		return "cache_write_rates: {}\n"
	}
	var sb strings.Builder
	sb.WriteString("cache_write_rates:\n")
	for i := 0; i+1 < len(writes); i += 2 {
		fmt.Fprintf(&sb, "  %s: \"%s\"\n", writes[i], writes[i+1])
	}
	return sb.String()
}

// oldEntryYAML renders one old-form model entry under a provider's models.
func oldEntryYAML(model, input string) string {
	return modelEntry(model, input, 6)
}

// providerYAML renders one provider section. settings are unindented key lines
// ("" for none); entries are rendered model entries.
func providerYAML(name, settings string, entries ...string) string {
	out := "  " + name + ":\n"
	if settings != "" {
		out += indent(settings, 4)
	}
	if len(entries) > 0 {
		out += "    models:\n" + strings.Join(entries, "")
	}
	return out
}

// providersYAML renders a providers section.
func providersYAML(sections ...string) string {
	return "providers:\n" + strings.Join(sections, "")
}

// durations renders the cache_write_durations line.
func durations(names ...string) string {
	quoted := make([]string, len(names))
	for i, n := range names {
		quoted[i] = "\"" + n + "\""
	}
	return "cache_write_durations: [" + strings.Join(quoted, ", ") + "]\n"
}

// assumed renders the assumed_cache_write_duration line.
func assumed(name string) string {
	return "assumed_cache_write_duration: \"" + name + "\"\n"
}

// loadLayers writes the given global and project documents ("" writes no file)
// and loads them.
func loadLayers(t *testing.T, global, project string) tableAndFindings {
	t.Helper()
	l := newLayered(t)
	if global != "" {
		writeFileAt(t, l.globalFile, global)
	}
	if project != "" {
		writeFileAt(t, l.projFile, project)
	}
	return loadFiles(t, l)
}

// loadFiles loads the files already written into l.
func loadFiles(t *testing.T, l layered) tableAndFindings {
	t.Helper()
	table, findings, err := l.store.Load(context.Background())
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	return tableAndFindings{table: table, findings: findings}
}

// loadOne loads content as the only (project) pricing file.
func loadOne(t *testing.T, content string) tableAndFindings {
	t.Helper()
	got, err := loadFrom(t, content)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	return got
}

func findingsOfKind(findings []domain.Finding, kind domain.FindingKind) []domain.Finding {
	var out []domain.Finding
	for _, f := range findings {
		if f.Kind == kind {
			out = append(out, f)
		}
	}
	return out
}

// requireFindings fails unless there is exactly one finding of kind per entry of
// details, in order, each a warning whose Detail holds all the given parts.
func requireFindings(t *testing.T, findings []domain.Finding, kind domain.FindingKind, details ...[]string) {
	t.Helper()
	got := findingsOfKind(findings, kind)
	if len(got) != len(details) {
		t.Fatalf("%s findings = %d, want %d; all findings: %+v", kind, len(got), len(details), findings)
	}
	for i, f := range got {
		if f.Severity != domain.SeverityWarning {
			t.Errorf("%s severity = %v, want warning", kind, f.Severity)
		}
		for _, part := range details[i] {
			if !strings.Contains(f.Detail, part) {
				t.Errorf("%s detail %q should name %q", kind, f.Detail, part)
			}
		}
	}
}

// parts is the list of texts one finding detail must hold.
func parts(s ...string) []string { return s }

func requireNoFindings(t *testing.T, findings []domain.Finding) {
	t.Helper()
	if len(findings) != 0 {
		t.Fatalf("unexpected findings: %+v", findings)
	}
}

// requireDurations fails unless the table holds exactly these cache-write
// settings for the provider.
func requireDurations(t *testing.T, table domain.PricingTable, provider string, assumedName string, names ...string) {
	t.Helper()
	w, found := table.CacheWritesFor(domain.ProviderID(provider))
	if !found {
		t.Fatalf("CacheWritesFor(%q) not found", provider)
	}
	got := make([]string, len(w.Durations))
	for i, d := range w.Durations {
		got[i] = string(d)
	}
	if strings.Join(got, ",") != strings.Join(names, ",") {
		t.Errorf("%s durations = %v, want %v", provider, got, names)
	}
	if string(w.Assumed) != assumedName {
		t.Errorf("%s assumed = %q, want %q", provider, w.Assumed, assumedName)
	}
	if string(w.Provider) != provider {
		t.Errorf("settings provider = %q, want %q", w.Provider, provider)
	}
}

// requireWriteRate fails unless set has the given rate for duration d.
func requireWriteRate(t *testing.T, set domain.RateSet, d, want string) {
	t.Helper()
	got, found := set.CacheWriteRate(domain.CacheWriteTier(d))
	if !found {
		t.Errorf("no rate for %s, want %s", d, want)
		return
	}
	if got != mustRate(t, want) {
		t.Errorf("rate for %s = %d, want %s", d, got, want)
	}
}

func requireNoWriteRate(t *testing.T, set domain.RateSet, d string) {
	t.Helper()
	if got, found := set.CacheWriteRate(domain.CacheWriteTier(d)); found {
		t.Errorf("rate for %s = %d, want none", d, got)
	}
}
