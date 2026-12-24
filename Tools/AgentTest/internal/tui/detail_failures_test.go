package tui

// The test detail screen shows the real cause of a run that did not start or
// hit a tool error, and claims nothing about its model. A run whose model
// could not be verified keeps that reason.

import (
	"fmt"
	"strings"
	"testing"

	"mosaic-agent-test/internal/domain"
	"mosaic-agent-test/internal/report"
)

// detailViewOf is the unscrolled detail screen of the run, tall enough to show
// every line.
func detailViewOf(t *testing.T, run report.RunReport) string {
	t.Helper()
	run.Key.TestName = "failure-test"
	m := modelWithFinishedResult(t, run)
	if m.Screen() != ScreenDetail {
		t.Fatalf("Screen() = %q, want %q", m.Screen(), ScreenDetail)
	}
	return safeView(t, sized(t, m, 80, tallHeight))
}

// withUnverifiedReason adds the reason that evaluation records for every run
// without a verified model.
func withUnverifiedReason(run report.RunReport) report.RunReport {
	run.Reasons = append(run.Reasons, domain.ReasonModelUnverified)
	return run
}

func assertCauseWithoutModelClaim(t *testing.T, view, cause string) {
	t.Helper()
	if !strings.Contains(squash(view), squash(cause)) {
		t.Errorf("detail screen lacks the cause %q.\nview:\n%s", cause, view)
	}
	upper := strings.ToUpper(view)
	if strings.Contains(upper, "MODEL_UNVERIFIED") || strings.Contains(upper, "MODEL UNVERIFIED") {
		t.Errorf("detail screen claims an unverified model.\nview:\n%s", view)
	}
	if !strings.Contains(view, "Reason: "+string(domain.ReasonInfrastructure)) {
		t.Errorf("detail screen lost the run's other reason.\nview:\n%s", view)
	}
}

func TestDetail_RunThatDidNotStart_ShowsItsCauseWithoutAModelClaim(t *testing.T) {
	for _, kind := range []domain.RunConditionKind{
		domain.ConditionRunNotStarted,
		domain.ConditionSubjectNeverStarted,
	} {
		t.Run(string(kind), func(t *testing.T) {
			const cause = "harness executable was not found"
			run := withUnverifiedReason(failedRun(1, kind, cause))

			view := detailViewOf(t, run)

			assertCauseWithoutModelClaim(t, view, cause)
		})
	}
}

func TestDetail_ToolError_ShowsItsCauseWithoutAModelClaimOrARefusalToStart(t *testing.T) {
	const cause = "the reply decoder panicked"
	const refusal = "the subject never started"
	run := withUnverifiedReason(failedRun(1, domain.ConditionInfrastructureFault, cause))
	run.Conditions = append(run.Conditions,
		domain.RunCondition{Kind: domain.ConditionSubjectNeverStarted, Detail: refusal})
	run.Assertions = []domain.AssertionResult{{
		Class: domain.ClassFinalStatus, Outcome: domain.AssertionNotEvaluated, Detail: refusal,
	}}

	view := detailViewOf(t, run)

	assertCauseWithoutModelClaim(t, view, cause)
	assertion := fmt.Sprintf("Assertion %s %s (%s)", domain.AssertionNotEvaluated, domain.ClassFinalStatus, cause)
	if !strings.Contains(squash(view), squash(assertion)) {
		t.Errorf("detail screen lacks %q.\nview:\n%s", assertion, view)
	}
	if strings.Contains(squash(view), squash(refusal)) {
		t.Errorf("detail screen says a run with a tool error never started.\nview:\n%s", view)
	}
}

func TestDetail_UnverifiedModel_KeepsItsReason(t *testing.T) {
	run := unverifiedRun(1, "the logs name no model for the subject")

	view := detailViewOf(t, run)

	if !strings.Contains(view, "Reason: "+string(domain.ReasonModelUnverified)) {
		t.Errorf("detail screen lacks the unverified-model reason.\nview:\n%s", view)
	}
}
