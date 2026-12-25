package tui

// With the saved-suite service, a queue is saved as a whole before its first
// suite runs, and only finished suites get a report.

import (
	"bytes"
	"context"
	"errors"
	"regexp"
	"slices"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"mosaic-agent-test/internal/authoring"
	"mosaic-agent-test/internal/domain"
	"mosaic-agent-test/internal/preflight"
	"mosaic-agent-test/internal/report"
	"mosaic-agent-test/internal/savedsuite"
	"mosaic-agent-test/internal/suite"
	"mosaic-agent-test/internal/suitesession"
)

// causeOfTheEnd is the error of a suite ended by a changed subject or a failed
// save.
const causeOfTheEnd = "cause-of-the-end"

// progressThreeOfEight matches the progress of every queued mock suite.
var progressThreeOfEight = regexp.MustCompile(`\b3\s*(/|of)\s*8\b`)

// MockSessions runs each started suite to the end reason scripted for its path
// (default: complete) and records what was asked of it.
type MockSessions struct {
	diagnostics authoring.Report
	startErr    error
	ends        map[string]suite.EndReason

	started [][]suitesession.NewSuite
	calls   []string
	options []suitesession.RunOptions
	inputs  []preflight.Input
	reports map[string]report.Result // by suite path
	closed  int
}

func (s *MockSessions) Preflight(in preflight.Input) (preflight.Plan, authoring.Report, error) {
	s.calls = append(s.calls, "preflight:"+in.SuitePath)
	s.inputs = append(s.inputs, in)
	return fixturePlan(in.SuitePath), s.diagnostics, nil
}

func (s *MockSessions) Start(_ context.Context, suites []suitesession.NewSuite) (suitesession.Queue, error) {
	s.calls = append(s.calls, "start")
	s.started = append(s.started, suites)
	if s.startErr != nil {
		return nil, s.startErr
	}
	q := &mockQueue{sessions: s}
	for _, n := range suites {
		q.suites = append(q.suites, suitesession.QueuedSuite{
			SavedSuiteID: "saved-" + n.Input.SuitePath, SuiteID: n.Plan.Suite.ID,
			SuitePath: n.Input.SuitePath, Done: 3, Planned: 8,
		})
	}
	return q, nil
}

func (s *MockSessions) List() ([]savedsuite.Summary, error) { return nil, nil }

func (s *MockSessions) Check(context.Context, string, suitesession.Selection) (suitesession.Check, error) {
	return suitesession.Check{}, savedsuite.ErrNotFound
}

func (s *MockSessions) Continue(context.Context, string, suitesession.Selection, []string) (suitesession.Queue, error) {
	return nil, savedsuite.ErrNotFound
}

func (s *MockSessions) Report(string) (report.Result, error) {
	return report.Result{}, savedsuite.ErrNotFound
}

func (s *MockSessions) Delete(string) error { return savedsuite.ErrNotFound }

type mockQueue struct {
	sessions *MockSessions
	suites   []suitesession.QueuedSuite
	next     int
	ended    bool
}

func (q *mockQueue) Suites() []suitesession.QueuedSuite { return q.suites }

func (q *mockQueue) Next(_ context.Context, o suitesession.RunOptions) (suitesession.Outcome, bool) {
	if q.ended || q.next >= len(q.suites) {
		return suitesession.Outcome{}, false
	}
	queued := q.suites[q.next]
	q.next++
	reason, ok := q.sessions.ends[queued.SuitePath]
	if !ok {
		reason = suite.EndComplete
	}
	q.ended = reason != suite.EndComplete
	result := report.Result{SuiteID: queued.SuiteID, SavedSuiteID: queued.SavedSuiteID}
	if q.sessions.reports == nil {
		q.sessions.reports = map[string]report.Result{}
	}
	q.sessions.reports[queued.SuitePath] = result
	q.sessions.calls = append(q.sessions.calls, "run:"+queued.SuitePath)
	q.sessions.options = append(q.sessions.options, o)
	end := suite.End{Reason: reason}
	if reason == suite.EndSubjectChanged || reason == suite.EndSaveFailed {
		end.Err = errors.New(causeOfTheEnd)
	}
	return suitesession.Outcome{Suite: queued, Report: result, End: end}, true
}

func (q *mockQueue) Close() error {
	q.sessions.closed++
	return nil
}

// savedQueue is a model wired to MockSessions with two suites selected.
type savedQueue struct {
	sessions *MockSessions
	runner   *fakeSuiteRunner
	written  map[string][]byte
	model    Model
}

func newTestSavedQueue(t *testing.T, sessions *MockSessions) *savedQueue {
	t.Helper()
	q := &savedQueue{sessions: sessions, runner: newFakeSuiteRunner(), written: map[string][]byte{}}
	opts := newFixtureOptions([]string{"a.yaml", "b.yaml"}, q.runner)
	opts.Preflight = nil
	opts.Sessions = sessions
	opts.WorkspaceRoot = "sandboxes"
	opts.FixtureRoot = "shared-fixtures"
	opts.Retention = domain.RetainAlways
	opts.ReportPath = "placeholder.json"
	opts.ReportPathFor = func(suitePath string) string { return "report-" + suitePath + ".json" }
	opts.WriteFile = func(path string, data []byte) error {
		q.written[path] = data
		return nil
	}
	q.model = selectSuites(t, NewModel(opts), []int{0, 1})
	return q
}

// run confirms the settings and drives the model until nothing is left to do.
func (q *savedQueue) run(t *testing.T) {
	t.Helper()
	m, cmd := navigateThroughSettings(t, q.model)
	pending := []tea.Cmd{cmd}
	for steps := 0; len(pending) > 0 && steps < 100; steps++ {
		next := pending[0]
		pending = pending[1:]
		msg := runCmd(t, next)
		if batch, ok := msg.(tea.BatchMsg); ok {
			pending = append(pending, batch...)
			continue
		}
		if msg == nil {
			continue
		}
		var followUp tea.Cmd
		m, followUp = safeUpdate(t, m, msg)
		if followUp != nil {
			pending = append(pending, followUp)
		}
	}
	q.model = m
}

// shown is everything the user can read after the queue ended.
func (q *savedQueue) shown(t *testing.T) string {
	t.Helper()
	_, body, _ := q.model.FailureDetail()
	return strings.Join([]string{q.model.statusMsg, body, safeView(t, q.model)}, "\n")
}

func callsWithout(calls []string, prefix string) []string {
	return slices.DeleteFunc(slices.Clone(calls), func(c string) bool { return strings.HasPrefix(c, prefix) })
}

func TestSavedQueue_SavesAllSuitesBeforeTheFirstRuns(t *testing.T) {
	q := newTestSavedQueue(t, &MockSessions{})

	q.run(t)

	want := []string{"start", "run:a.yaml", "run:b.yaml"}
	if got := callsWithout(q.sessions.calls, "preflight:"); !slices.Equal(got, want) {
		t.Fatalf("calls = %v, want %v", got, want)
	}
	if len(q.sessions.started[0]) != 2 {
		t.Errorf("%d suites saved at once, want 2", len(q.sessions.started[0]))
	}
	if q.runner.called {
		t.Error("the suite runner was used beside the sessions")
	}
	if q.sessions.closed != 1 {
		t.Errorf("queue closed %d times, want 1", q.sessions.closed)
	}
	if q.model.Screen() != ScreenResults {
		t.Errorf("Screen() = %q, want %q", q.model.Screen(), ScreenResults)
	}
}

func TestSavedQueue_PassesTheSettingsOfTheRunToEverySavedSuite(t *testing.T) {
	q := newTestSavedQueue(t, &MockSessions{})
	repetitions, concurrency := 4, 7
	q.model.repetitions = &repetitions
	q.model.maxConcurrentRuns = &concurrency

	q.run(t)

	if len(q.sessions.started) != 1 {
		t.Fatalf("Start was called %d times, want 1", len(q.sessions.started))
	}
	for i, path := range []string{"a.yaml", "b.yaml"} {
		got := q.sessions.started[0][i]
		if got.Input.SuitePath != path || got.Input.HarnessID != "fake" || got.Plan.Suite.ID != path {
			t.Errorf("suite %d: input %+v, plan %q; want %q with its own plan", i, got.Input, got.Plan.Suite.ID, path)
		}
		if got.Input.FixtureRoot != "shared-fixtures" {
			t.Errorf("suite %d: fixture root = %q, want the configured one", i, got.Input.FixtureRoot)
		}
		if got.Input.Overrides.Repetitions == nil || *got.Input.Overrides.Repetitions != 4 {
			t.Errorf("suite %d: repetitions = %v, want 4", i, got.Input.Overrides.Repetitions)
		}
		if got.WorkspaceRoot != "sandboxes" || got.Retention != domain.RetainAlways || got.MaxConcurrentRuns != 7 {
			t.Errorf("suite %d: workspace %q, retention %q, concurrency %d; want sandboxes, %q, 7",
				i, got.WorkspaceRoot, got.Retention, got.MaxConcurrentRuns, domain.RetainAlways)
		}
	}
	if len(q.sessions.inputs) == 0 {
		t.Error("the sessions' preflight was not used")
	}
	for _, in := range q.sessions.inputs {
		if in.FixtureRoot != "shared-fixtures" {
			t.Errorf("preflight of %s: fixture root = %q, want the configured one", in.SuitePath, in.FixtureRoot)
		}
	}
	for i, o := range q.sessions.options {
		if o.Progress == nil || o.Pause == nil {
			t.Errorf("run %d: progress %v, pause %v; want both", i, o.Progress, o.Pause)
		}
	}
}

func TestSavedQueue_WritesTheReportOfEveryCompleteSuite(t *testing.T) {
	q := newTestSavedQueue(t, &MockSessions{})

	q.run(t)

	if len(q.written) != 2 {
		t.Fatalf("written = %v, want two reports", q.written)
	}
	if q.runner.called {
		t.Error("the suite runner was used beside the sessions")
	}
	for _, path := range []string{"a.yaml", "b.yaml"} {
		q.assertReportWritten(t, path)
	}
}

// assertReportWritten checks that the file of the suite at path holds the report
// its saved suite ended with.
func (q *savedQueue) assertReportWritten(t *testing.T, path string) {
	t.Helper()
	result, ran := q.sessions.reports[path]
	if !ran {
		t.Fatalf("no saved suite ran for %s; calls = %v", path, q.sessions.calls)
	}
	var want bytes.Buffer
	if err := report.RenderJSON(&want, result); err != nil {
		t.Fatal(err)
	}
	if got := q.written["report-"+path+".json"]; !bytes.Equal(got, want.Bytes()) {
		t.Errorf("report of %s = %q, want the saved suite's report", path, got)
	}
}

func TestSavedQueue_UnfinishedSuiteWritesNoReportAndEndsTheQueue(t *testing.T) {
	for _, reason := range []suite.EndReason{suite.EndStopped, suite.EndBlocked, suite.EndSubjectChanged, suite.EndSaveFailed} {
		t.Run(string(reason), func(t *testing.T) {
			q := newTestSavedQueue(t, &MockSessions{ends: map[string]suite.EndReason{"a.yaml": reason}})

			q.run(t)

			if len(q.written) != 0 {
				t.Errorf("an unfinished suite wrote %v", q.written)
			}
			if !slices.Contains(q.sessions.calls, "run:a.yaml") || slices.Contains(q.sessions.calls, "run:b.yaml") {
				t.Errorf("calls = %v, want only the first suite to run", q.sessions.calls)
			}
			if q.sessions.closed != 1 {
				t.Errorf("queue closed %d times, want 1", q.sessions.closed)
			}
			text := q.shown(t)
			if !strings.Contains(text, "saved-a.yaml") || !progressThreeOfEight.MatchString(text) {
				t.Errorf("shown = %q, want the saved suite's ID and its progress 3 of 8", text)
			}
			failed := reason == suite.EndSubjectChanged || reason == suite.EndSaveFailed
			if failed && !strings.Contains(text, causeOfTheEnd) {
				t.Errorf("shown = %q, want the cause of the end", text)
			}
		})
	}
}

func TestSavedQueue_LaterUnfinishedSuiteKeepsTheEarlierReport(t *testing.T) {
	q := newTestSavedQueue(t, &MockSessions{ends: map[string]suite.EndReason{"b.yaml": suite.EndStopped}})

	q.run(t)

	if len(q.written) != 1 {
		t.Errorf("written = %v, want only the report of a.yaml", q.written)
	}
	q.assertReportWritten(t, "a.yaml")
	if q.sessions.closed != 1 {
		t.Errorf("queue closed %d times, want 1", q.sessions.closed)
	}
	if text := q.shown(t); !strings.Contains(text, "saved-b.yaml") || !progressThreeOfEight.MatchString(text) {
		t.Errorf("shown = %q, want the unfinished saved suite's ID and its progress", text)
	}
}

func TestSavedQueue_ReportWriteFailureEndsAndClosesTheQueue(t *testing.T) {
	q := newTestSavedQueue(t, &MockSessions{})
	q.model.opts.WriteFile = func(string, []byte) error { return errors.New("disk-is-full") }

	q.run(t)

	if !slices.Contains(q.sessions.calls, "run:a.yaml") || slices.Contains(q.sessions.calls, "run:b.yaml") {
		t.Errorf("calls = %v, want only the first suite to run", q.sessions.calls)
	}
	if q.sessions.closed != 1 {
		t.Errorf("queue closed %d times, want 1", q.sessions.closed)
	}
	if text := q.shown(t); !strings.Contains(text, "disk-is-full") {
		t.Errorf("shown = %q, want the cause", text)
	}
}

func TestSavedQueue_PassesTheChosenCatalogFolderToEverySavedSuite(t *testing.T) {
	q := newTestSavedQueue(t, &MockSessions{})
	q.model.catalogFolder = "chosen-catalogue"
	// The settings screens write their own values back when confirmed.
	q.model = q.model.initSettingScreens()

	q.run(t)

	if len(q.sessions.started) != 1 || len(q.sessions.started[0]) != 2 {
		t.Fatalf("started = %+v, want one call with two suites", q.sessions.started)
	}
	for _, in := range q.sessions.inputs {
		if got := in.Overrides.CatalogFolder; got == nil || *got != "chosen-catalogue" {
			t.Errorf("preflight of %s: catalogue folder = %v, want the chosen one", in.SuitePath, got)
		}
	}
	for _, started := range q.sessions.started[0] {
		if got := started.Input.Overrides.CatalogFolder; got == nil || *got != "chosen-catalogue" {
			t.Errorf("saved %s: catalogue folder = %v, want the chosen one", started.Input.SuitePath, got)
		}
	}
	if len(q.sessions.inputs) == 0 {
		t.Error("the sessions' preflight was not used")
	}
}

func TestSavedQueue_EmptyReportPathWritesNothing(t *testing.T) {
	q := newTestSavedQueue(t, &MockSessions{})
	q.model.opts.ReportPathFor = nil
	q.model.reportPath = ""
	q.model = q.model.initSettingScreens()

	q.run(t)

	if len(q.sessions.reports) != 2 || len(q.written) != 0 {
		t.Errorf("ran %d suites, written %v; want both run and no file", len(q.sessions.reports), q.written)
	}
}

func TestSavedQueue_SaveFailureRunsNothingAndShowsTheCause(t *testing.T) {
	q := newTestSavedQueue(t, &MockSessions{startErr: errors.New("disk-is-full")})

	q.run(t)

	if len(q.sessions.options) != 0 || q.runner.called || len(q.written) != 0 {
		t.Errorf("calls %v, written %v; want no run and no report", q.sessions.calls, q.written)
	}
	if text := q.shown(t); !strings.Contains(text, "disk-is-full") {
		t.Errorf("shown = %q, want the cause", text)
	}
}

func TestSavedQueue_RejectedPreflightSavesNothing(t *testing.T) {
	var rejected authoring.Report
	rejected.Add(authoring.Diagnostic{Severity: authoring.SeverityError, Code: "invalid", Path: "a.yaml", Message: "broken-suite"})
	q := newTestSavedQueue(t, &MockSessions{diagnostics: rejected})

	q.run(t)

	if !slices.Contains(q.sessions.calls, "preflight:a.yaml") {
		t.Errorf("calls = %v, want the sessions' preflight", q.sessions.calls)
	}
	if len(q.sessions.started) != 0 {
		t.Errorf("a rejected queue was saved: %v", q.sessions.calls)
	}
	if q.model.Screen() != ScreenSuiteSelect {
		t.Errorf("Screen() = %q, want %q", q.model.Screen(), ScreenSuiteSelect)
	}
}
