package report_test

import (
	"encoding/json"
	"testing"

	"mosaic-agent-test/internal/domain"
	"mosaic-agent-test/internal/evaluate"
	"mosaic-agent-test/internal/report"
)

// versionedRun is a verified passing run made with the given harness version.
func versionedRun(testName string, number int, harnessVersion string) report.RunReport {
	return report.RunReport{
		Key:                   domain.RunKey{RunID: "run-001", TestName: testName, RunNumber: number},
		Verdict:               domain.VerdictPass,
		ModelValidity:         domain.ModelVerified,
		SubjectModel:          "model-a",
		ObservedSubjectModels: []string{"model-a"},
		HarnessID:             "claude-code",
		HarnessVersion:        harnessVersion,
	}
}

// plannedTest is a test with the given planned count and one passing run per
// harness version.
func plannedTest(name string, planned int, versions ...string) report.TestReport {
	runs := make([]report.RunReport, 0, len(versions))
	results := make([]domain.TestResult, 0, len(versions))
	for i, version := range versions {
		run := versionedRun(name, i+1, version)
		runs = append(runs, run)
		results = append(results, domain.TestResult{
			Key: run.Key, Verdict: run.Verdict,
			ModelValidity: run.ModelValidity, ObservedSubjectModels: run.ObservedSubjectModels,
		})
	}
	return report.TestReport{
		TestName:           name,
		Layer:              domain.LayerSubagent,
		Aggregate:          evaluate.Aggregate(results, domain.RepetitionPolicy{Repetitions: planned, PassRate: 1}),
		Runs:               runs,
		PlannedRepetitions: planned,
	}
}

func buildReport(tests ...report.TestReport) report.Result {
	return report.Build("suite-under-test", fixtureStarted(), fixtureFinished(), tests, "")
}

// jsonReport renders r and returns the decoded top-level object.
func jsonReport(t *testing.T, r report.Result) map[string]any {
	t.Helper()
	data, err := renderJSON(t, r)
	if err != nil {
		t.Fatalf("RenderJSON: %v", err)
	}
	var out map[string]any
	if err := json.Unmarshal(data, &out); err != nil {
		t.Fatalf("report is not valid JSON: %v", err)
	}
	return out
}

// jsonTest returns the decoded object of the test at index i.
func jsonTest(t *testing.T, decoded map[string]any, i int) map[string]any {
	t.Helper()
	tests, ok := decoded["tests"].([]any)
	if !ok || i >= len(tests) {
		t.Fatalf("report has no test %d: %v", i, decoded["tests"])
	}
	entry, ok := tests[i].(map[string]any)
	if !ok {
		t.Fatalf("test %d is not an object: %v", i, tests[i])
	}
	return entry
}

// assertNumber checks that obj[field] is present and equals want.
func assertNumber(t *testing.T, obj map[string]any, field string, want int) {
	t.Helper()
	got, ok := obj[field].(float64)
	if !ok {
		t.Errorf("field %q is missing, want %d", field, want)
		return
	}
	if int(got) != want {
		t.Errorf("field %q = %v, want %d", field, got, want)
	}
}

// assertAbsent checks that obj has no member called field.
func assertAbsent(t *testing.T, obj map[string]any, field string) {
	t.Helper()
	if value, ok := obj[field]; ok {
		t.Errorf("field %q = %v, want it omitted", field, value)
	}
}
