package report_test

// A run that failed because of the test tool is classed as infrastructure and
// shows its cause in the text and JSON reports.

import (
	"slices"
	"strings"
	"testing"

	"mosaic-agent-test/internal/domain"
	"mosaic-agent-test/internal/report"
)

const reportedCause = "active registry unreadable"

func faultedRunReport() report.RunReport {
	return report.RunReport{
		Key:     domain.RunKey{RunID: "faulted-1", TestName: "faulted", RunNumber: 1},
		Verdict: domain.VerdictFail,
		Reasons: []domain.FailureReason{domain.ReasonInfrastructure},
		Conditions: []domain.RunCondition{
			{Kind: domain.ConditionInfrastructureFault, Detail: reportedCause},
		},
	}
}

func faultedResult() report.Result {
	return report.Build("faulted-suite", fixtureStarted(), fixtureFinished(), []report.TestReport{{
		TestName: "faulted",
		Layer:    domain.LayerOrchestrator,
		Aggregate: domain.AggregateResult{
			TestName: "faulted",
			Verdict:  domain.VerdictFail,
			Reasons:  []domain.FailureReason{domain.ReasonInfrastructure},
		},
		Runs: []report.RunReport{faultedRunReport()},
	}}, "")
}

func TestClassify_InfrastructureReason_IsTheInfrastructureClass(t *testing.T) {
	got := report.Classify(faultedRunReport())

	if !slices.Contains(got, report.ClassInfrastructure) {
		t.Errorf("Classify = %v, want it to contain %q", got, report.ClassInfrastructure)
	}
	if slices.Contains(got, report.ClassAssertionFailure) {
		t.Errorf("Classify = %v, must not read as an assertion failure", got)
	}
}

func TestRenderText_InfrastructureFault_ShowsClassAndCause(t *testing.T) {
	out, err := renderText(t, faultedResult())
	if err != nil {
		t.Fatalf("RenderText: %v", err)
	}
	// The bracketed form is the class suffix of the test line; the bare word
	// also occurs in the condition output.
	for _, want := range []string{reportedCause, "[" + string(report.ClassInfrastructure) + "]"} {
		if !strings.Contains(out, want) {
			t.Errorf("text report does not contain %q:\n%s", want, out)
		}
	}
}

func TestRenderJSON_InfrastructureFault_ShowsClassAndCause(t *testing.T) {
	out, err := renderJSON(t, faultedResult())
	if err != nil {
		t.Fatalf("RenderJSON: %v", err)
	}
	for _, want := range []string{reportedCause, `"` + string(report.ClassInfrastructure) + `"`} {
		if !strings.Contains(string(out), want) {
			t.Errorf("JSON report does not contain %q:\n%s", want, out)
		}
	}
}
