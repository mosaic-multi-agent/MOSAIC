package app_test

// Setting, keeping and removing the display name of the run in a single-run export.

import (
	"context"
	"reflect"
	"testing"

	"mosaic-log-analyzer/internal/app"
	"mosaic-log-analyzer/internal/domain"
)

const nmSource = "/src/named.digest.json"

func namePtr(s string) *string { return &s }

// namedReq builds a single-run export of run A from path stating the given name.
func namedReq(path string, name *string) app.ExportRequest {
	return app.ExportRequest{ExplicitPath: path, RunID: dgRunA, OutPath: exOut, DisplayName: name}
}

// namedDigestSource scripts a digest source holding run A with the given name.
func namedDigestSource(name string) *digestEnv {
	e := newDigestEnv()
	e.digestFile(nmSource, dgDigest(dgT1, dgNamedRun(dgRunA, 1_000_000, name)))
	return e
}

// writtenRun requires one write holding exactly one run and returns it.
func writtenRun(t *testing.T, e *digestEnv) domain.RunAggregate {
	t.Helper()
	w := onlyWrite(t, e)
	if len(w.d.Aggregate.Runs) != 1 {
		t.Fatalf("written runs = %v, want exactly one", digestRunIDs(w.d))
	}
	return w.d.Aggregate.Runs[0]
}

func TestExportName_StatedNameIsWrittenWithTheRun(t *testing.T) {
	cases := []struct {
		label, before, stated, want string
	}{
		{"set on an unnamed run", "", "baseline", "baseline"},
		{"changed", "old name", "new name", "new name"},
		{"normalised", "", "  my\n\trun  ", "my run"},
		{"quotes and non-ASCII kept", "", "a \"b\", c \u00e9 \U0001F600", "a \"b\", c \u00e9 \U0001F600"},
		{"removed by empty", "old name", "", ""},
		{"removed by blank", "old name", " \t\n ", ""},
	}
	for _, tc := range cases {
		t.Run(tc.label, func(t *testing.T) {
			e := namedDigestSource(tc.before)

			res := doExport(t, e, namedReq(nmSource, namePtr(tc.stated)))

			if res.Status != app.ExportWritten || res.RunsWritten != 1 {
				t.Fatalf("result = %+v, want written with 1 run", res)
			}
			got := writtenRun(t, e)
			if got.DisplayName != tc.want {
				t.Errorf("written name = %q, want %q", got.DisplayName, tc.want)
			}
			if got.Run != domain.NamedRun(dgRunA) {
				t.Errorf("written run = %+v, want the run ID unchanged", got.Run)
			}
		})
	}
}

func TestExportName_NotStated_KeepsTheCurrentName(t *testing.T) {
	e := namedDigestSource("kept name")

	doExport(t, e, namedReq(nmSource, nil))

	if got := writtenRun(t, e).DisplayName; got != "kept name" {
		t.Errorf("written name = %q, want %q", got, "kept name")
	}
}

func TestExportName_StatedName_LeavesTheFiguresAsWithoutAName(t *testing.T) {
	plain := logsWithTwoRunsAndBucket()
	doExport(t, plain, exportReq(dgRunA))
	named := logsWithTwoRunsAndBucket()

	req := exportReq(dgRunA)
	req.DisplayName = namePtr("baseline")
	doExport(t, named, req)

	want := writtenRun(t, plain)
	got := writtenRun(t, named)
	if got.DisplayName != "baseline" {
		t.Fatalf("written name = %q, want baseline", got.DisplayName)
	}
	got.DisplayName = ""
	if !reflect.DeepEqual(got, want) {
		t.Errorf("run apart from its name = %+v, want %+v", got, want)
	}
}

func TestExportName_WithoutRunID_IsRefused(t *testing.T) {
	cases := []struct {
		label, stated string
	}{
		{"a name", "baseline"},
		{"an empty name", ""},
	}
	for _, tc := range cases {
		t.Run(tc.label, func(t *testing.T) {
			e := logsWithTwoRunsAndBucket()
			req := exportReq("")
			req.DisplayName = namePtr(tc.stated)

			res := doExport(t, e, req)

			if res.Status != app.ExportNameWithoutRun {
				t.Errorf("Status = %v, want ExportNameWithoutRun", res.Status)
			}
			if len(e.digests.writes) != 0 || len(e.digests.readCalls) != 0 {
				t.Errorf("nothing may be resolved or written; writes=%d reads=%v", len(e.digests.writes), e.digests.readCalls)
			}
		})
	}
}

func TestExportName_InvalidPathIsReportedBeforeNameWithoutRun(t *testing.T) {
	e := logsWithTwoRunsAndBucket()
	req := exportReq("")
	req.OutPath = "runs.json"
	req.DisplayName = namePtr("baseline")

	res := doExport(t, e, req)

	if res.Status != app.ExportInvalidPath {
		t.Errorf("Status = %v, want ExportInvalidPath", res.Status)
	}
}

func TestExportSessionName_WithoutRunID_IsRefused(t *testing.T) {
	e := logsWithTwoRunsAndBucket()
	loaded := analyzeNames(t, e, app.Request{ExplicitPath: dgLogsPath})

	res, err := e.service().ExportSession(context.Background(), loaded.Session,
		app.ExportRequest{OutPath: exOut, DisplayName: namePtr("baseline")})

	if err != nil {
		t.Fatalf("ExportSession: %v", err)
	}
	if res.Status != app.ExportNameWithoutRun || len(e.digests.writes) != 0 {
		t.Errorf("status=%v writes=%d, want ExportNameWithoutRun and nothing written", res.Status, len(e.digests.writes))
	}
}

func TestExportName_AllRuns_KeepsTheNamesTheRunsHave(t *testing.T) {
	e := newDigestEnv()
	e.digestFile(nmSource, dgDigest(dgT1,
		dgNamedRun(dgRunA, 1_000_000, "first"), dgNamedRun(dgRunB, 2_000_000, "")))

	doExport(t, e, app.ExportRequest{ExplicitPath: nmSource, OutPath: exOut})

	runs := onlyWrite(t, e).d.Aggregate.Runs
	if len(runs) != 2 || runs[0].DisplayName != "first" || runs[1].DisplayName != "" {
		t.Errorf("written runs = %+v, want names %q and none", runs, "first")
	}
}
