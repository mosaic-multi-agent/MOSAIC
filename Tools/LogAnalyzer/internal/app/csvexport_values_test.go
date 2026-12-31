package app_test

// Tests for the cell values of Service.ExportCSV: every column, unknown against
// zero, reason codes, models, cost states, and that no free text of a response
// reaches the file.

import (
	"context"
	"reflect"
	"strings"
	"testing"
	"time"

	"mosaic-log-analyzer/internal/app"
	"mosaic-log-analyzer/internal/domain"
)

var csvColumns = []string{
	"run_id", "display_name", "group", "agent_type", "instance", "model", "state",
	"status", "status_reason_codes", "start_time_utc", "duration_seconds",
	"cost", "cost_state", "currency",
	"input_tokens", "cache_read_tokens", "cache_write_tokens",
	"cache_write_5m_tokens", "cache_write_1h_tokens", "output_tokens", "reasoning_tokens",
}

// csvRow exports a single run holding d and returns its only row.
func csvRow(t *testing.T, d domain.Dispatch) map[string]string {
	t.Helper()
	return csvRowOf(t, domain.Report{Runs: []domain.RunReport{csvRun(csvRunA, "", d)}})
}

func csvRowOf(t *testing.T, report domain.Report) map[string]string {
	t.Helper()
	_, rows := exportCSVRows(t, app.CSVExportRequest{Report: report})
	if len(rows) != 1 {
		t.Fatalf("%d rows, want 1", len(rows))
	}
	return rows[0]
}

func assertCells(t *testing.T, row, want map[string]string) {
	t.Helper()
	for column, value := range want {
		got, ok := row[column]
		if !ok {
			t.Errorf("no column %q", column)
		} else if got != value {
			t.Errorf("%s = %q, want %q", column, got, value)
		}
	}
}

func TestExportCSV_Header_ListsTheColumnsInOrder(t *testing.T) {
	w := &MockCSVFileWriter{}

	_, err := app.New(app.Deps{CSVFiles: w}).ExportCSV(context.Background(), app.CSVExportRequest{
		Report: csvThreeRuns(), OutPath: csvOut,
	})

	if err != nil {
		t.Fatalf("ExportCSV: %v", err)
	}
	if got := w.files[csvOut].Header; !reflect.DeepEqual(got, csvColumns) {
		t.Errorf("header = %q\nwant %q", got, csvColumns)
	}
}

func TestExportCSV_FullDispatch_FillsEveryColumn(t *testing.T) {
	d := csvDispatch("coder", "coder#1")
	d.Models = []domain.ModelID{"model-a"}
	d.Invocation.StatusCode = "COMPLETED_NEEDS_ACTION"
	d.Invocation.ReasonCodes = domain.NewStatusReasonCodes([]string{"tests.false_green"}, nil)
	// 09:30:05 at UTC+2 is 07:30:05 UTC.
	d.Invocation.StartedAt = time.Date(2026, 10, 31, 9, 30, 5, 0, time.FixedZone("x", 7200))
	d.Invocation.EndedAt = d.Invocation.StartedAt.Add(90*time.Second + 250*time.Millisecond)
	d.Totals = domain.Totals{
		Tokens: domain.TokenUsage{
			Input: domain.Tokens(1000), CacheRead: domain.Tokens(2000), CacheCreation: domain.Tokens(300),
			CacheCreation5m: domain.Tokens(100), CacheCreation1h: domain.Tokens(200),
			Output: domain.Tokens(400), Reasoning: domain.Tokens(50),
		},
		Money: domain.CategoryMoney{Total: domain.KnownMoney(1_234_500_000), Complete: true},
	}
	report := domain.Report{Currency: domain.CurrencyEUR, Runs: []domain.RunReport{csvRun(csvRunA, "baseline", d)}}

	row := csvRowOf(t, report)

	want := map[string]string{
		"run_id": csvRunA, "display_name": "baseline", "group": "", "agent_type": "coder",
		"instance": "coder#1", "model": "model-a", "state": "closed",
		"status": "COMPLETED_NEEDS_ACTION", "status_reason_codes": "tests.false_green",
		"start_time_utc": "2026-10-31 07:30:05", "duration_seconds": "90.25",
		"cost": "1.2345", "cost_state": "complete", "currency": "EUR",
		"input_tokens": "1000", "cache_read_tokens": "2000", "cache_write_tokens": "300",
		"cache_write_5m_tokens": "100", "cache_write_1h_tokens": "200",
		"output_tokens": "400", "reasoning_tokens": "50",
	}
	assertCells(t, row, want)
}

func TestExportCSV_UnknownValues_AreEmptyNotZero(t *testing.T) {
	d := csvDispatch("", "")
	d.Invocation.State = domain.InvocationOpen
	d.Invocation.StatusCode = ""

	row := csvRow(t, d)

	want := map[string]string{
		"display_name": "", "group": "", "agent_type": "", "instance": "", "model": "",
		"state": "open", "status": "", "status_reason_codes": "", "start_time_utc": "",
		"duration_seconds": "", "cost": "", "cost_state": "no_usage", "currency": "USD",
		"input_tokens": "", "cache_read_tokens": "", "cache_write_tokens": "",
		"cache_write_5m_tokens": "", "cache_write_1h_tokens": "",
		"output_tokens": "", "reasoning_tokens": "",
	}
	assertCells(t, row, want)
}

func TestExportCSV_RealZeros_AreWrittenAsZero(t *testing.T) {
	d := csvDispatch("coder", "coder#1")
	d.Invocation.StartedAt = time.Date(2026, 10, 31, 7, 0, 0, 0, time.UTC)
	d.Invocation.EndedAt = d.Invocation.StartedAt
	zero := domain.Tokens(0)
	d.Totals = domain.Totals{
		Tokens: domain.TokenUsage{
			Input: zero, CacheRead: zero, CacheCreation: zero, CacheCreation5m: zero,
			CacheCreation1h: zero, Output: zero, Reasoning: zero,
		},
		Money: domain.CategoryMoney{Total: domain.KnownMoney(0), Complete: true},
	}

	row := csvRow(t, d)

	assertCells(t, row, map[string]string{
		"duration_seconds": "0", "cost": "0", "cost_state": "complete",
		"input_tokens": "0", "cache_read_tokens": "0", "cache_write_tokens": "0",
		"cache_write_5m_tokens": "0", "cache_write_1h_tokens": "0",
		"output_tokens": "0", "reasoning_tokens": "0",
	})
}

// The usual mix: no cache-write tier split, no reasoning count, no cache reads.
func TestExportCSV_PartlyPresentTokenUsage_LeavesOnlyTheAbsentCountsEmpty(t *testing.T) {
	d := csvDispatch("coder", "coder#1")
	d.Totals.Tokens = domain.TokenUsage{
		Input: domain.Tokens(10), CacheCreation: domain.Tokens(300), Output: domain.Tokens(0),
	}

	row := csvRow(t, d)

	assertCells(t, row, map[string]string{
		"input_tokens": "10", "cache_read_tokens": "", "cache_write_tokens": "300",
		"cache_write_5m_tokens": "", "cache_write_1h_tokens": "",
		"output_tokens": "0", "reasoning_tokens": "",
	})
}

func TestExportCSV_OpenDispatchWithUsage_KeepsStartTimeTokensAndCost(t *testing.T) {
	d := csvOpenDispatch("coder", "coder#1")
	d.Invocation.StartedAt = time.Date(2026, 10, 31, 7, 0, 0, 0, time.UTC)
	d.Totals = domain.Totals{
		Tokens: domain.TokenUsage{Input: domain.Tokens(10), Output: domain.Tokens(20)},
		Money:  domain.CategoryMoney{Total: domain.KnownMoney(3_000_000_000), Complete: true},
	}

	row := csvRow(t, d)

	assertCells(t, row, map[string]string{
		"state": "open", "start_time_utc": "2026-10-31 07:00:00", "duration_seconds": "",
		"input_tokens": "10", "output_tokens": "20", "cost": "3", "cost_state": "complete",
	})
}

func TestExportCSV_ClosedWithoutStatusOrEndTime_LeavesBothEmpty(t *testing.T) {
	d := csvDispatch("coder", "coder#1")
	d.Invocation.StatusCode = ""
	d.Invocation.StartedAt = time.Date(2026, 10, 31, 7, 0, 0, 0, time.UTC)

	row := csvRow(t, d)

	assertCells(t, row, map[string]string{
		"state": "closed", "status": "", "duration_seconds": "",
		"start_time_utc": "2026-10-31 07:00:00",
	})
}

func TestExportCSV_Duration_HasUpToThreeDecimals(t *testing.T) {
	cases := []struct {
		d    time.Duration
		want string
	}{
		{2 * time.Minute, "120"},
		{1500 * time.Millisecond, "1.5"},
		{1234 * time.Millisecond, "1.234"},
		{7 * time.Millisecond, "0.007"},
	}
	for _, c := range cases {
		d := csvDispatch("coder", "coder#1")
		d.Invocation.StartedAt = time.Date(2026, 10, 31, 7, 0, 0, 0, time.UTC)
		d.Invocation.EndedAt = d.Invocation.StartedAt.Add(c.d)

		if got := csvRow(t, d)["duration_seconds"]; got != c.want {
			t.Errorf("duration %v = %q, want %q", c.d, got, c.want)
		}
	}
}

func TestExportCSV_ReasonCodes_TellUnknownNoneAndCodesApart(t *testing.T) {
	cases := []struct {
		name  string
		codes domain.StatusReasonCodes
		want  string
	}{
		{"unknown", domain.StatusReasonCodes{}, ""},
		{"without a code", domain.NewStatusReasonCodes(nil, nil), "none"},
		{"one code", domain.NewStatusReasonCodes([]string{"tests.false_green"}, nil), "tests.false_green"},
		{"several codes", domain.NewStatusReasonCodes([]string{"tests.weak", "plan.unclear"}, nil), "plan.unclear;tests.weak"},
		{"only malformed", domain.NewStatusReasonCodes(nil, []string{"Bad Text"}), "malformed"},
		{"codes and malformed", domain.NewStatusReasonCodes([]string{"tests.weak", "plan.unclear"}, []string{"Bad", "Worse"}), "plan.unclear;tests.weak;malformed"},
		{"malformed known by number", domain.NewCountedStatusReasonCodes(nil, 2), "malformed"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			d := csvDispatch("coder", "coder#1")
			d.Invocation.ReasonCodes = c.codes

			assertCells(t, csvRow(t, d), map[string]string{"status_reason_codes": c.want})
		})
	}
}

func TestExportCSV_OpenDispatch_HasNoReasonCodes(t *testing.T) {
	d := csvOpenDispatch("coder", "coder#1")
	d.Invocation.ReasonCodes = domain.NewStatusReasonCodes(nil, nil)

	assertCells(t, csvRow(t, d), map[string]string{"state": "open", "status_reason_codes": ""})
}

func TestExportCSV_SeveralModels_AreAllKept(t *testing.T) {
	d := csvDispatch("coder", "coder#1")
	d.Models = []domain.ModelID{"model-a", "model-b"}
	d.Invocation.Model = "model-b"

	assertCells(t, csvRow(t, d), map[string]string{"model": "model-a;model-b"})
}

func TestExportCSV_NoUsageModels_FallsBackToTheModelOfTheEnd(t *testing.T) {
	d := csvDispatch("coder", "coder#1")
	d.Invocation.Model = "model-end"

	assertCells(t, csvRow(t, d), map[string]string{"model": "model-end"})
}

func TestExportCSV_CostState_SaysWhetherTheCostIsWhole(t *testing.T) {
	cases := []struct {
		name  string
		money domain.CategoryMoney
		cost  string
		state string
	}{
		{"complete", domain.CategoryMoney{Total: domain.KnownMoney(3_000_000_000), Complete: true}, "3", "complete"},
		{"partly priced", domain.CategoryMoney{Total: domain.KnownMoney(10)}, "0.00000001", "partial"},
		{"unpriced", domain.CategoryMoney{Total: domain.UnpricedMoney()}, "", "unpriced"},
		{"no usage", domain.CategoryMoney{Total: domain.NoMoneyData(), Complete: true}, "", "no_usage"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			d := csvDispatch("coder", "coder#1")
			d.Totals.Money = c.money

			assertCells(t, csvRow(t, d), map[string]string{"cost": c.cost, "cost_state": c.state})
		})
	}
}

// A digest can be edited by hand, so a run ID need not have the run ID format.
func TestExportCSV_HandEditedRunID_IsWrittenAsItIs(t *testing.T) {
	const id = "my run, edited"
	report := domain.Report{Runs: []domain.RunReport{csvRun(id, "n", csvDispatch("coder", "coder#1"))}}

	_, rows := exportCSVRows(t, app.CSVExportRequest{Report: report, RunIDs: []string{id}})

	assertKeys(t, rows, "|"+id+"|coder#1")
	assertCells(t, rows[0], map[string]string{"start_time_utc": ""})
}

func TestExportCSV_HoldsNoFreeTextOfAResponseOrTool(t *testing.T) {
	const secret = "SECRET-free-text"
	d := csvDispatch("coder", "coder#1")
	d.Invocation.ReasonCodes = domain.NewStatusReasonCodes([]string{"tests.weak"}, []string{secret})
	d.Invocation.ToolCalls = []domain.ToolCall{{CallID: secret, ToolName: secret}}
	d.Invocation.Usage = []domain.InvocationUsage{{Label: secret}}

	row := csvRow(t, d)

	for column, value := range row {
		if strings.Contains(value, "SECRET") {
			t.Errorf("column %s holds free text: %q", column, value)
		}
	}
	assertCells(t, row, map[string]string{"status_reason_codes": "tests.weak;malformed"})
}
