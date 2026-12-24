package resultsummary_test

// A report written while echo results still existed must stay usable: it can
// be stored, and its echo exclusions appear in the generated summaries. This
// is regression coverage; it holds before and after the echo evaluation is
// removed.

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"mosaic-agent-test/internal/resultstore"
	"mosaic-agent-test/internal/resultsummary"
)

func TestStoreAndGenerate_ReportWithEchoResults_IsStoredAndSummarised(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("..", "..", "testdata", "legacy_report", "echo_results_report.json"))
	if err != nil {
		t.Fatalf("reading the stored report: %v", err)
	}
	fs := newFakeFS()
	fs.files["/reports/echo.json"] = data

	stored, err := resultstore.Store(fs, resultstore.StoreRequest{
		TestResultsRoot: "/TestResults",
		ReportFiles:     []string{"/reports/echo.json"},
	})
	if err != nil {
		t.Fatalf("Store returned unexpected error: %v", err)
	}
	if stored.Stored != 1 {
		t.Fatalf("Stored = %d, want 1; entries = %+v", stored.Stored, stored.Reports)
	}
	// The in-memory filesystem lists only directories it has been told about.
	fs.dirs["/TestResults/Orchestrator"] = true

	if _, err := resultsummary.Generate(fs, resultsummary.SummaryRequest{TestResultsRoot: "/TestResults"}); err != nil {
		t.Fatalf("Generate returned unexpected error: %v", err)
	}

	content := readWrittenFile(t, fs, internalSummaryPath("/TestResults", "7.4.1"))
	for _, want := range []string{
		"echo-era-suite", "echo-excluded-test", "echo_mismatch",
		"invocation 2: echo mismatch", "invocation 3: echo mismatch",
	} {
		if !strings.Contains(content, want) {
			t.Errorf("internal-summary.md does not show %q:\n%s", want, content)
		}
	}
}
