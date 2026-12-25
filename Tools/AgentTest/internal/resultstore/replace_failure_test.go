package resultstore_test

// Tests that replacing keeps a complete report of the saved suite on disk at
// every moment, whichever changing file operation fails.

import (
	"testing"
	"time"

	"mosaic-agent-test/internal/resultstore"
)

// maxChangingCalls is well above what storing one report needs.
const maxChangingCalls = 12

// holdsComplete looks only at the reports in the results tree, never at the
// input files.
func holdsComplete(tree *memTree, reports ...[]byte) bool {
	for _, data := range tree.reportFiles(refusalRoot) {
		for _, r := range reports {
			if data == string(r) {
				return true
			}
		}
	}
	return false
}

// replaceFailingAt stores older, then newer while the n-th changing call
// fails. It reports whether that call happened.
func replaceFailingAt(t *testing.T, n int, older, newer []byte) bool {
	t.Helper()
	tree := newTestTree()
	storeInto(t, tree, older)
	tree.seed("/input/newer.json", newer)
	tree.calls, tree.failAt = 0, n
	tree.afterChange = func() {
		if !holdsComplete(tree, older, newer) {
			t.Errorf("call %d failing: after change %d no complete report is on disk", n, tree.calls)
		}
	}

	_, err := resultstore.Store(tree, resultstore.StoreRequest{
		TestResultsRoot: refusalRoot,
		ReportFiles:     []string{"/input/newer.json"},
	})

	stored := tree.reportFiles(refusalRoot)
	olderThere := false
	for p, data := range stored {
		olderThere = olderThere || data == string(older)
		if data != string(older) && data != string(newer) {
			t.Errorf("call %d failing: %s is an incomplete report that summaries would read", n, p)
		}
	}
	if err != nil {
		if !olderThere {
			t.Errorf("call %d failing: Store failed (%v) and the earlier report is gone", n, err)
		}
		return tree.failed
	}
	if len(stored) != 1 {
		t.Errorf("call %d failing: Store succeeded with %d reports of the saved suite: %v", n, len(stored), keys(stored))
	}
	for _, data := range stored {
		if data != string(newer) {
			t.Errorf("call %d failing: Store succeeded but the newer report is not stored", n)
		}
	}
	return tree.failed
}

func TestStore_ReplacingWithFailingFileSystem_NeverLosesTheReport(t *testing.T) {
	older := newTestSavedReport(t, "saved-a", 0)
	for name, newer := range map[string][]byte{
		"other file name": newTestSavedReport(t, "saved-a", 1),
		"same file name":  newTestReport(t, reportSpec{savedID: "saved-a", finished: baseStart.Add(3 * time.Hour)}),
	} {
		t.Run(name, func(t *testing.T) {
			for n := 1; n <= maxChangingCalls; n++ {
				if !replaceFailingAt(t, n, older, newer) {
					return
				}
			}
			t.Fatalf("storing still made changing calls after %d", maxChangingCalls)
		})
	}
}

func TestStore_ReplacingWithUnreadableResultsTree_NeverAddsASecondReport(t *testing.T) {
	older, newer := newTestSavedReport(t, "saved-a", 0), newTestSavedReport(t, "saved-a", 1)
	for name, fail := range map[string]func(*memTree){
		"reading a stored report": func(m *memTree) { m.failReadBelow = refusalRoot },
		"listing a folder":        func(m *memTree) { m.failListBelow = refusalRoot },
	} {
		t.Run(name, func(t *testing.T) {
			tree := newTestTree()
			storeInto(t, tree, older)
			tree.seed("/input/newer.json", newer)
			fail(tree)

			_, err := resultstore.Store(tree, resultstore.StoreRequest{
				TestResultsRoot: refusalRoot,
				ReportFiles:     []string{"/input/newer.json"},
			})

			stored := tree.reportFiles(refusalRoot)
			if err != nil {
				assertStored(t, tree, older)
			} else if len(stored) != 1 {
				t.Errorf("Store succeeded with %d reports of the saved suite: %v", len(stored), keys(stored))
			}
		})
	}
}
