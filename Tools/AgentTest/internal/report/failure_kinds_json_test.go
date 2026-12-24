package report_test

// The three top-level model values of the JSON report follow the failure kinds.
// The per-run fields keep the recorded evidence.

import (
	"reflect"
	"testing"

	"mosaic-agent-test/internal/domain"
	"mosaic-agent-test/internal/report"
)

func TestRenderJSON_ModelValuesByFailureKind(t *testing.T) {
	cases := []struct {
		name           string
		tests          []report.TestReport
		wantVerdict    domain.ModelVerdict
		wantUnverified int
	}{
		{"no run started", []report.TestReport{
			failedTest("a", notStartedRun("a", 1, startCause)),
			failedTest("b", refusedRun("b", 1, refusalCause)),
		}, domain.ModelVerdictNoResult, 0},
		{"tool error only", []report.TestReport{
			failedTest("a", faultedRun("a", 1, toolFaultCause)),
		}, domain.ModelVerdictNoResult, 0},
		{"mixed with an unverified model", []report.TestReport{
			failedTest("a", refusedRun("a", 1, refusalCause)),
			failedTest("b", mismatchingRun("b", 1)),
		}, domain.ModelVerdictUnverified, 1},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			defer failOnPanic(t)
			doc := decodeReportDoc(t, buildSuite("s", tc.tests...))

			if got := doc["model_verdict"]; got != string(tc.wantVerdict) {
				t.Errorf("model_verdict = %v, want %q", got, tc.wantVerdict)
			}
			if got := doc["model_label"]; got != "" {
				t.Errorf("model_label = %v, want empty", got)
			}
			if got := doc["unverified_runs"]; got != float64(tc.wantUnverified) {
				t.Errorf("unverified_runs = %v, want %d", got, tc.wantUnverified)
			}
		})
	}
}

func TestRenderJSON_NotStartedRun_KeepsTheRecordedEvidence(t *testing.T) {
	defer failOnPanic(t)
	doc := decodeReportDoc(t, buildSuite("s", failedTest("t", refusedRun("t", 1, refusalCause))))

	if got := doc["model_verdict"]; got != string(domain.ModelVerdictNoResult) {
		t.Errorf("model_verdict = %v, want %q", got, domain.ModelVerdictNoResult)
	}
	wantReasons := []any{string(domain.ReasonInfrastructure), string(domain.ReasonModelUnverified)}
	if got := runDocs(t, doc)[0]["reasons"]; !reflect.DeepEqual(got, wantReasons) {
		t.Errorf("run reasons = %v, want the recorded %v", got, wantReasons)
	}
}

func TestRenderJSON_ToolErrorRun_KeepsConditionsAndExclusionsUnfiltered(t *testing.T) {
	defer failOnPanic(t)
	run := withCondition(refusedRun("t", 1, refusalCause), domain.ConditionInfrastructureFault, toolFaultCause)

	doc := decodeReportDoc(t, buildSuite("s", failedTest("t", run)))

	wantConditions := []any{
		map[string]any{"kind": string(domain.ConditionSubjectNeverStarted), "detail": refusalCause},
		map[string]any{"kind": string(domain.ConditionInfrastructureFault), "detail": toolFaultCause},
	}
	if got := runDocs(t, doc)[0]["conditions"]; !reflect.DeepEqual(got, wantConditions) {
		t.Errorf("run conditions = %v, want the recorded %v", got, wantConditions)
	}
	aggregate := doc["tests"].([]any)[0].(map[string]any)["aggregate"].(map[string]any)
	exclusions := aggregate["exclusions"].([]any)
	if len(exclusions) != 1 {
		t.Fatalf("exclusions = %v, want one", exclusions)
	}
	exclusion := exclusions[0].(map[string]any)
	if exclusion["reason"] != string(domain.ExclusionModelEvidenceMissing) || exclusion["detail"] != noUsageDetail {
		t.Errorf("exclusion reason/detail = %v/%v, want the recorded %q/%q",
			exclusion["reason"], exclusion["detail"], domain.ExclusionModelEvidenceMissing, noUsageDetail)
	}
}
