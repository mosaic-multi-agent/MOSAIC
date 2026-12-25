package cli_test

// Tests that the store command shows refused partial reports with their reason
// and names every replaced report.

import (
	"strings"
	"testing"

	"mosaic-agent-test/internal/resultstore"
)

func partialAndReplacedResult() resultstore.StoreResult {
	return resultstore.StoreResult{
		Stored:         1,
		SkippedPartial: 1,
		Replaced:       2,
		Reports: []resultstore.StoredReport{
			{SourcePath: "good.json", TargetPath: "/T/good.json", ReplacedPaths: []string{"/T/old-one.json", "/T/old-two.json"}},
			{SourcePath: "bad.json", Skipped: true, SkipReason: resultstore.SkipPartial, Message: "suite is unfinished"},
		},
	}
}

func lineContaining(out, part string) string {
	for _, l := range strings.Split(out, "\n") {
		if strings.Contains(l, part) {
			return l
		}
	}
	return ""
}

func TestStoreCommand_PartialReport_IsListedAsRefusedWithReason(t *testing.T) {
	_, out := runStoreWith(t, partialAndReplacedResult())

	line := lineContaining(out, "bad.json")
	if !strings.Contains(line, "refused") || !strings.Contains(line, "suite is unfinished") {
		t.Errorf("partial report line %q must say refused and show the reason; output:\n%s", line, out)
	}
}

func TestStoreCommand_ReplacedReports_AreEachNamed(t *testing.T) {
	_, out := runStoreWith(t, partialAndReplacedResult())

	for _, path := range []string{"/T/old-one.json", "/T/old-two.json"} {
		if line := lineContaining(out, path); !strings.Contains(strings.ToLower(line), "replaced") {
			t.Errorf("no line says %s was replaced; output:\n%s", path, out)
		}
	}
}
