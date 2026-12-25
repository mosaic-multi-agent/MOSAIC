package tui

// Tests that the store-result screen shows refused partial reports with their
// reason and names every replaced report.

import (
	"strings"
	"testing"

	"mosaic-agent-test/internal/resultstore"
)

func partialAndReplacedStoreView(t *testing.T) string {
	t.Helper()
	o := newProcessOptions()
	o.Store = fakeStoreFunc(resultstore.StoreResult{
		Stored:         1,
		SkippedPartial: 1,
		Replaced:       1,
		Reports: []resultstore.StoredReport{
			{SourcePath: "/r/good.json", TargetPath: "/T/good.json", ReplacedPaths: []string{"/T/old.json"}},
			{SourcePath: "/r/bad.json", Skipped: true, SkipReason: resultstore.SkipPartial, Message: "unfinished suite"},
		},
	}, nil)
	return safeView(t, advanceToStoreResult(t, NewModel(o), "/tmp/reports"))
}

func storeViewLine(view, part string) string {
	for _, l := range strings.Split(view, "\n") {
		if strings.Contains(l, part) {
			return l
		}
	}
	return ""
}

func TestStoreFlow_Result_ShowsPartialReportAsRefused(t *testing.T) {
	view := partialAndReplacedStoreView(t)

	line := storeViewLine(view, "/r/bad.json")
	if !strings.Contains(line, "refused") || !strings.Contains(line, "unfinished suite") {
		t.Errorf("partial report line %q must say refused and show the reason; view:\n%s", line, view)
	}
}

func TestStoreFlow_Result_NamesReplacedReport(t *testing.T) {
	view := partialAndReplacedStoreView(t)

	line := storeViewLine(view, "/T/old.json")
	if !strings.Contains(strings.ToLower(line), "replaced") {
		t.Errorf("no line says /T/old.json was replaced; view:\n%s", view)
	}
}
