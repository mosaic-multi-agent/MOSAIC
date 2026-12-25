package cli_test

// A scripted saved-suite service that records what the command line asked of it.

import (
	"bytes"
	"context"
	"testing"

	"mosaic-agent-test/internal/authoring"
	"mosaic-agent-test/internal/cli"
	"mosaic-agent-test/internal/domain"
	"mosaic-agent-test/internal/preflight"
	"mosaic-agent-test/internal/report"
	"mosaic-agent-test/internal/savedsuite"
	"mosaic-agent-test/internal/suite"
	"mosaic-agent-test/internal/suitesession"
)

const fakeSavedID = "saved-suite-abc"

type MockSessions struct {
	diagnostics  authoring.Report
	preflightErr error
	startErr     error
	outcomes     []suitesession.Outcome
	events       []domain.ProgressEvent // emitted by each Next

	inputs  []preflight.Input
	started [][]suitesession.NewSuite
	calls   []string
	options []suitesession.RunOptions
	closed  int
}

func (f *MockSessions) Preflight(in preflight.Input) (preflight.Plan, authoring.Report, error) {
	f.inputs = append(f.inputs, in)
	plan := preflight.Plan{}
	plan.Suite.ID = "main"
	return plan, f.diagnostics, f.preflightErr
}

func (f *MockSessions) Start(_ context.Context, suites []suitesession.NewSuite) (suitesession.Queue, error) {
	f.calls = append(f.calls, "start")
	f.started = append(f.started, suites)
	if f.startErr != nil {
		return nil, f.startErr
	}
	return &mockQueue{sessions: f}, nil
}

func (f *MockSessions) List() ([]savedsuite.Summary, error) { return nil, nil }

func (f *MockSessions) Check(context.Context, string, suitesession.Selection) (suitesession.Check, error) {
	return suitesession.Check{}, savedsuite.ErrNotFound
}

func (f *MockSessions) Continue(context.Context, string, suitesession.Selection, []string) (suitesession.Queue, error) {
	return nil, savedsuite.ErrNotFound
}

func (f *MockSessions) Report(string) (report.Result, error) {
	return report.Result{}, savedsuite.ErrNotFound
}

func (f *MockSessions) Delete(string) error { return savedsuite.ErrNotFound }

type mockQueue struct {
	sessions *MockSessions
	next     int
	ended    bool
}

func (q *mockQueue) Suites() []suitesession.QueuedSuite {
	var suites []suitesession.QueuedSuite
	for _, o := range q.sessions.outcomes {
		suites = append(suites, o.Suite)
	}
	return suites
}

func (q *mockQueue) Next(_ context.Context, o suitesession.RunOptions) (suitesession.Outcome, bool) {
	if q.ended || q.next >= len(q.sessions.outcomes) {
		return suitesession.Outcome{}, false
	}
	q.sessions.calls = append(q.sessions.calls, "next")
	q.sessions.options = append(q.sessions.options, o)
	if o.Progress != nil {
		for _, ev := range q.sessions.events {
			o.Progress.Emit(ev)
		}
	}
	outcome := q.sessions.outcomes[q.next]
	q.next++
	q.ended = outcome.End.Reason != suite.EndComplete
	return outcome, true
}

func (q *mockQueue) Close() error {
	q.sessions.closed++
	return nil
}

// outcomeOf is a suite that ended for reason with result as its report.
func outcomeOf(reason suite.EndReason, result report.Result) suitesession.Outcome {
	result.SavedSuiteID = fakeSavedID
	return suitesession.Outcome{
		Suite:  suitesession.QueuedSuite{SavedSuiteID: fakeSavedID, SuiteID: "main", SuitePath: "main.suite.yaml", Done: 3, Planned: 8},
		Report: result,
		End:    suite.End{Reason: reason},
	}
}

// savedRun is one command line run against a MockSessions.
type savedRun struct {
	stdout, stderr bytes.Buffer
	sessions       *MockSessions
	written        map[string][]byte
	factory        *fakeSuiteFactory
	code           int
}

// runSaved runs `run main.suite.yaml` plus extra flags against sessions. The
// options' own Preflight and Suite must stay unused.
func runSaved(t *testing.T, sessions *MockSessions, extra ...string) *savedRun {
	t.Helper()
	r := &savedRun{sessions: sessions, written: map[string][]byte{}, factory: &fakeSuiteFactory{runner: &fakeSuiteRunner{}}}
	o := baseOptionsWithFactory(&r.stdout, &r.stderr,
		func(preflight.Input) (preflight.Plan, authoring.Report) {
			t.Error("run used Options.Preflight instead of the sessions")
			return preflight.Plan{}, authoring.Report{}
		}, r.factory.build)
	o.Sessions = sessions
	o.ReportPathFor = func(string) string { return "default-report.json" }
	o.WriteFile = func(path string, data []byte) error {
		r.written[path] = data
		return nil
	}
	args := append([]string{"run", "main.suite.yaml"}, extra...)
	r.code = cli.Execute(context.Background(), args, o)
	return r
}
