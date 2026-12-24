package evaluate_test

// Tests for the leaked run state condition in the verdict engine:
//
//   - When the run state could not be read back at the end of a run,
//     ConditionLeakedRunState is raised on the result.
//   - The condition is additive: it fires alongside existing conditions without
//     replacing or suppressing any.
//   - A zero-valued Residue raises nothing.

import (
	"testing"

	"mosaic-agent-test/internal/domain"
	"mosaic-agent-test/internal/evaluate"
)

// TestEvaluate_ZeroResidue_DoesNotRaiseLeakedRunStateCondition asserts that
// a clean run with nothing outstanding produces no ConditionLeakedRunState.
// This is the stability guard: the zero-valued Residue field on existing
// RunEvidence must never trigger the new condition, so golden report
// comparisons remain stable.
func TestEvaluate_ZeroResidue_DoesNotRaiseLeakedRunStateCondition(t *testing.T) {
	ev := baseEvidence()
	// Residue is zero-valued — the expected, clean case.

	got := evaluate.Evaluate(ev)

	if hasConditionKind(got.Conditions, domain.ConditionLeakedRunState) {
		t.Errorf("Conditions = %+v, zero-valued Residue must not raise ConditionLeakedRunState", got.Conditions)
	}
}

// TestEvaluate_UnreadableResidue_DoesNotSilentlyReadAsClean asserts that a
// run whose state could not be read at snapshot time (Residue.Unreadable is
// set) raises a condition rather than reading as "nothing leaked". The
// condition must name the unreadability, not suppress it.
func TestEvaluate_UnreadableResidue_DoesNotSilentlyReadAsClean(t *testing.T) {
	ev := baseEvidence()
	ev.Residue = domain.StateResidue{
		Unreadable: "run state file was inaccessible at snapshot time",
	}

	got := evaluate.Evaluate(ev)

	if !hasConditionKind(got.Conditions, domain.ConditionLeakedRunState) {
		t.Errorf("Conditions = %+v, an unreadable residue must raise ConditionLeakedRunState rather than reading as a clean run", got.Conditions)
	}
	cond := findCondition(t, got.Conditions, domain.ConditionLeakedRunState)
	if cond.Detail == "" {
		t.Error("ConditionLeakedRunState.Detail must name the unreadability reason, not be empty")
	}
}

// TestEvaluate_LeakedRunState_IsAdditive_AlongsideCostUnattributed asserts
// that ConditionLeakedRunState fires alongside ConditionCostUnattributed on
// a run that triggers both. The new condition is additive — it never replaces
// or suppresses an existing one.
func TestEvaluate_LeakedRunState_IsAdditive_AlongsideCostUnattributed(t *testing.T) {
	ev := baseEvidence()
	ev.Cost = domain.CostReport{Attribution: domain.AttributionUnavailable, Detail: "cost: delegate could not be invoked"}
	ev.Residue = domain.StateResidue{
		Unreadable: "run state file was inaccessible at snapshot time",
	}

	got := evaluate.Evaluate(ev)

	if !hasConditionKind(got.Conditions, domain.ConditionCostUnattributed) {
		t.Errorf("Conditions = %+v, existing ConditionCostUnattributed must still fire when ConditionLeakedRunState is also raised", got.Conditions)
	}
	if !hasConditionKind(got.Conditions, domain.ConditionLeakedRunState) {
		t.Errorf("Conditions = %+v, ConditionLeakedRunState must fire alongside existing ConditionCostUnattributed", got.Conditions)
	}
}
