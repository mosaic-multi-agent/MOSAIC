package analysis_test

// Tests for the cost of the likely rework that followed the returns under a
// level of the reason tree.

import (
	"reflect"
	"testing"

	"mosaic-log-analyzer/internal/domain"
)

// srAt is srCoded with explicit start and end seconds.
func srAt(id domain.AgentInstanceID, typ, status string, start, end int, tokens int64, codes ...string) srDispatch {
	d := srCoded(id, typ, status, tokens, codes...)
	d.rwDispatch = rwClosed(id, typ, status, start, end, tokens)
	return d
}

func srAssertRework(t *testing.T, f domain.StatusReasonFigures, code string, dispatches int, tokens int64) {
	t.Helper()
	got := srLevel(t, f, code).LikelyRework
	if dispatches == 0 {
		rwAssertEmptyGroup(t, code+" likely rework", got)
		return
	}
	rwAssertGroup(t, code+" likely rework", got, dispatches, tokens*3000)
}

func TestStatusReasonRework_AfterNonSuccessOfTheSameTypeIsSeparateFromReturnCost(t *testing.T) {
	// coder#2's own code caused nothing.
	f := srFigures(t,
		srAt("coder#1", "coder", "BLOCKED", 0, 10, 1000, "plan.unclear"),
		srAt("coder#2", "coder", "SUCCESS", 20, 30, 20, "own.code"),
	)

	srAssertRework(t, f, "plan.unclear", 1, 20)
	srAssertRework(t, f, "plan", 1, 20)
	srAssertRework(t, f, "own.code", 0, 0)
	rwAssertGroup(t, "plan.unclear returns", srLevel(t, f, "plan.unclear").Returns, 1, 1000*3000)
}

func TestStatusReasonRework_AfterANeededActionGoesToTheReviewerOnly(t *testing.T) {
	f := srFigures(t,
		srAt("coder#1", "coder", "SUCCESS", 0, 5, 1, "design.unclear"),
		srAt("reviewer#1", "reviewer", "COMPLETED_NEEDS_ACTION", 6, 15, 2, "tests.false_green"),
		srAt("coder#2", "coder", "SUCCESS", 20, 30, 40),
	)

	srAssertRework(t, f, "tests.false_green", 1, 40)
	srAssertRework(t, f, "design.unclear", 0, 0)
}

func TestStatusReasonRework_BothConditionsPutTheFullCostUnderEachCauseAndOnceInASharedLevel(t *testing.T) {
	f := srFigures(t,
		srAt("coder#1", "coder", "BLOCKED", 0, 10, 1, "tests.missing_case", "plan.unclear"),
		srAt("reviewer#1", "reviewer", "COMPLETED_NEEDS_ACTION", 11, 15, 2, "tests.false_green", "tests.missing_case"),
		srAt("coder#2", "coder", "SUCCESS", 20, 30, 70),
	)

	for _, code := range []string{"tests", "tests.false_green", "tests.missing_case", "plan", "plan.unclear"} {
		srAssertRework(t, f, code, 1, 70)
	}
}

func TestStatusReasonRework_TiedLatestEndGivesTheCostToThoseThatNeededAction(t *testing.T) {
	f := srFigures(t,
		srAt("coder#1", "coder", "SUCCESS", 0, 5, 1),
		srAt("reviewer#1", "reviewer", "COMPLETED_NEEDS_ACTION", 6, 15, 1, "a.x"),
		srAt("auditor#1", "auditor", "COMPLETED_NEEDS_ACTION", 6, 15, 1, "b.y"),
		srAt("tester#1", "tester", "SUCCESS", 6, 15, 1, "c.z"),
		srAt("coder#2", "coder", "SUCCESS", 20, 30, 50),
	)

	srAssertRework(t, f, "a.x", 1, 50)
	srAssertRework(t, f, "b.y", 1, 50)
	srAssertRework(t, f, "c.z", 0, 0)
}

func TestStatusReasonRework_OneReturnCausingSeveralDispatchesSumsThem(t *testing.T) {
	f := srFigures(t,
		srAt("coder#1", "coder", "SUCCESS", 0, 5, 1),
		srAt("writer#1", "writer", "SUCCESS", 0, 6, 1),
		srAt("reviewer#1", "reviewer", "COMPLETED_NEEDS_ACTION", 7, 15, 1, "tests.false_green"),
		srAt("coder#2", "coder", "SUCCESS", 20, 30, 40),
		srAt("writer#2", "writer", "SUCCESS", 20, 30, 2),
	)

	srAssertRework(t, f, "tests.false_green", 2, 42)
	srAssertRework(t, f, "tests", 2, 42)
}

func TestStatusReasonRework_CausesWithoutReadableCodesPutTheCostUnderNoReason(t *testing.T) {
	cases := map[string]domain.StatusReasonCodes{
		"without a code":       domain.NewStatusReasonCodes(nil, nil),
		"badly formatted only": domain.NewStatusReasonCodes(nil, []string{"tests"}),
		"unknown":              {},
	}
	for name, reasons := range cases {
		t.Run(name, func(t *testing.T) {
			cause := srAt("coder#1", "coder", "BLOCKED", 0, 10, 1)
			cause.reasons = reasons
			// writer#2 is rework with a coded cause, so the level figures exist.
			f := srFigures(t, cause,
				srAt("coder#2", "coder", "SUCCESS", 20, 30, 500),
				srAt("writer#1", "writer", "BLOCKED", 40, 50, 1, "a.x"),
				srAt("writer#2", "writer", "SUCCESS", 60, 70, 3),
			)

			srAssertRework(t, f, "a.x", 1, 3)
			srAssertCounts(t, f, map[string]int{"a": 1, "a.x": 1})
		})
	}
}

func TestStatusReasonRework_AnUnreadableCauseDoesNotHideAReadableOne(t *testing.T) {
	unknown := srAt("coder#1", "coder", "BLOCKED", 0, 10, 1)
	unknown.reasons = domain.StatusReasonCodes{}

	f := srFigures(t, unknown,
		srAt("reviewer#1", "reviewer", "COMPLETED_NEEDS_ACTION", 11, 15, 1, "a.x"),
		srAt("coder#2", "coder", "SUCCESS", 20, 30, 9),
	)

	srAssertRework(t, f, "a.x", 1, 9)
}

func TestStatusReasonRework_OpenReworkIsCountedAsOpen(t *testing.T) {
	open := srDispatch{rwDispatch: rwOpen("coder#2", "coder", 20, 6)}

	f := srFigures(t, srAt("coder#1", "coder", "BLOCKED", 0, 10, 1, "a.x"), open)

	got := srLevel(t, f, "a.x").LikelyRework
	rwAssertGroup(t, "a.x likely rework", got, 1, 6*3000)
	if got.Open != 1 {
		t.Errorf("a.x likely rework: open = %d, want 1", got.Open)
	}
}

func TestStatusReasonRework_PartialCostsStayMarkedAsInTheRunsReworkFigures(t *testing.T) {
	// Every likely-rework dispatch of the run is caused by the one coded return.
	unpriced := srUsing(srAt("writer#2", "writer", "SUCCESS", 20, 30, 0), srCall("rec-w", "", rwUnpricedModel, 10))
	silent := srUsing(srAt("tester#2", "tester", "SUCCESS", 20, 30, 0), srNoUsage(ctxModel))
	run := srPrice(t,
		srAt("writer#1", "writer", "SUCCESS", 0, 5, 1),
		srAt("tester#1", "tester", "SUCCESS", 0, 5, 1),
		srAt("reviewer#1", "reviewer", "COMPLETED_NEEDS_ACTION", 6, 15, 1, "a.x"),
		unpriced, silent,
	)

	got := srLevel(t, run.StatusReasons, "a.x").LikelyRework

	if got.Invocations != 2 || got.MissingUsage != 1 || got.Totals.Money.Complete {
		t.Errorf("likely rework: invocations = %d, missing usage = %d, complete = %v, want 2, 1 and false",
			got.Invocations, got.MissingUsage, got.Totals.Money.Complete)
	}
	if !reflect.DeepEqual(got, run.Rework.LikelyRework) {
		t.Errorf("likely rework = %+v, want %+v", got, run.Rework.LikelyRework)
	}
}
