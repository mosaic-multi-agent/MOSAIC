package app_test

// Tests for Service.ExportCSV: which dispatches become rows, in which order, and
// what happens when nothing can or may be written.

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"testing"

	"mosaic-log-analyzer/internal/app"
	"mosaic-log-analyzer/internal/domain"
)

// MockCSVFileWriter implements domain.CSVFileWriter in memory: it keeps the table
// written per path and refuses to replace a path without overwrite.
type MockCSVFileWriter struct {
	existing map[string]bool
	files    map[string]domain.CSVTable
	calls    int
	failWith error
}

func (m *MockCSVFileWriter) WriteCSV(_ context.Context, path string, table domain.CSVTable, overwrite bool) error {
	m.calls++
	if m.failWith != nil {
		return m.failWith
	}
	_, written := m.files[path]
	if (m.existing[path] || written) && !overwrite {
		return fmt.Errorf("write %s: %w", path, domain.ErrCSVFileExists)
	}
	if m.files == nil {
		m.files = map[string]domain.CSVTable{}
	}
	m.files[path] = table
	return nil
}

var _ domain.CSVFileWriter = (*MockCSVFileWriter)(nil)

const (
	csvRunA = "20261031T073445Z-0ada"
	csvRunB = "20261101T080000Z-beef"
	csvRunC = "20261102T090000Z-cafe"
	csvOut  = "out/runs.csv"
)

// csvDispatch is a closed, successful dispatch without any usage.
func csvDispatch(typ, instance string) domain.Dispatch {
	ref := domain.AgentInstance(domain.AgentInstanceID(instance))
	ref.Type = typ
	return domain.Dispatch{Invocation: domain.Invocation{
		Actor:      ref,
		State:      domain.InvocationClosed,
		StatusCode: "SUCCESS",
	}}
}

func csvOpenDispatch(typ, instance string) domain.Dispatch {
	d := csvDispatch(typ, instance)
	d.Invocation.State = domain.InvocationOpen
	d.Invocation.StatusCode = ""
	return d
}

// csvRun groups the dispatches by type, types in order of first appearance.
func csvRun(id, name string, dispatches ...domain.Dispatch) domain.RunReport {
	run := domain.RunReport{Run: domain.NamedRun(id), DisplayName: name}
	at := map[string]int{}
	for _, d := range dispatches {
		typ := d.Invocation.Actor.Type
		i, ok := at[typ]
		if !ok {
			i = len(run.ByAgentType)
			at[typ] = i
			run.ByAgentType = append(run.ByAgentType, domain.AgentTypeGroup{AgentType: typ})
		}
		run.ByAgentType[i].Dispatches = append(run.ByAgentType[i].Dispatches, d)
	}
	return run
}

// csvThreeRuns has two dispatches in run A (one open), one in run B, none in run
// C, and an unattributable bucket with a dispatch.
func csvThreeRuns() domain.Report {
	bucket := csvRun("", "", csvDispatch("coder", "bucket#1"))
	bucket.Run = domain.UnattributableRun()
	return domain.Report{
		Runs: []domain.RunReport{
			csvRun(csvRunA, "baseline", csvDispatch("coder", "coder#1"), csvOpenDispatch("tester", "tester#2")),
			csvRun(csvRunB, "", csvDispatch("coder", "coder#3")),
			csvRun(csvRunC, "empty"),
		},
		Unattributable: &bucket,
	}
}

func exportCSVRows(t *testing.T, req app.CSVExportRequest) (app.CSVExportResult, []map[string]string) {
	t.Helper()
	w := &MockCSVFileWriter{}
	if req.OutPath == "" {
		req.OutPath = csvOut
	}
	res, err := app.New(app.Deps{CSVFiles: w}).ExportCSV(context.Background(), req)
	if err != nil {
		t.Fatalf("ExportCSV: %v", err)
	}
	if res.Status != app.CSVExportWritten {
		t.Fatalf("status = %v, want written (result %+v)", res.Status, res)
	}
	table, ok := w.files[req.OutPath]
	if !ok {
		t.Fatalf("nothing was written to %s", req.OutPath)
	}
	rows := make([]map[string]string, len(table.Rows))
	for i, cells := range table.Rows {
		if len(cells) != len(table.Header) {
			t.Fatalf("row %d has %d cells, header has %d", i, len(cells), len(table.Header))
		}
		rows[i] = map[string]string{}
		for j, name := range table.Header {
			rows[i][name] = cells[j]
		}
	}
	return res, rows
}

// csvKeys renders each row as "group|run_id|instance".
func csvKeys(rows []map[string]string) []string {
	keys := []string{}
	for _, r := range rows {
		keys = append(keys, r["group"]+"|"+r["run_id"]+"|"+r["instance"])
	}
	return keys
}

func assertKeys(t *testing.T, rows []map[string]string, want ...string) {
	t.Helper()
	if want == nil {
		want = []string{}
	}
	if got := csvKeys(rows); !reflect.DeepEqual(got, want) {
		t.Errorf("rows = %q, want %q", got, want)
	}
}

func assertCounts(t *testing.T, res app.CSVExportResult, rows, runs int) {
	t.Helper()
	if res.Rows != rows || res.Runs != runs {
		t.Errorf("result counts %d rows of %d runs, want %d rows of %d runs", res.Rows, res.Runs, rows, runs)
	}
}

func TestExportCSV_NoRunsGiven_WritesEveryDispatchOfAllNamedRuns(t *testing.T) {
	res, rows := exportCSVRows(t, app.CSVExportRequest{Report: csvThreeRuns()})

	assertKeys(t, rows,
		"|"+csvRunA+"|coder#1",
		"|"+csvRunA+"|tester#2",
		"|"+csvRunB+"|coder#3")
	assertCounts(t, res, 3, 3)
	if res.OutPath != csvOut {
		t.Errorf("OutPath = %q, want %q", res.OutPath, csvOut)
	}
}

func TestExportCSV_ChosenRuns_AreWrittenInReportOrderAndUnknownIDsIgnored(t *testing.T) {
	res, rows := exportCSVRows(t, app.CSVExportRequest{
		Report: csvThreeRuns(),
		RunIDs: []string{csvRunB, "no-such-run", csvRunA, csvRunB},
	})

	assertKeys(t, rows,
		"|"+csvRunA+"|coder#1",
		"|"+csvRunA+"|tester#2",
		"|"+csvRunB+"|coder#3")
	assertCounts(t, res, 3, 2)
}

func TestExportCSV_OneChosenRun_LeavesTheOthersOut(t *testing.T) {
	res, rows := exportCSVRows(t, app.CSVExportRequest{Report: csvThreeRuns(), RunIDs: []string{csvRunB}})

	assertKeys(t, rows, "|"+csvRunB+"|coder#3")
	assertCounts(t, res, 1, 1)
}

// Report order is by agent type, then the dispatches as listed; neither the
// instance numbers nor the type names give that order here.
func TestExportCSV_DispatchesOfARun_AreWrittenByAgentTypeInReportOrder(t *testing.T) {
	run := csvRun(csvRunA, "",
		csvDispatch("tester", "tester#9"), csvDispatch("coder", "coder#3"),
		csvDispatch("tester", "tester#2"), csvDispatch("coder", "coder#1"))

	_, rows := exportCSVRows(t, app.CSVExportRequest{Report: domain.Report{Runs: []domain.RunReport{run}}})

	assertKeys(t, rows,
		"|"+csvRunA+"|tester#9",
		"|"+csvRunA+"|tester#2",
		"|"+csvRunA+"|coder#3",
		"|"+csvRunA+"|coder#1")
}

func TestExportCSV_Groups_WriteRowsPerGroupInRequestOrder(t *testing.T) {
	res, rows := exportCSVRows(t, app.CSVExportRequest{
		Report: csvThreeRuns(),
		RunIDs: []string{csvRunC}, // ignored when groups are set
		Groups: []domain.RunGroup{
			{Name: "new", RunIDs: []string{csvRunB, csvRunA, csvRunB, "no-such-run"}},
			{Name: "old", RunIDs: []string{csvRunA}},
		},
	})

	assertKeys(t, rows,
		"new|"+csvRunA+"|coder#1",
		"new|"+csvRunA+"|tester#2",
		"new|"+csvRunB+"|coder#3",
		"old|"+csvRunA+"|coder#1",
		"old|"+csvRunA+"|tester#2")
	assertCounts(t, res, 5, 2)
}

func TestExportCSV_OneGroup_NamesTheGroupInEveryRow(t *testing.T) {
	_, rows := exportCSVRows(t, app.CSVExportRequest{
		Report: csvThreeRuns(),
		Groups: []domain.RunGroup{{Name: "only", RunIDs: []string{csvRunB}}},
	})

	assertKeys(t, rows, "only|"+csvRunB+"|coder#3")
}

func TestExportCSV_NoMatchingDispatch_StillWritesTheHeader(t *testing.T) {
	w := &MockCSVFileWriter{}

	res, err := app.New(app.Deps{CSVFiles: w}).ExportCSV(context.Background(), app.CSVExportRequest{
		Report: csvThreeRuns(), RunIDs: []string{csvRunC}, OutPath: csvOut,
	})

	if err != nil {
		t.Fatalf("ExportCSV: %v", err)
	}
	if res.Status != app.CSVExportWritten || res.Rows != 0 {
		t.Errorf("result = %+v, want written with 0 rows", res)
	}
	table := w.files[csvOut]
	if len(table.Header) == 0 || len(table.Rows) != 0 {
		t.Errorf("table = %+v, want a header and no rows", table)
	}
}

func TestExportCSV_PathThatIsNotACSVName_WritesNothing(t *testing.T) {
	w := &MockCSVFileWriter{}

	res, err := app.New(app.Deps{CSVFiles: w}).ExportCSV(context.Background(), app.CSVExportRequest{
		Report: csvThreeRuns(), OutPath: "out/runs.txt",
	})

	if err != nil {
		t.Fatalf("ExportCSV: %v", err)
	}
	want := app.CSVExportResult{Status: app.CSVExportInvalidPath, OutPath: "out/runs.txt"}
	if res != want || w.calls != 0 {
		t.Errorf("result = %+v with %d writes, want %+v and no write", res, w.calls, want)
	}
}

func TestExportCSV_ExistingFile_IsRefusedWithoutOverwrite(t *testing.T) {
	w := &MockCSVFileWriter{existing: map[string]bool{csvOut: true}}

	res, err := app.New(app.Deps{CSVFiles: w}).ExportCSV(context.Background(), app.CSVExportRequest{
		Report: csvThreeRuns(), OutPath: csvOut,
	})

	if err != nil {
		t.Fatalf("ExportCSV: %v", err)
	}
	want := app.CSVExportResult{Status: app.CSVExportFileExists, OutPath: csvOut}
	if res != want || len(w.files) != 0 {
		t.Errorf("result = %+v, files %v; want %+v and nothing written", res, w.files, want)
	}
}

func TestExportCSV_ExistingFile_IsReplacedWithOverwrite(t *testing.T) {
	w := &MockCSVFileWriter{existing: map[string]bool{csvOut: true}}

	res, err := app.New(app.Deps{CSVFiles: w}).ExportCSV(context.Background(), app.CSVExportRequest{
		Report: csvThreeRuns(), OutPath: csvOut, Overwrite: true,
	})

	if err != nil {
		t.Fatalf("ExportCSV: %v", err)
	}
	if res.Status != app.CSVExportWritten || len(w.files[csvOut].Rows) != 3 {
		t.Errorf("result = %+v, want the file replaced with 3 rows", res)
	}
}

func TestExportCSV_WriteFailure_IsAnError(t *testing.T) {
	boom := errors.New("disk full")
	w := &MockCSVFileWriter{failWith: boom}

	_, err := app.New(app.Deps{CSVFiles: w}).ExportCSV(context.Background(), app.CSVExportRequest{
		Report: csvThreeRuns(), OutPath: csvOut,
	})

	if !errors.Is(err, boom) {
		t.Errorf("err = %v, want the writer's error", err)
	}
}

func TestExportCSV_NoWriter_IsAnError(t *testing.T) {
	_, err := app.New(app.Deps{}).ExportCSV(context.Background(), app.CSVExportRequest{
		Report: csvThreeRuns(), OutPath: csvOut,
	})

	if err == nil {
		t.Error("an export without a writer must return an error")
	}
}

func TestExportCSV_CancelledContext_WritesNothing(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	w := &MockCSVFileWriter{}

	_, err := app.New(app.Deps{CSVFiles: w}).ExportCSV(ctx, app.CSVExportRequest{
		Report: csvThreeRuns(), OutPath: csvOut,
	})

	if !errors.Is(err, context.Canceled) || w.calls != 0 {
		t.Errorf("err = %v with %d writes, want context.Canceled and no write", err, w.calls)
	}
}
