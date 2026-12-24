package evaluate_test

// Tests for the absence of echo evaluation. Stub replies are delivered
// directly, so a new result carries no echo assertion, no echo failure reason
// and no echo exclusion.
// The echo names are written as literals because only stored results still
// use them.

import (
	"testing"

	"mosaic-agent-test/internal/domain"
	"mosaic-agent-test/internal/evaluate"
)

const (
	storedEchoClass  = domain.AssertionClass("echo_fidelity")
	storedEchoReason = domain.FailureReason("ECHO_MISMATCH")
)

func assertNoEchoAssertion(t *testing.T, assertions []domain.AssertionResult) {
	t.Helper()
	for _, ar := range assertions {
		if ar.Class == storedEchoClass {
			t.Errorf("unexpected echo assertion in a new result: %+v", ar)
		}
	}
}

func TestEvaluate_DeliveredReply_AddsNoEchoAssertion(t *testing.T) {
	got := evaluate.Evaluate(baseEvidence())

	assertNoEchoAssertion(t, got.Assertions)
}

// A declared empty set yields no evaluated assertion. With dispatch records
// present, a negative test declaring one keeps its PASS.
func TestEvaluate_NegativeTestWithEmptyDeclaredSetAndRecords_StillPasses(t *testing.T) {
	ev := baseEvidence()
	ev.Definition.Negative = true
	ev.Definition.Assertions.ArtifactCreated = []string{}

	got := evaluate.Evaluate(ev)

	if got.Verdict != domain.VerdictPass {
		t.Errorf("Verdict = %q, want PASS; reasons = %v", got.Verdict, got.Reasons)
	}
}
