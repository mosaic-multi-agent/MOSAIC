package report_test

// Tests for the subject model in the machine-readable (JSON) report, including
// the absent-model case and the extend-only schema guarantee.
//
// The JSON wire type carries "subject_model" and "stub_model" in every run
// object. When RunReport.SubjectModel is empty the wire value is "unknown";
// otherwise it is that exact string. "stub_model" is no longer filled: the key
// stays, so old readers keep working, and its value is empty.

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"mosaic-agent-test/internal/domain"
	"mosaic-agent-test/internal/report"
)

// TestRenderJSON_SubjectModelAppearsInRunReport asserts that when a RunReport
// carries a non-empty SubjectModel, the machine-readable output includes a
// "subject_model" field in the per-run object with that exact value. A reader
// of the machine-readable report must be able to attribute a result to the
// model the subject ran on.
func TestRenderJSON_SubjectModelAppearsInRunReport(t *testing.T) {
	// Arrange
	const wantModel = "claude-opus-4-5"
	result := fixtureResultWithModels(wantModel)

	// Act
	out, err := renderJSON(t, result)
	if err != nil {
		t.Fatalf("RenderJSON returned an error: %v", err)
	}

	// Assert: subject_model field present with correct value
	gotModel := decodeJSONRunSubjectModel(t, out)
	if gotModel != wantModel {
		t.Errorf("subject_model in JSON run = %q, want %q; "+
			"the machine-readable report must carry the subject model so a "+
			"result can be attributed to the model the subject ran on",
			gotModel, wantModel)
	}
}

// TestRenderJSON_AbsentSubjectModelRendersAsUnknown asserts that when a
// RunReport's SubjectModel is empty — meaning no model was recorded for this
// run — the machine-readable output carries "unknown" rather than an empty
// string. An empty string reads like a real value and must never appear.
func TestRenderJSON_AbsentSubjectModelRendersAsUnknown(t *testing.T) {
	// Arrange
	result := fixtureResultWithModels("") // no model recorded

	// Act
	out, err := renderJSON(t, result)
	if err != nil {
		t.Fatalf("RenderJSON returned an error: %v", err)
	}

	// Assert: absent subject model must render as "unknown", not as empty string
	gotModel := decodeJSONRunSubjectModel(t, out)
	if gotModel != "unknown" {
		t.Errorf("subject_model in JSON run = %q, want %q; "+
			"an absent subject model must render as 'unknown' in the JSON report, "+
			"never as an empty string that reads like a real model identifier",
			gotModel, "unknown")
	}
}

// TestRenderJSON_StubModelKeyKeptWithEmptyValue asserts that every run object
// keeps the "stub_model" key, as a string, with an empty value.
func TestRenderJSON_StubModelKeyKeptWithEmptyValue(t *testing.T) {
	for _, subject := range []string{"claude-opus-4-5", ""} {
		out, err := renderJSON(t, fixtureResultWithModels(subject))
		if err != nil {
			t.Fatalf("RenderJSON returned an error: %v", err)
		}

		if !strings.Contains(string(out), `"stub_model"`) {
			t.Errorf("subject %q: JSON output has no stub_model key", subject)
		}
		if got := decodeJSONRunStubModel(t, out); got != "" {
			t.Errorf("subject %q: stub_model = %q, want an empty value", subject, got)
		}
	}
}

// TestRenderJSON_ModelFieldsAreAdditive_ExistingRunFieldsPreserved asserts
// that adding subject_model and stub_model to the per-run shape does not
// displace or rename any field that was already present. This is the per-run
// instance of the additive-only contract that governs the entire JSON report
// schema.
func TestRenderJSON_ModelFieldsAreAdditive_ExistingRunFieldsPreserved(t *testing.T) {
	// Arrange
	result := fixtureResultWithModels("claude-opus-4-5")

	// Act
	out, err := renderJSON(t, result)
	if err != nil {
		t.Fatalf("RenderJSON returned an error: %v", err)
	}

	// Assert: well-known per-run fields from the original schema must all
	// still be present. Adding subject_model and stub_model must not rename,
	// repurpose, or remove any existing field.
	existingRunFields := []string{
		`"run"`,
		`"verdict"`,
		`"reasons"`,
		`"assertions"`,
		`"conditions"`,
		`"duration_ms"`,
		`"cost"`,
		`"negative_applied"`,
	}
	jsonStr := string(out)
	for _, field := range existingRunFields {
		if !strings.Contains(jsonStr, field) {
			t.Errorf("existing run field %s is absent from the JSON output; "+
				"adding subject_model and stub_model must be a purely additive change — "+
				"no existing field may be removed or renamed",
				field)
		}
	}
}

// --- helpers ---

// fixtureResultWithModels builds a minimal report.Result containing exactly
// one test with one run whose SubjectModel is set to the given value. It is the minimal fixture needed to exercise the model rendering path.
func fixtureResultWithModels(subjectModel string) report.Result {
	return report.Result{
		SchemaVersion: report.SchemaVersion,
		SuiteID:       "model-attribution-test-suite",
		StartedAt:     fixtureStarted(),
		FinishedAt:    fixtureFinished(),
		Tests: []report.TestReport{
			{
				TestName:      "model-attribution-test",
				Description: "models used appear in the report",
				Layer:       domain.LayerSubagent,
				Aggregate: domain.AggregateResult{
					TestName:   "model-attribution-test",
					Verdict:  domain.VerdictPass,
					Counted:  1,
					Passed:   1,
					PassRate: 1,
					TotalCost: domain.CostReport{
						TotalUSD:    0.01,
						Attribution: domain.AttributionAttributed,
					},
				},
				Runs: []report.RunReport{
					{
						Key:          domain.RunKey{RunID: "run-001", TestName: "model-attribution-test", RunNumber: 1},
						Verdict:      domain.VerdictPass,
						Duration:     1 * time.Second,
						SubjectModel: subjectModel,
						Cost: domain.CostReport{
							TotalUSD:    0.01,
							Attribution: domain.AttributionAttributed,
						},
					},
				},
			},
		},
		Counts: map[domain.Verdict]int{
			domain.VerdictPass: 1,
		},
		TotalCost: domain.CostReport{
			TotalUSD:    0.01,
			Attribution: domain.AttributionAttributed,
		},
	}
}

// decodeJSONRunSubjectModel decodes the subject_model field from the first
// run of the first test in the JSON output.
func decodeJSONRunSubjectModel(t *testing.T, data []byte) string {
	t.Helper()
	var doc struct {
		Tests []struct {
			Runs []struct {
				SubjectModel string `json:"subject_model"`
			} `json:"runs"`
		} `json:"tests"`
	}
	if err := json.Unmarshal(data, &doc); err != nil {
		t.Fatalf("decoding JSON report: %v", err)
	}
	if len(doc.Tests) == 0 || len(doc.Tests[0].Runs) == 0 {
		t.Fatal("JSON report has no tests or no runs to decode subject_model from")
	}
	return doc.Tests[0].Runs[0].SubjectModel
}

// decodeJSONRunStubModel decodes the stub_model field from the first run of
// the first test in the JSON output.
func decodeJSONRunStubModel(t *testing.T, data []byte) string {
	t.Helper()
	var doc struct {
		Tests []struct {
			Runs []struct {
				StubModel string `json:"stub_model"`
			} `json:"runs"`
		} `json:"tests"`
	}
	if err := json.Unmarshal(data, &doc); err != nil {
		t.Fatalf("decoding JSON report: %v", err)
	}
	if len(doc.Tests) == 0 || len(doc.Tests[0].Runs) == 0 {
		t.Fatal("JSON report has no tests or no runs to decode stub_model from")
	}
	return doc.Tests[0].Runs[0].StubModel
}
