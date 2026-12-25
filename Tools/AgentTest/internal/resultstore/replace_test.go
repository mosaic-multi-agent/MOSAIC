package resultstore_test

// Tests that a new report of a saved suite replaces the stored earlier report
// of the same saved suite, and that no other report is replaced.

import (
	"fmt"
	"slices"
	"sort"
	"testing"
	"time"

	"mosaic-agent-test/internal/resultstore"
)

// newTestSavedReport is a report of saved suite id that started at the given number
// of hours after baseStart.
func newTestSavedReport(t *testing.T, id string, hours int) []byte {
	t.Helper()
	return newTestReport(t, reportSpec{savedID: id, started: baseStart.Add(time.Duration(hours) * time.Hour)})
}

// storeInto places the reports in an input folder and stores them in order.
func storeInto(t *testing.T, tree *memTree, reports ...[]byte) resultstore.StoreResult {
	t.Helper()
	var files []string
	for i, data := range reports {
		p := fmt.Sprintf("/input/%d-%d.json", len(tree.files), i)
		tree.seed(p, data)
		files = append(files, p)
	}
	result, err := resultstore.Store(tree, resultstore.StoreRequest{TestResultsRoot: refusalRoot, ReportFiles: files})
	if err != nil {
		t.Fatalf("Store: %v", err)
	}
	return result
}

func assertStored(t *testing.T, tree *memTree, want ...[]byte) {
	t.Helper()
	stored := tree.reportFiles(refusalRoot)
	if len(stored) != len(want) {
		t.Fatalf("got %d stored reports, want %d: %v", len(stored), len(want), keys(stored))
	}
	for _, w := range want {
		found := false
		for _, got := range stored {
			found = found || got == string(w)
		}
		if !found {
			t.Errorf("report missing from the results tree: %s", w)
		}
	}
}

func keys(m map[string]string) []string {
	var out []string
	for k := range m {
		out = append(out, k)
	}
	return out
}

func TestStore_NewerReportOfSameSavedSuite_ReplacesStoredOne(t *testing.T) {
	older := newTestSavedReport(t, "saved-a", 0)
	newerSameName := newTestReport(t, reportSpec{savedID: "saved-a", finished: baseStart.Add(3 * time.Hour)})
	otherVersion := newTestReport(t, reportSpec{
		savedID: "saved-a", started: baseStart.Add(time.Hour),
		tests: [][]testRun{{newTestRun(withField("subject_version", "v4.0.0"))}},
	})
	sameFinish := newTestReport(t, reportSpec{
		savedID: "saved-a", started: baseStart.Add(-time.Hour), finished: baseStart.Add(5 * time.Minute),
	})
	cases := []struct {
		name  string
		newer []byte
	}{
		{"other file name", newTestSavedReport(t, "saved-a", 1)},
		{"same file name", newerSameName},
		{"other version folder", otherVersion},
		{"not finished before the stored one", sameFinish},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			tree := newTestTree()
			first := storeInto(t, tree, older)

			result := storeInto(t, tree, tc.newer)

			if result.Stored != 1 || result.Replaced != 1 || result.SkippedDuplicate != 0 {
				t.Errorf("Stored=%d Replaced=%d duplicates=%d, want 1, 1, 0", result.Stored, result.Replaced, result.SkippedDuplicate)
			}
			replaced := result.Reports[0].ReplacedPaths
			if len(replaced) != 1 || clean(replaced[0]) != clean(first.Reports[0].TargetPath) {
				t.Errorf("ReplacedPaths = %v, want [%s]", replaced, first.Reports[0].TargetPath)
			}
			assertStored(t, tree, tc.newer)
		})
	}
}

func TestStore_OlderReportOfSameSavedSuite_IsSkippedAsOutdated(t *testing.T) {
	newer := newTestSavedReport(t, "saved-a", 2)
	for name, older := range map[string][]byte{
		"other file name": newTestSavedReport(t, "saved-a", 0),
		"same file name": newTestReport(t, reportSpec{
			savedID: "saved-a", started: baseStart.Add(2 * time.Hour), finished: baseStart.Add(2*time.Hour + time.Minute),
		}),
	} {
		t.Run(name, func(t *testing.T) {
			tree := newTestTree()
			storeInto(t, tree, newer)

			result := storeInto(t, tree, older)

			if result.Stored != 0 || result.SkippedOutdated != 1 || result.Replaced != 0 {
				t.Errorf("Stored=%d outdated=%d Replaced=%d, want 0, 1, 0", result.Stored, result.SkippedOutdated, result.Replaced)
			}
			if result.Reports[0].SkipReason != resultstore.SkipOutdated {
				t.Errorf("SkipReason = %q, want %q", result.Reports[0].SkipReason, resultstore.SkipOutdated)
			}
			assertStored(t, tree, newer)
		})
	}
}

func TestStore_SeveralReportsOfOneSavedSuiteInOneCall_KeepsOnlyNewest(t *testing.T) {
	older, newer := newTestSavedReport(t, "saved-a", 0), newTestSavedReport(t, "saved-a", 1)
	for name, order := range map[string][][]byte{
		"older first": {older, newer},
		"newer first": {newer, older},
	} {
		t.Run(name, func(t *testing.T) {
			tree := newTestTree()

			storeInto(t, tree, order...)

			assertStored(t, tree, newer)
		})
	}
}

// The first case guards behaviour that already exists; the second requires the
// replaced report to be recognised as identical afterwards.
func TestStore_IdenticalSavedReport_IsDuplicate(t *testing.T) {
	older, newer := newTestSavedReport(t, "saved-a", 0), newTestSavedReport(t, "saved-a", 1)
	for name, before := range map[string][][]byte{
		"stored once":     {newer},
		"after replacing": {older, newer},
	} {
		t.Run(name, func(t *testing.T) {
			tree := newTestTree()
			for _, data := range before {
				storeInto(t, tree, data)
			}

			result := storeInto(t, tree, newer)

			if result.Stored != 0 || result.SkippedDuplicate != 1 || result.Replaced != 0 || result.SkippedOutdated != 0 {
				t.Errorf("result = %+v, want one duplicate only", result)
			}
			assertStored(t, tree, newer)
		})
	}
}

// Guards against over-replacing.
func TestStore_ReportsOfOtherOrNoSavedSuite_AreNotReplaced(t *testing.T) {
	cases := []struct {
		name             string
		storedID, nextID string
	}{
		{"another saved suite", "saved-a", "saved-b"},
		{"neither identified", "", ""},
		{"stored one not identified", "", "saved-a"},
		{"incoming one not identified", "saved-a", ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			first, second := newTestSavedReport(t, tc.storedID, 0), newTestSavedReport(t, tc.nextID, 1)
			tree := newTestTree()
			storeInto(t, tree, first)

			result := storeInto(t, tree, second)

			if result.Stored != 1 || result.Replaced != 0 {
				t.Errorf("Stored=%d Replaced=%d, want 1 and 0", result.Stored, result.Replaced)
			}
			assertStored(t, tree, first, second)
		})
	}
}

// Both reports get the same file name, so only the saved suite identification
// tells them apart.
func TestStore_SameFileNameOfOtherOrNoSavedSuite_IsNotOverwritten(t *testing.T) {
	cases := []struct {
		name             string
		storedID, nextID string
	}{
		{"another saved suite", "saved-a", "saved-b"},
		{"stored one not identified", "", "saved-a"},
		{"incoming one not identified", "saved-a", ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			first := newTestSavedReport(t, tc.storedID, 0)
			second := newTestReport(t, reportSpec{savedID: tc.nextID, finished: baseStart.Add(3 * time.Hour)})
			tree := newTestTree()
			storeInto(t, tree, first)

			result := storeInto(t, tree, second)

			if result.Stored != 0 || result.Replaced != 0 || result.SkippedDuplicate != 1 {
				t.Errorf("Stored=%d Replaced=%d duplicates=%d, want 0, 0, 1",
					result.Stored, result.Replaced, result.SkippedDuplicate)
			}
			assertStored(t, tree, first)
		})
	}
}

// Two stored reports of one saved suite are what a failed removal of the
// earlier report leaves behind.
func TestStore_SeveralStoredReportsOfOneSavedSuite_AreAllReplaced(t *testing.T) {
	first, second := newTestSavedReport(t, "saved-a", 0), newTestSavedReport(t, "saved-a", 1)
	newer := newTestSavedReport(t, "saved-a", 2)
	tree := newTestTree()
	firstPath := storeInto(t, tree, first).Reports[0].TargetPath
	secondPath := refusalRoot + "/Orchestrator/v2.9.0/left-behind--claude-code--claude-sonnet-4.6--20261001T130000.json"
	tree.seed(secondPath, second)

	result := storeInto(t, tree, newer)

	if result.Stored != 1 || result.Replaced != 2 {
		t.Errorf("Stored=%d Replaced=%d, want 1 and 2", result.Stored, result.Replaced)
	}
	var replaced []string
	for _, p := range result.Reports[0].ReplacedPaths {
		replaced = append(replaced, clean(p))
	}
	want := []string{clean(firstPath), clean(secondPath)}
	sort.Strings(replaced)
	sort.Strings(want)
	if !slices.Equal(replaced, want) {
		t.Errorf("ReplacedPaths = %v, want %v", replaced, want)
	}
	assertStored(t, tree, newer)
}

func TestStore_RefusedNewerReport_LeavesStoredOne(t *testing.T) {
	later := baseStart.Add(time.Hour)
	older := newTestSavedReport(t, "saved-a", 0)
	for name, refused := range map[string][]byte{
		"partial": newTestReport(t, reportSpec{savedID: "saved-a", started: later, partial: true, done: 1, planned: 2}),
		"unverified": newTestReport(t, reportSpec{
			savedID: "saved-a", started: later, tests: [][]testRun{{newTestRun(withObserved(otherModel))}},
		}),
	} {
		t.Run(name, func(t *testing.T) {
			tree := newTestTree()
			storeInto(t, tree, older)

			result := storeInto(t, tree, refused)

			if result.Stored != 0 || result.Replaced != 0 {
				t.Errorf("Stored=%d Replaced=%d, want 0 and 0", result.Stored, result.Replaced)
			}
			assertStored(t, tree, older)
		})
	}
}
