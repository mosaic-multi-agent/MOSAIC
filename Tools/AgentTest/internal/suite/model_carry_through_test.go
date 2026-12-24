package suite_test

// Tests for the carry-through of SubjectModel from
// domain.TestResult into report.RunReport inside suite.go.
//
// These tests close the AC14.2 gap identified in the Stage 14 review: every
// other layer (RunEvidence → TestResult, RunReport rendering) is covered
// elsewhere, but the struct literal in suite.go that copies TestResult fields
// onto RunReport is the single place the chain can be broken by an omission
// that all existing tests would miss.

import (
	"context"
	"testing"
)

// TestSuite_SubjectModelCarriedFromTestResultToRunReport asserts that the
// subject model recorded in a run's domain.TestResult is copied into the
// corresponding report.RunReport in the returned report.Result.
//
// The scripted runner produces RunEvidence with SubjectModel set. The suite
// passes that evidence through evaluate.Evaluate (which carries SubjectModel
// onto TestResult), then builds a RunReport from the TestResult. If suite.go
// omits SubjectModel from the RunReport struct literal, this test fails even
// though every other Stage 14 test passes — making the omission visible
// rather than silent.
func TestSuite_SubjectModelCarriedFromTestResultToRunReport(t *testing.T) {
	const wantModel = "claude-opus-4-5"

	// Arrange
	runner := newScriptedRunner()
	ev := passingEvidence()
	ev.SubjectModel = wantModel
	runner.scriptFor("model-test", scriptedOutcome{evidence: ev})

	s := newSuite(runner, newFakeClock(), &recordingSink{})
	plan := buildPlan(resolvedTest("model-test", 1, 1.0))

	// Act
	result, err := runSuite(t, s, context.Background(), plan)

	// Assert
	if err != nil {
		t.Fatalf("Suite.Run returned an error: %v", err)
	}
	if len(result.Tests) != 1 {
		t.Fatalf("result.Tests length = %d, want 1", len(result.Tests))
	}
	runs := result.Tests[0].Runs
	if len(runs) != 1 {
		t.Fatalf("result.Tests[0].Runs length = %d, want 1", len(runs))
	}
	if got := runs[0].SubjectModel; got != wantModel {
		t.Errorf(
			"RunReport.SubjectModel = %q, want %q\n"+
				"The RunReport struct literal in suite.go must copy SubjectModel "+
				"from the domain.TestResult returned by evaluate.Evaluate, "+
				"exactly as SubjectVersion is copied. An omission here leaves "+
				"AC14.2 undetected by all other Stage 14 tests.",
			got, wantModel,
		)
	}
}
