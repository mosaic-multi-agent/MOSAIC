package pricing_test

// The template's example of a provider with its own cache-write durations must
// work when a user uncomments it.

import (
	"context"
	"slices"
	"strings"
	"testing"

	"mosaic-log-analyzer/internal/domain"
	"mosaic-log-analyzer/internal/pricing"
)

const durationsExampleHeading = "# Example provider with its own cache-write durations:"

// uncommentedExample returns the block following heading, up to the next blank
// comment line, with the comment markers removed.
func uncommentedExample(t *testing.T, template, heading string) string {
	t.Helper()
	_, rest, found := strings.Cut(template, heading+"\n#\n")
	if !found {
		t.Fatalf("template has no %q", heading)
	}
	var out []string
	for _, line := range strings.Split(rest, "\n") {
		if strings.TrimSpace(line) == "#" || !strings.HasPrefix(line, "#") {
			break
		}
		out = append(out, strings.TrimPrefix(line, "# "))
	}
	return strings.Join(out, "\n") + "\n"
}

func TestTemplate_OwnDurationsExample_LoadsWhenUncommented(t *testing.T) {
	example := uncommentedExample(t, templateFromPut(t), durationsExampleHeading)
	root, path := makeRootWithConfigDir(t)
	writePricingYAML(t, path, example)

	table, findings, err := pricing.NewStore(t.TempDir(), root).Load(context.Background())

	if err != nil {
		t.Fatalf("Load of the example: %v\n%s", err, example)
	}
	if len(findings) != 0 || table.Len() != 1 {
		t.Fatalf("entries = %d, findings = %v, want one entry and no findings\n%s", table.Len(), findings, example)
	}
	writes, found := table.CacheWritesFor("openai")
	if !found || writes.Assumed != "30m" || !slices.Equal(writes.Durations, []domain.CacheWriteTier{"30m", "12h"}) {
		t.Errorf("openai cache writes = %+v (found %v)", writes, found)
	}
	entry, found := table.LookupFor("openai", "example-model")
	if !found || !entry.UsesOwnDurations() || !entry.HasLongContext {
		t.Errorf("example entry = %+v (found %v), want own durations with a long-context tier", entry, found)
	}
}
