package resultstore_test

// Flexible builders for report JSON, used by the tests of the store rules.
// Fields can be left out to produce the form of older reports.

import (
	"encoding/json"
	"testing"
	"time"
)

type testRun map[string]any

type runOption func(testRun)

// newTestRun is a finished run whose observed model equals the selected one.
func newTestRun(opts ...runOption) testRun {
	run := testRun{
		"subject_version":         "v3.0.0",
		"subject_model":           selectedModel,
		"observed_subject_models": []string{selectedModel},
		"harness_id":              "claude-code",
		"verdict":                 "pass",
		"duration_ms":             1000,
		"cost":                    map[string]any{"total_usd": 0.01, "attribution": "direct"},
		"termination_reason":      "completed",
		"conditions":              []any{},
	}
	for _, opt := range opts {
		opt(run)
	}
	return run
}

func withField(key string, value any) runOption {
	return func(r testRun) { r[key] = value }
}

func withoutField(key string) runOption {
	return func(r testRun) { delete(r, key) }
}

func withObserved(models ...string) runOption {
	return withField("observed_subject_models", nonNil(models))
}

func withTermination(reason string) runOption {
	return withField("termination_reason", reason)
}

func withConditions(kinds ...string) runOption {
	conditions := []any{}
	for _, kind := range kinds {
		conditions = append(conditions, map[string]any{"kind": kind, "detail": "detail of " + kind, "count": 1})
	}
	return withField("conditions", conditions)
}

// reportSpec describes a report; the zero value of an optional field leaves
// the JSON field out.
type reportSpec struct {
	suiteID string
	savedID string
	started time.Time
	// finished defaults to five minutes after started.
	finished time.Time
	partial  bool
	done     int
	planned  int
	tests    [][]testRun
}

var baseStart = time.Date(2026, 10, 1, 12, 0, 0, 0, time.UTC)

func newTestReport(t *testing.T, spec reportSpec) []byte {
	t.Helper()
	if spec.suiteID == "" {
		spec.suiteID = "observed-suite"
	}
	if spec.started.IsZero() {
		spec.started = baseStart
	}
	if spec.finished.IsZero() {
		spec.finished = spec.started.Add(5 * time.Minute)
	}
	if spec.tests == nil {
		spec.tests = [][]testRun{{newTestRun()}}
	}
	report := map[string]any{
		"schema_version": "1",
		"suite_id":       spec.suiteID,
		"started_at":     spec.started.Format(time.RFC3339),
		"finished_at":    spec.finished.Format(time.RFC3339),
		"tests":          wireTests(spec.tests),
	}
	if spec.savedID != "" {
		report["saved_suite_id"] = spec.savedID
	}
	if spec.partial {
		report["partial"] = true
	}
	if spec.done != 0 {
		report["done_repetitions"] = spec.done
	}
	if spec.planned != 0 {
		report["planned_repetitions"] = spec.planned
	}
	data, err := json.Marshal(report)
	if err != nil {
		t.Fatalf("newTestReport: %v", err)
	}
	return data
}

func wireTests(tests [][]testRun) []any {
	out := []any{}
	for i, runs := range tests {
		wireRuns := []any{}
		for _, r := range runs {
			wireRuns = append(wireRuns, r)
		}
		out = append(out, map[string]any{
			"test_name": "claim-test",
			"test_id":   i + 1,
			"aggregate": map[string]any{"verdict": "pass", "counted": len(runs), "passed": len(runs)},
			"runs":      wireRuns,
		})
	}
	return out
}
