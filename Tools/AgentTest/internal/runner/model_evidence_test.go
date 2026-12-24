package runner_test

// Tests for SubjectModel being placed in RunEvidence from the run's model
// selection inside runner.BuildEvidence.
//
// These tests drive runner.Run with a capturing evaluator that records the
// RunEvidence it receives, then assert the observable state of the field.

import (
	"context"
	"testing"

	"mosaic-agent-test/internal/domain"
	"mosaic-agent-test/internal/runner"
)

// captureEvaluator returns a domain.AttemptEvaluator that records the
// RunEvidence it is called with into *captured, and returns a zero TestResult.
// It allows a test to inspect evidence without caring about the verdict.
func captureEvaluator(captured *domain.RunEvidence) domain.AttemptEvaluator {
	return func(ev domain.RunEvidence) domain.TestResult {
		*captured = ev
		return domain.TestResult{}
	}
}

// TestRun_SubjectModelPlacedInEvidenceFromTierModelMap asserts that when
// ResolvedTest.Models.Subject is non-empty, RunEvidence.SubjectModel holds
// the same value when the evaluator is called. The value must come from the
// tier-model map, not from a separate derivation, so it cannot drift from
// what was actually deployed.
func TestRun_SubjectModelPlacedInEvidenceFromTierModelMap(t *testing.T) {
	// Arrange
	h := newHarness(t)
	req := catalogueRequest("model-evidence-subject-model")
	req.Test.Models = domain.ModelSelection{
		Subject: "claude-opus-4-5",
	}

	var ev domain.RunEvidence
	_, err := runner.Run(context.Background(), h.Deps, req, captureEvaluator(&ev))

	// Assert
	if err != nil {
		t.Fatalf("Run returned unexpected error: %v", err)
	}

	if ev.SubjectModel != "claude-opus-4-5" {
		t.Errorf("RunEvidence.SubjectModel = %q, want %q; "+
			"BuildEvidence must read the resolved subject-tier model from the "+
			"tier-model map (Models.Subject = %q) and place it in RunEvidence — "+
			"not from a parallel source, and not from the test definition, "+
			"so the value the report records is always the one that was deployed",
			ev.SubjectModel, "claude-opus-4-5", "claude-opus-4-5")
	}
}

// TestRun_AbsentSubjectModelAbortsBeforeSpawn asserts that when
// ResolvedTest.Models.Subject is empty — no model was selected — the run
// never falls back to a harness default: the deployed definitions carry no
// selected model, so the run aborts with an error before the harness is
// spawned or launched.
func TestRun_AbsentSubjectModelAbortsBeforeSpawn(t *testing.T) {
	// Arrange — no runtime model selection
	h := newHarness(t)
	req := catalogueRequest("model-evidence-absent-subject-model")
	req.Test.Models = domain.ModelSelection{} // no model supplied

	// Act
	_, err := runner.Run(context.Background(), h.Deps, req, nil)

	// Assert
	if err == nil {
		t.Fatal("Run returned nil error with no subject model selected; want an abort before the harness starts")
	}
	for _, c := range h.Rec.all() {
		if c == "adapter.SpawnPlan" || c == "launcher.Launch" {
			t.Errorf("%s was called although no subject model was selected; the run must abort before spawn", c)
		}
	}
}
