package savedsuite_test

import (
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"mosaic-agent-test/internal/domain"
	"mosaic-agent-test/internal/savedsuite"
	"mosaic-agent-test/internal/suitecheck"
)

var baseTime = time.Date(2026, 3, 1, 10, 0, 0, 0, time.UTC)

func itoa(n int) string { return strconv.Itoa(n) }

func newTestPlan(id string, repetitions int) savedsuite.TestPlan {
	reps, rate := repetitions, 0.8
	return savedsuite.TestPlan{
		Test:        suitecheck.Test{ID: id, Version: 2, Fingerprint: "fp-" + id, Repetitions: repetitions},
		NumericID:   len(id),
		Description: "description of " + id,
		Layer:       domain.LayerSubagent,
		Settings:    domain.RunSettings{Repetitions: &reps, PassRate: &rate},
	}
}

func newTestHeader(plans ...savedsuite.TestPlan) savedsuite.Header {
	return savedsuite.Header{
		SuiteID:   "example-suite",
		StartedAt: baseTime,
		Subject: suitecheck.Subject{
			Agents:    map[string]string{"writer": "agent-fp"},
			Model:     "model-a",
			HarnessID: "harness-a",
		},
		Tests: plans,
		Inputs: savedsuite.Inputs{
			SuitePath:     "/suites/example.yaml",
			FixtureRoot:   "/suites/fixtures",
			CatalogFolder: "/catalog",
		},
		WorkspaceRoot:     "/work",
		Retention:         domain.RetainOnFailure,
		MaxConcurrentRuns: 4,
		Block:             domain.BlockSettings{FailedLaunches: 5, LongestWait: 30 * time.Minute, Tries: 15},
	}
}

func newTestRepetition(testID string, number int) domain.RepetitionResult {
	return domain.RepetitionResult{
		TestID: testID,
		Number: number,
		Attempts: []domain.TestResult{{
			Key:     domain.RunKey{RunID: "run-" + testID + "-" + time.Duration(number).String(), TestName: testID, RunNumber: number},
			Verdict: domain.VerdictPass,
		}},
		FinishedAt: baseTime.Add(time.Duration(number) * time.Minute),
	}
}

func newTestStore(t *testing.T) (*savedsuite.Store, string) {
	t.Helper()
	root := filepath.Join(t.TempDir(), "saved")
	return savedsuite.NewStore(root), root
}

// newTestSuite creates one saved suite and closes it at the end of the test.
func newTestSuite(t *testing.T, store *savedsuite.Store, header savedsuite.Header) (*savedsuite.Handle, string) {
	t.Helper()
	handles, err := store.Create([]savedsuite.Header{header})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if len(handles) != 1 {
		t.Fatalf("Create returned %d handles, want 1", len(handles))
	}
	t.Cleanup(func() { _ = handles[0].Close() })
	return handles[0], handles[0].Suite().Header.ID
}

func saveRepetitions(t *testing.T, h *savedsuite.Handle, reps ...domain.RepetitionResult) {
	t.Helper()
	for _, r := range reps {
		if err := h.SaveRepetition(r); err != nil {
			t.Fatalf("SaveRepetition(%s #%d): %v", r.TestID, r.Number, err)
		}
	}
}

func closeHandle(t *testing.T, h *savedsuite.Handle) {
	t.Helper()
	if err := h.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
}

func loadSuite(t *testing.T, store *savedsuite.Store, id string) savedsuite.Suite {
	t.Helper()
	s, err := store.Load(id)
	if err != nil {
		t.Fatalf("Load(%s): %v", id, err)
	}
	return s
}

// repetitionNames lists the saved repetitions as "test#number", in order.
func repetitionNames(reps []domain.RepetitionResult) []string {
	names := []string{}
	for _, r := range reps {
		names = append(names, r.TestID+"#"+itoa(r.Number))
	}
	return names
}

// snapshotTree returns the content of every file below dir by relative path.
func snapshotTree(t *testing.T, dir string) map[string]string {
	t.Helper()
	files := map[string]string{}
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return nil // a held lock file may refuse reading; it is not saved data
		}
		rel, err := filepath.Rel(dir, path)
		if err != nil {
			return err
		}
		files[filepath.ToSlash(rel)] = string(data)
		return nil
	})
	if err != nil {
		t.Fatalf("snapshot %s: %v", dir, err)
	}
	return files
}
