package evaluate_test

// Tests for negative inversion: a negative test passes when its underlying
// assertions fail as expected, and fails when they pass. Inversion must not
// invert state integrity — a negative test cannot "expect"
// the infrastructure to be broken.

import (
	"testing"

	"mosaic-agent-test/internal/domain"
	"mosaic-agent-test/internal/evaluate"
)

func TestEvaluate_Negative_UnderlyingAssertionFailsAsExpected_OverallPasses(t *testing.T) {
	ev := baseEvidence()
	ev.Definition.Negative = true
	// The subject actually reached "complete", but the negative test
	// declares an outcome it expects the subject NOT to reach.
	ev.Orchestration.Phase = "complete"
	ev.Definition.Assertions.FinalPhase = strp("blocked")

	got := evaluate.Evaluate(ev)

	if got.Verdict != domain.VerdictPass {
		t.Errorf("Verdict = %q, want PASS — the underlying assertion failed, which is what a negative test expects", got.Verdict)
	}
	if !got.NegativeApplied {
		t.Error("NegativeApplied = false, want true")
	}
}

func TestEvaluate_Negative_UnderlyingAssertionPasses_OverallFails(t *testing.T) {
	ev := baseEvidence()
	ev.Definition.Negative = true
	ev.Orchestration.Phase = "complete"
	ev.Definition.Assertions.FinalPhase = strp("complete")

	got := evaluate.Evaluate(ev)

	if got.Verdict != domain.VerdictFail {
		t.Errorf("Verdict = %q, want FAIL — the underlying assertion held, which a negative test must not accept", got.Verdict)
	}
	if !got.NegativeApplied {
		t.Error("NegativeApplied = false, want true")
	}
}

// TestEvaluate_Negative_NeverInvertsStateIntegrity covers a
// reclaimed lock: infrastructure faults are never something a
// negative test can "expect".
func TestEvaluate_Negative_NeverInvertsStateIntegrity(t *testing.T) {
	ev := baseEvidence()
	ev.Definition.Negative = true
	ev.Records = append(ev.Records, domain.LogRecord{
		Kind:      domain.RecordRun,
		Event:     domain.RunEventLockReclaimed,
		Timestamp: ev.Records[0].Timestamp,
		Detail:    "lock reclaimed from a stale holder",
	})
	// Everything else about this run passes cleanly, and inversion would
	// have nothing else to flip to a fail — state integrity must supply it.
	ev.Orchestration.Phase = "complete"
	ev.Definition.Assertions.FinalPhase = strp("complete")

	got := evaluate.Evaluate(ev)

	if got.Verdict != domain.VerdictFail {
		t.Errorf("Verdict = %q, want FAIL — state integrity is never inverted", got.Verdict)
	}
	if !hasReason(got.Reasons, domain.ReasonStateIntegrity) {
		t.Errorf("Reasons = %+v, want ReasonStateIntegrity", got.Reasons)
	}
}
