package resultsummary_test

// Tests that after a newer report of a saved suite replaced the earlier one,
// the summaries count every repetition once.

import (
	"encoding/json"
	"os"
	"strings"
	"testing"

	"mosaic-agent-test/internal/resultstore"
)

func (f *fakeFS) Rename(oldPath, newPath string) error {
	data, ok := f.files[oldPath]
	if !ok {
		return &os.PathError{Op: "rename", Path: oldPath, Err: os.ErrNotExist}
	}
	delete(f.files, oldPath)
	f.files[newPath] = data
	return nil
}

func (f *fakeFS) Remove(path string) error {
	if _, ok := f.files[path]; !ok {
		return &os.PathError{Op: "remove", Path: path, Err: os.ErrNotExist}
	}
	delete(f.files, path)
	return nil
}

// newTestSavedReport is a report of one saved suite with one test of the
// given number of passed and failed repetitions.
func newTestSavedReport(t *testing.T, startedAt, finishedAt string, passed, failed int) []byte {
	t.Helper()
	const model = "github-copilot/claude-sonnet-4.6"
	var runs []any
	for i := 0; i < passed+failed; i++ {
		verdict := "pass"
		if i >= passed {
			verdict = "fail"
		}
		runs = append(runs, map[string]any{
			"subject_version": "v3.0.0", "subject_model": model,
			"observed_subject_models": []string{model}, "harness_id": "claude-code",
			"verdict": verdict, "termination_reason": "completed", "conditions": []any{},
		})
	}
	data, err := json.Marshal(map[string]any{
		"schema_version": "1", "suite_id": "observed-suite", "saved_suite_id": "saved-a",
		"started_at": startedAt, "finished_at": finishedAt,
		"tests": []any{map[string]any{
			"test_name": "replaced-test", "test_id": 1, "runs": runs,
			"aggregate": map[string]any{"verdict": "pass", "counted": passed + failed, "passed": passed},
		}},
	})
	if err != nil {
		t.Fatalf("newTestSavedReport: %v", err)
	}
	return data
}

func TestStoreAndGenerate_ReplacedReport_CountsEveryRepetitionOnce(t *testing.T) {
	// The newer report holds the two repetitions of the earlier one and two more.
	older := newTestSavedReport(t, "2026-10-01T12:00:00Z", "2026-10-01T12:05:00Z", 2, 0)
	newer := newTestSavedReport(t, "2026-10-01T13:00:00Z", "2026-10-01T13:05:00Z", 4, 0)
	fs := newFakeFS()
	fs.files["/input/older.json"] = older
	fs.files["/input/newer.json"] = newer
	for _, input := range []string{"/input/older.json", "/input/newer.json"} {
		if _, err := resultstore.Store(fs, resultstore.StoreRequest{
			TestResultsRoot: "/TestResults", ReportFiles: []string{input},
		}); err != nil {
			t.Fatalf("Store %s: %v", input, err)
		}
	}

	text := generatedSummaryText(t, fs,
		"/TestResults/Orchestrator/v3.0.0/user-summary.md",
		"/TestResults/Orchestrator/v3.0.0/internal-summary.md")

	if !strings.Contains(text, "**Reports:** 1") {
		t.Errorf("summaries count more than one report:\n%s", text)
	}
	if !strings.Contains(text, "| observed-suite | claude-code | 4 | 100%") {
		t.Errorf("summaries do not count the four repetitions once:\n%s", text)
	}
}
