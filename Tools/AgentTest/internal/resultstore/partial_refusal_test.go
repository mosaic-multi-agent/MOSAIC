package resultstore_test

// Tests that the report of an unfinished suite is refused and counted.

import (
	"strings"
	"testing"

	"mosaic-agent-test/internal/resultstore"
)

func partialSpec(tests [][]testRun) reportSpec {
	return reportSpec{partial: true, done: 13, planned: 29, tests: tests}
}

func assertRefusedAsPartial(t *testing.T, result resultstore.StoreResult, fs *fakeFS) {
	t.Helper()
	if result.Stored != 0 || result.SkippedPartial != 1 {
		t.Errorf("Stored=%d SkippedPartial=%d, want 0 and 1", result.Stored, result.SkippedPartial)
	}
	if result.SkippedUnverifiedModel != 0 || result.SkippedNonReport != 0 {
		t.Errorf("partial report counted as unverified=%d non-report=%d", result.SkippedUnverifiedModel, result.SkippedNonReport)
	}
	if len(result.Reports) != 1 {
		t.Fatalf("got %d report entries, want 1", len(result.Reports))
	}
	rep := result.Reports[0]
	if !rep.Skipped || rep.SkipReason != resultstore.SkipPartial || rep.TargetPath != "" {
		t.Errorf("entry = %+v, want skipped as partial without target", rep)
	}
	for path := range fs.files {
		if strings.HasPrefix(path, refusalRoot) {
			t.Errorf("partial report was written to %q", path)
		}
	}
}

func TestStore_PartialReport_IsRefused(t *testing.T) {
	cases := []struct {
		name  string
		tests [][]testRun
	}{
		{"with verified runs", [][]testRun{{newTestRun()}}},
		{"first test without runs", [][]testRun{{}, {newTestRun()}}},
		{"no runs at all", [][]testRun{{}}},
		{"with an unverified run", [][]testRun{{newTestRun(withObserved(otherModel))}}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			result, fs := storeOne(t, newTestReport(t, partialSpec(tc.tests)))

			assertRefusedAsPartial(t, result, fs)
		})
	}
}

func TestStore_PartialReport_MessageNamesPartialStateAndRepetitions(t *testing.T) {
	result, _ := storeOne(t, newTestReport(t, partialSpec(nil)))

	msg := strings.ToLower(result.Reports[0].Message)
	if !strings.Contains(msg, "partial") && !strings.Contains(msg, "unfinished") {
		t.Errorf("message %q does not name the partial state", msg)
	}
	if !strings.Contains(msg, "13") || !strings.Contains(msg, "29") {
		t.Errorf("message %q does not name the done (13) and planned (29) repetitions", msg)
	}
}

func TestSummaryLine_CountsPartialOutdatedAndReplaced(t *testing.T) {
	line := resultstore.StoreResult{Stored: 4, SkippedPartial: 1, SkippedOutdated: 2, Replaced: 3}.SummaryLine()

	for _, want := range []string{"Stored 4 reports", "1 partial", "2 outdated", "3 replaced", "3 skipped"} {
		if !strings.Contains(line, want) {
			t.Errorf("SummaryLine = %q, missing %q", line, want)
		}
	}
}

func TestSummaryLine_CountsReplacedWithoutAnySkip(t *testing.T) {
	line := resultstore.StoreResult{Stored: 2, Replaced: 1}.SummaryLine()

	if !strings.Contains(line, "1 replaced") {
		t.Errorf("SummaryLine = %q, missing \"1 replaced\"", line)
	}
}
