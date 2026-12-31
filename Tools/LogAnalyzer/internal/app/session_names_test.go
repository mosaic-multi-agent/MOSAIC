package app_test

// The session remembers names entered at export, and applies names entered
// earlier to a source loaded later.

import (
	"context"
	"errors"
	"reflect"
	"sync"
	"testing"

	"mosaic-log-analyzer/internal/app"
	"mosaic-log-analyzer/internal/domain"
)

// analyzeNames loads a source and fails the test unless a report is produced.
func analyzeNames(t *testing.T, e *digestEnv, req app.Request) app.Result {
	t.Helper()
	res, err := e.service().Analyze(context.Background(), req)
	if err != nil {
		t.Fatalf("Analyze: %v", err)
	}
	if res.Outcome != app.OutcomeReport {
		t.Fatalf("Outcome = %v, want OutcomeReport", res.Outcome)
	}
	return res
}

// exportNamed exports run A from the session stating name, expecting a written file.
func exportNamed(t *testing.T, e *digestEnv, sess *app.Session, name *string) {
	t.Helper()
	res, err := e.service().ExportSession(context.Background(), sess, namedReq("", name))
	if err != nil {
		t.Fatalf("ExportSession: %v", err)
	}
	if res.Status != app.ExportWritten {
		t.Fatalf("Status = %v, want ExportWritten", res.Status)
	}
}

// aggregateNames returns the names of the session aggregate's runs by run ID.
func aggregateNames(sess *app.Session) map[string]string {
	out := map[string]string{}
	for _, r := range sess.Aggregate().Runs {
		out[r.Run.ID] = r.DisplayName
	}
	return out
}

// lastWrittenNames returns the run names of the most recent digest write.
func lastWrittenNames(t *testing.T, e *digestEnv) map[string]string {
	t.Helper()
	if len(e.digests.writes) == 0 {
		t.Fatal("no digest was written")
	}
	out := map[string]string{}
	for _, r := range e.digests.writes[len(e.digests.writes)-1].d.Aggregate.Runs {
		out[r.Run.ID] = r.DisplayName
	}
	return out
}

func loadedLogSession(t *testing.T) (*digestEnv, app.Result) {
	t.Helper()
	e := logsWithTwoRunsAndBucket()
	return e, analyzeNames(t, e, app.Request{ExplicitPath: dgLogsPath})
}

func TestSessionNames_EnteredNameShowsInEveryLaterReport(t *testing.T) {
	cases := []struct {
		label  string
		report func(*app.Session) domain.Report
	}{
		{"re-pricing", func(s *app.Session) domain.Report { return s.Reprice() }},
		{"settings change", func(s *app.Session) domain.Report { return s.Reanalyze(domain.DefaultAnalysisSettings()) }},
	}
	for _, tc := range cases {
		t.Run(tc.label, func(t *testing.T) {
			e, loaded := loadedLogSession(t)
			exportNamed(t, e, loaded.Session, namePtr("  baseline "))

			report := tc.report(loaded.Session)

			requireName(t, report, dgRunA, "baseline")
			requireName(t, report, dgRunB, "")
		})
	}
}

func TestSessionNames_EnteredNameIsInTheAggregateAndEnteredNames(t *testing.T) {
	e, loaded := loadedLogSession(t)

	exportNamed(t, e, loaded.Session, namePtr("baseline"))

	if got := aggregateNames(loaded.Session); got[dgRunA] != "baseline" || got[dgRunB] != "" {
		t.Errorf("aggregate names = %v, want only run A named", got)
	}
	want := domain.RunNames{dgRunA: "baseline"}
	if got := loaded.Session.EnteredNames(); !reflect.DeepEqual(got, want) {
		t.Errorf("EnteredNames() = %v, want %v", got, want)
	}
}

func TestSessionNames_LaterExportsUseTheEnteredName(t *testing.T) {
	cases := []struct {
		label, runID string
	}{
		{"all runs", ""},
		{"the same run", dgRunA},
	}
	for _, tc := range cases {
		t.Run(tc.label, func(t *testing.T) {
			e, loaded := loadedLogSession(t)
			exportNamed(t, e, loaded.Session, namePtr("baseline"))

			_, err := e.service().ExportSession(context.Background(), loaded.Session,
				app.ExportRequest{RunID: tc.runID, OutPath: "/out/again.digest.json"})

			if err != nil {
				t.Fatalf("ExportSession: %v", err)
			}
			if got := lastWrittenNames(t, e)[dgRunA]; got != "baseline" {
				t.Errorf("later export name = %q, want baseline", got)
			}
		})
	}
}

func TestSessionNames_EnteredRemovalStaysRemoved(t *testing.T) {
	e := namedDigestSource("loaded name")
	loaded := analyzeNames(t, e, app.Request{ExplicitPath: nmSource})

	exportNamed(t, e, loaded.Session, namePtr(""))
	exportNamed(t, e, loaded.Session, nil)

	if got := lastWrittenNames(t, e)[dgRunA]; got != "" {
		t.Errorf("later export name = %q, want none", got)
	}
	requireName(t, loaded.Session.Reprice(), dgRunA, "")
	want := domain.RunNames{dgRunA: ""}
	if got := loaded.Session.EnteredNames(); !reflect.DeepEqual(got, want) {
		t.Errorf("EnteredNames() = %v, want %v", got, want)
	}
}

func TestSessionNames_NotStatedRecordsNothing(t *testing.T) {
	e := namedDigestSource("loaded name")
	loaded := analyzeNames(t, e, app.Request{ExplicitPath: nmSource})

	exportNamed(t, e, loaded.Session, nil)

	if got := loaded.Session.EnteredNames(); got != nil {
		t.Errorf("EnteredNames() = %v, want nil", got)
	}
}

func TestSessionNames_ExportThatWritesNothingChangesNoName(t *testing.T) {
	cancelled, cancel := context.WithCancel(context.Background())
	cancel()
	cases := []struct {
		label string
		ctx   context.Context
		setup func(*digestEnv)
		alter func(*app.ExportRequest)
	}{
		{"existing file", context.Background(), func(e *digestEnv) { e.digests.existing[exOut] = true }, nil},
		{"failed write", context.Background(), func(e *digestEnv) { e.digests.writeErr = errors.New("disk full") }, nil},
		{"cancelled", cancelled, nil, nil},
		{"invalid path", context.Background(), nil, func(r *app.ExportRequest) { r.OutPath = "runs.json" }},
		{"unknown run", context.Background(), nil, func(r *app.ExportRequest) { r.RunID = "20260909T000000Z-ffff" }},
	}
	for _, tc := range cases {
		t.Run(tc.label, func(t *testing.T) {
			e := namedDigestSource("loaded name")
			loaded := analyzeNames(t, e, app.Request{ExplicitPath: nmSource})
			if tc.setup != nil {
				tc.setup(e)
			}
			req := namedReq("", namePtr("rejected"))
			if tc.alter != nil {
				tc.alter(&req)
			}

			_, _ = e.service().ExportSession(tc.ctx, loaded.Session, req)

			if len(e.digests.writes) != 0 {
				t.Fatalf("writes = %d, want none", len(e.digests.writes))
			}
			requireName(t, loaded.Session.Reprice(), dgRunA, "loaded name")
			if got := loaded.Session.EnteredNames(); got != nil {
				t.Errorf("EnteredNames() = %v, want nil", got)
			}
		})
	}
}

func TestSessionNames_WhatWasHandedOutEarlierDoesNotChange(t *testing.T) {
	e := namedDigestSource("loaded name")
	loaded := analyzeNames(t, e, app.Request{ExplicitPath: nmSource})
	aggregate := loaded.Session.Aggregate()

	exportNamed(t, e, loaded.Session, namePtr("new name"))

	if got := aggregate.Runs[0].DisplayName; got != "loaded name" {
		t.Errorf("earlier aggregate name = %q, want it unchanged", got)
	}
	requireName(t, loaded.Report, dgRunA, "loaded name")
	if got := aggregateNames(loaded.Session)[dgRunA]; got != "new name" {
		t.Errorf("current aggregate name = %q, want new name", got)
	}
}

func TestSessionNames_EnteredNamesReturnsACopy(t *testing.T) {
	e, loaded := loadedLogSession(t)
	exportNamed(t, e, loaded.Session, namePtr("baseline"))

	loaded.Session.EnteredNames()[dgRunA] = "tampered"

	if got := loaded.Session.EnteredNames()[dgRunA]; got != "baseline" {
		t.Errorf("name after mutating the returned map = %q, want baseline", got)
	}
}

// Run with -race to check the unsynchronised access.
func TestSessionNames_ReadingDuringAnExportSeesOldOrNewName(t *testing.T) {
	e := namedDigestSource("old name")
	loaded := analyzeNames(t, e, app.Request{ExplicitPath: nmSource})
	stop := make(chan struct{})
	started := make(chan struct{})
	var startedOnce sync.Once
	signalStarted := func() { startedOnce.Do(func() { close(started) }) }
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		defer signalStarted()
		for {
			got := loaded.Session.Aggregate().Runs[0].DisplayName
			if got != "old name" && got != "new name" {
				t.Errorf("name seen during export = %q", got)
				return
			}
			loaded.Session.Reprice()
			signalStarted()
			select {
			case <-stop:
				return
			default:
			}
		}
	}()
	<-started

	exportNamed(t, e, loaded.Session, namePtr("new name"))
	close(stop)
	wg.Wait()

	requireName(t, loaded.Session.Reprice(), dgRunA, "new name")
}

func TestAnalyze_NamesEnteredEarlierWinOverTheLoadedCopy(t *testing.T) {
	e := newDigestEnv()
	e.digestFile(nmSource, dgDigest(dgT1,
		dgNamedRun(dgRunA, 1_000_000, "loaded A"),
		dgNamedRun(dgRunB, 2_000_000, "loaded B"),
		dgNamedRun(dgRunC, 3_000_000, "loaded C")))
	entered := domain.RunNames{dgRunA: "entered A", dgRunB: "", "20260909T000000Z-ffff": "elsewhere"}

	loaded := analyzeNames(t, e, app.Request{ExplicitPath: nmSource, DisplayNames: entered})

	requireName(t, loaded.Report, dgRunA, "entered A")
	requireName(t, loaded.Report, dgRunB, "")
	requireName(t, loaded.Report, dgRunC, "loaded C")
	requireName(t, loaded.Session.Reprice(), dgRunA, "entered A")
	if len(loaded.Report.Runs) != 3 {
		t.Errorf("runs = %v, want no run added for an unknown ID", dgRunIDs(loaded.Report))
	}
	if got := loaded.Session.EnteredNames(); !reflect.DeepEqual(got, entered) {
		t.Errorf("EnteredNames() = %v, want %v", got, entered)
	}
}

func TestAnalyze_NamesEnteredEarlierApplyToALogsSource(t *testing.T) {
	e := logsWithTwoRunsAndBucket()

	loaded := analyzeNames(t, e, app.Request{ExplicitPath: dgLogsPath, DisplayNames: domain.RunNames{dgRunA: "entered A"}})

	requireName(t, loaded.Report, dgRunA, "entered A")
	requireName(t, loaded.Report, dgRunB, "")
	requireName(t, loaded.Session.Reprice(), dgRunA, "entered A")
}

func TestAnalyze_EnteredNamesAreExportedFromTheNewSession(t *testing.T) {
	first, loaded := loadedLogSession(t)
	exportNamed(t, first, loaded.Session, namePtr("baseline"))
	later := namedDigestSource("name in the file")

	reloaded := analyzeNames(t, later, app.Request{ExplicitPath: nmSource, DisplayNames: loaded.Session.EnteredNames()})
	exportNamed(t, later, reloaded.Session, nil)

	if got := lastWrittenNames(t, later)[dgRunA]; got != "baseline" {
		t.Errorf("exported name = %q, want baseline", got)
	}
}
