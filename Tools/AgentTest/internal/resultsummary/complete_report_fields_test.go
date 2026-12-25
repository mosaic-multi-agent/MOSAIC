package resultsummary_test

// The report of a finished suite, with the fields that describe its progress
// and origin, is still read by storing and by summaries.

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"mosaic-agent-test/internal/domain"
	"mosaic-agent-test/internal/report"
	"mosaic-agent-test/internal/resultstore"
	"mosaic-agent-test/internal/resultsummary"
)

// renderedFinishedReport renders a finished one-test suite that was saved and
// ran under two harness versions.
func renderedFinishedReport(t *testing.T) []byte {
	t.Helper()
	runs := make([]report.RunReport, 0, 2)
	for i, version := range []string{"2.1.0", "2.2.0"} {
		runs = append(runs, report.RunReport{
			Key:                   domain.RunKey{RunID: "run-001", TestName: "test-finished", RunNumber: i + 1},
			Verdict:               domain.VerdictPass,
			ModelValidity:         domain.ModelVerified,
			SubjectModel:          currentSelectedModel,
			ObservedSubjectModels: []string{currentSelectedModel},
			SubjectVersion:        "1.0.0",
			HarnessID:             "claude-code",
			HarnessVersion:        version,
		})
	}
	started := time.Date(2026, 8, 20, 10, 0, 0, 0, time.UTC)
	result := report.Build("suite-finished", started, started.Add(time.Minute), []report.TestReport{{
		TestName: "test-finished", Layer: domain.LayerSubagent, Runs: runs, PlannedRepetitions: 2,
		Aggregate: domain.AggregateResult{
			TestName: "test-finished", Verdict: domain.VerdictPass, Counted: 2, Passed: 2, PassRate: 1,
			TotalCost: domain.CostReport{Attribution: domain.AttributionAttributed},
		},
	}}, "")
	result.SavedSuiteID = "saved-finished"

	var buf bytes.Buffer
	if err := report.RenderJSON(&buf, result); err != nil {
		t.Fatalf("RenderJSON: %v", err)
	}
	return buf.Bytes()
}

func TestFinishedReport_WithProgressAndOriginFields_IsStillReadByStoreAndSummary(t *testing.T) {
	data := renderedFinishedReport(t)

	var fields map[string]any
	if err := json.Unmarshal(data, &fields); err != nil {
		t.Fatalf("report is not valid JSON: %v", err)
	}
	for _, name := range []string{"done_repetitions", "planned_repetitions", "harness_versions", "saved_suite_id"} {
		if _, ok := fields[name]; !ok {
			t.Errorf("report has no field %q", name)
		}
	}
	if fields["schema_version"] != "1" {
		t.Errorf("schema_version = %v, want \"1\"", fields["schema_version"])
	}

	parsed, err := resultstore.ParseAndValidate(data)
	if err != nil {
		t.Fatalf("ParseAndValidate: %v", err)
	}
	if parsed.SuiteID != "suite-finished" || parsed.HarnessID != "claude-code" {
		t.Errorf("parsed suite, harness = %q, %q", parsed.SuiteID, parsed.HarnessID)
	}

	fs := newFakeFS()
	seedReport(fs, "/TestResults", "v1.0.0", "suite-finished", "claude-code", currentSelectedModel,
		"20260820T100000", data)
	if _, err := resultsummary.Generate(fs, resultsummary.SummaryRequest{TestResultsRoot: "/TestResults"}); err != nil {
		t.Fatalf("Generate: %v", err)
	}
	internal := readWrittenFile(t, fs, "/TestResults/Orchestrator/v1.0.0/internal-summary.md")
	if !strings.Contains(internal, "suite-finished") {
		t.Errorf("internal summary does not mention the suite:\n%s", internal)
	}
}
