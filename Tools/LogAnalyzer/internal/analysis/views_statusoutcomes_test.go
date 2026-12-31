package analysis_test

// Tests for the status outcomes per agent type in the across-runs view.
//
// Rules under test:
//   - Every returned status code is counted over all named runs that hold the
//     type, the known codes first in the usual order, then any other code as
//     written, ascending.
//   - Dispatches still open and dispatches ended without a status are counted
//     separately from each other and are not part of the share base.
//   - Without a returned status, shares are undefined, not 0 %.

import (
	"reflect"
	"testing"

	"mosaic-log-analyzer/internal/domain"
)

// soRuns holds three runs with instance ids repeating between them. The writer
// returns statuses in every run, the watcher never returns one and the unknown
// type returns one.
func soRuns() []srRun {
	return []srRun{
		{arRunA, []srDispatch{
			srCoded("w#1", "writer", "zulu_custom", 1),
			srCoded("w#2", "writer", "BLOCKED", 1),
			srCoded("w#3", "writer", "SUCCESS", 1),
			srCoded("w#4", "writer", "", 1),
			srOpen("v#5", "watcher", 1),
		}},
		{arRunB, []srDispatch{
			srCoded("w#1", "writer", "SUCCESS", 1),
			srCoded("w#2", "writer", "PARTIALLY_DONE", 1),
			srCoded("w#3", "writer", "COMPLETED_NEEDS_ACTION", 1),
			srOpen("w#4", "writer", 1),
			srCoded("v#5", "watcher", "", 1),
			srCoded("u#6", "", "SUCCESS", 1),
		}},
		{arRunC, []srDispatch{
			srCoded("w#1", "writer", "Alpha-Other", 1),
			srCoded("w#2", "writer", "CAPABILITY_EXCEEDED", 1),
			srCoded("w#3", "writer", "NEEDS_CLARIFICATION", 1),
			srCoded("w#4", "writer", "SUCCESS", 1),
			srCoded("w#5", "writer", "", 1),
			srOpen("w#6", "writer", 1),
			srOpen("w#7", "writer", 1),
		}},
	}
}

func soType(t *testing.T, agentType string) domain.AgentTypeAcrossRuns {
	t.Helper()
	report := rwPriceReport(t, srRunsAggregate(soRuns()...))
	return arType(t, report.AcrossRuns, agentType)
}

func TestStatusOutcomes_CodesAreCountedOverAllRunsInUsualOrderThenAsWritten(t *testing.T) {
	writer := soType(t, "writer")

	want := []domain.StatusCount{
		{Code: "SUCCESS", Dispatches: 3},
		{Code: "COMPLETED_NEEDS_ACTION", Dispatches: 1},
		{Code: "PARTIALLY_DONE", Dispatches: 1},
		{Code: "NEEDS_CLARIFICATION", Dispatches: 1},
		{Code: "CAPABILITY_EXCEEDED", Dispatches: 1},
		{Code: "BLOCKED", Dispatches: 1},
		{Code: "Alpha-Other", Dispatches: 1},
		{Code: "zulu_custom", Dispatches: 1},
	}
	if !reflect.DeepEqual(writer.Statuses.Codes, want) {
		t.Errorf("codes = %+v, want %+v", writer.Statuses.Codes, want)
	}
}

func TestStatusOutcomes_OpenAndNoStatusDispatchesAreCountedApartFromTheBase(t *testing.T) {
	writer := soType(t, "writer")

	got := writer.Statuses
	if got.Returned != 10 || got.NoStatus != 2 || got.Open != 3 {
		t.Errorf("returned = %d, no status = %d, open = %d, want 10, 2 and 3", got.Returned, got.NoStatus, got.Open)
	}
	if sum := got.Returned + got.NoStatus + got.Open; sum != writer.Figures.Invocations {
		t.Errorf("returned + no status + open = %d, want the type's %d dispatches", sum, writer.Figures.Invocations)
	}
}

func TestStatusOutcomes_ShareIsOfTheReturnedDispatchesOnly(t *testing.T) {
	got := soType(t, "writer").Statuses

	if n := got.Count("SUCCESS"); n != 3 {
		t.Errorf("count of SUCCESS = %d, want 3", n)
	}
	rwRatioIs(t, "SUCCESS share", got.Share("SUCCESS"), 3, 10)
	rwRatioIs(t, "unlisted code share", got.Share("zulu_custom"), 1, 10)
}

func TestStatusOutcomes_CodeNobodyReturnedHasZeroCountAndShare(t *testing.T) {
	got := soType(t, "").Statuses

	if n := got.Count("BLOCKED"); n != 0 {
		t.Errorf("count of BLOCKED = %d, want 0", n)
	}
	rwRatioIs(t, "BLOCKED share", got.Share("BLOCKED"), 0, 1)
}

func TestStatusOutcomes_TypeThatNeverReturnedAStatusHasCountsButNoShare(t *testing.T) {
	got := soType(t, "watcher").Statuses

	if got.Returned != 0 || got.NoStatus != 1 || got.Open != 1 {
		t.Errorf("returned = %d, no status = %d, open = %d, want 0, 1 and 1", got.Returned, got.NoStatus, got.Open)
	}
	if got.Codes != nil {
		t.Errorf("codes = %+v, want none", got.Codes)
	}
	if n := got.Count("SUCCESS"); n != 0 {
		t.Errorf("count of SUCCESS = %d, want 0", n)
	}
	if share := got.Share("SUCCESS"); share.Denominator != 0 {
		t.Errorf("share = %d/%d, want undefined", share.Numerator, share.Denominator)
	}
}

func TestStatusOutcomes_UnknownAgentTypeHasItsOwnOutcomes(t *testing.T) {
	got := soType(t, "").Statuses

	want := domain.StatusOutcomes{Returned: 1, Codes: []domain.StatusCount{{Code: "SUCCESS", Dispatches: 1}}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("unknown type outcomes = %+v, want %+v", got, want)
	}
}

func TestStatusOutcomes_UnattributableDispatchesAreNotCounted(t *testing.T) {
	agg := srRunsAggregate(srRun{arRunA, []srDispatch{srCoded("w#1", "writer", "SUCCESS", 1)}})
	bucket := srAggregate(
		srCoded("u#1", "writer", "BLOCKED", 1),
		srCoded("u#2", "writer", "", 1),
		srOpen("u#3", "writer", 1),
	).Runs[0]
	bucket.Run = domain.UnattributableRun()
	agg.Unattributable = &bucket

	got := arType(t, rwPriceReport(t, agg).AcrossRuns, "writer").Statuses

	want := domain.StatusOutcomes{Returned: 1, Codes: []domain.StatusCount{{Code: "SUCCESS", Dispatches: 1}}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("outcomes = %+v, want %+v", got, want)
	}
}
