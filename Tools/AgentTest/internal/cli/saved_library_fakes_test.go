package cli_test

// A saved-suite service holding scripted saved suites, and one command line
// run against it.

import (
	"bytes"
	"context"
	"io"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"mosaic-agent-test/internal/authoring"
	"mosaic-agent-test/internal/cli"
	"mosaic-agent-test/internal/domain"
	"mosaic-agent-test/internal/preflight"
	"mosaic-agent-test/internal/report"
	"mosaic-agent-test/internal/savedsuite"
	"mosaic-agent-test/internal/suite"
	"mosaic-agent-test/internal/suitecheck"
	"mosaic-agent-test/internal/suitesession"
)

const savedSuitePath = "/suites/main.suite.yaml"

// progressMarker is the test ID in the progress event a continued suite emits.
const progressMarker = "progress-marker-test"

type continueRequest struct {
	id        string
	selection suitesession.Selection
	confirmed []string
}

// MockStoredSessions behaves like the service over one scripted saved suite
// (fakeSavedID). The embedded outcomes are what a continued suite runs.
type MockStoredSessions struct {
	MockSessions

	summaries []savedsuite.Summary
	listErr   error

	refusals     []suitecheck.Refusal
	changed      []suitecheck.ChangedTest
	nothingToRun bool
	openErr      error // Check, Continue and Report fail with it
	deleteErr    error
	// lateChange is a change Check does not report: Continue asks for
	// confirmation of it whatever was confirmed.
	lateChange []suitecheck.ChangedTest

	result report.Result // what Report returns

	checked   []continueRequest
	continued []continueRequest
	reported  []string
	deleted   []string
}

// newStoredSessions holds one unfinished suite with 3 of 8 repetitions done.
func newStoredSessions() *MockStoredSessions {
	f := &MockStoredSessions{summaries: []savedsuite.Summary{unfinishedSummary(fakeSavedID)}}
	f.outcomes = []suitesession.Outcome{outcomeOf(suite.EndComplete, passingResult("main"))}
	f.outcomes[0].Suite.SuitePath = savedSuitePath
	f.events = []domain.ProgressEvent{{Kind: domain.ProgressTestStarted, TestID: progressMarker}}
	return f
}

func unfinishedSummary(id string) savedsuite.Summary {
	return savedsuite.Summary{
		ID:        id,
		SuiteID:   "main",
		HarnessID: "claude-code",
		Model:     "model-x",
		SuitePath: savedSuitePath,
		StartedAt: time.Date(2026, 3, 4, 12, 0, 0, 0, time.UTC),
		Done:      3,
		Planned:   8,
	}
}

func (f *MockStoredSessions) lookup(id string) error {
	if f.openErr != nil {
		return f.openErr
	}
	for _, s := range f.summaries {
		if s.ID == id {
			return nil
		}
	}
	return savedsuite.ErrNotFound
}

func (f *MockStoredSessions) List() ([]savedsuite.Summary, error) {
	return f.summaries, f.listErr
}

func (f *MockStoredSessions) Check(_ context.Context, id string, sel suitesession.Selection) (suitesession.Check, error) {
	f.checked = append(f.checked, continueRequest{id: id, selection: sel})
	if err := f.lookup(id); err != nil {
		return suitesession.Check{}, err
	}
	check := suitesession.Check{
		Outcome: suitecheck.Outcome{Refusals: f.refusals, Changed: f.changed},
		Summary: f.summaries[0],
	}
	if !f.nothingToRun {
		check.Remaining = 5
	}
	return check, nil
}

func (f *MockStoredSessions) Continue(_ context.Context, id string, sel suitesession.Selection, confirmed []string) (suitesession.Queue, error) {
	f.continued = append(f.continued, continueRequest{id: id, selection: sel, confirmed: confirmed})
	if err := f.lookup(id); err != nil {
		return nil, err
	}
	if len(f.refusals) > 0 {
		return nil, &suitesession.RefusedError{Refusals: f.refusals}
	}
	if len(f.lateChange) > 0 {
		return nil, &suitesession.ConfirmationError{Changed: f.lateChange}
	}
	for _, c := range f.changed {
		if !slices.Contains(confirmed, c.ID) {
			return nil, &suitesession.ConfirmationError{Changed: f.changed}
		}
	}
	if f.nothingToRun {
		return nil, suitesession.ErrNothingToRun
	}
	f.calls = append(f.calls, "continue")
	return &mockQueue{sessions: &f.MockSessions}, nil
}

func (f *MockStoredSessions) Report(id string) (report.Result, error) {
	f.reported = append(f.reported, id)
	if err := f.lookup(id); err != nil {
		return report.Result{}, err
	}
	return f.result, nil
}

func (f *MockStoredSessions) Delete(id string) error {
	if f.deleteErr != nil {
		return f.deleteErr
	}
	for _, s := range f.summaries {
		if s.ID == id {
			f.deleted = append(f.deleted, id)
			return nil
		}
	}
	return savedsuite.ErrNotFound
}

// ran reports whether any suite was opened or run.
func (f *MockStoredSessions) ran() bool {
	return slices.Contains(f.calls, "continue") || slices.Contains(f.calls, "next")
}

// commandRun is one command line run against a MockStoredSessions.
type commandRun struct {
	stdout, stderr bytes.Buffer
	written        map[string][]byte
	pathsFor       []string // suite paths the default report path was asked for
	code           int
}

// terminal is what the command line has for answers.
type terminal struct {
	input       io.Reader
	interactive bool
}

// noUser is a terminal nobody can answer on; reading it fails the test.
func noUser(t *testing.T) terminal {
	return terminal{input: forbiddenReader{t}}
}

// userTypes is a user who types input.
func userTypes(input string) terminal {
	return terminal{input: strings.NewReader(input), interactive: true}
}

type forbiddenReader struct{ t *testing.T }

func (r forbiddenReader) Read([]byte) (int, error) {
	r.t.Error("input was read although nobody was to be asked")
	return 0, io.EOF
}

// observedReader calls beforeAnswer at the first read, before the answer is
// delivered.
type observedReader struct {
	answer       io.Reader
	beforeAnswer func()
}

func (r *observedReader) Read(p []byte) (int, error) {
	if r.beforeAnswer != nil {
		r.beforeAnswer()
		r.beforeAnswer = nil
	}
	return r.answer.Read(p)
}

// execCommand runs args against sessions into r.
func (r *commandRun) execCommand(t *testing.T, o cli.Options, args []string) {
	t.Helper()
	r.code = cli.Execute(context.Background(), args, o)
}

func (r *commandRun) options(t *testing.T, sessions *MockStoredSessions, term terminal) cli.Options {
	t.Helper()
	r.written = map[string][]byte{}
	o := baseOptions(&r.stdout, &r.stderr,
		func(preflight.Input) (preflight.Plan, authoring.Report) {
			t.Error("a saved-suite command used Options.Preflight")
			return preflight.Plan{}, authoring.Report{}
		}, &fakeSuiteRunner{})
	o.Sessions = sessions
	o.Input = term.input
	o.Interactive = term.interactive
	o.ReportPathFor = func(suitePath string) string {
		r.pathsFor = append(r.pathsFor, suitePath)
		return "default-report.json"
	}
	o.WriteFile = func(path string, data []byte) error {
		r.written[path] = data
		return nil
	}
	return o
}

func runCommandLine(t *testing.T, sessions *MockStoredSessions, term terminal, args ...string) *commandRun {
	t.Helper()
	r := &commandRun{}
	r.execCommand(t, r.options(t, sessions, term), args)
	return r
}

// lineMatching reports whether one line of text holds fragment and matches re.
func lineMatching(text, fragment string, re *regexp.Regexp) bool {
	for _, line := range strings.Split(text, "\n") {
		if strings.Contains(line, fragment) && re.MatchString(line) {
			return true
		}
	}
	return false
}

func renderedJSON(t *testing.T, result report.Result) string {
	t.Helper()
	var buf bytes.Buffer
	if err := report.RenderJSON(&buf, result); err != nil {
		t.Fatal(err)
	}
	return buf.String()
}
