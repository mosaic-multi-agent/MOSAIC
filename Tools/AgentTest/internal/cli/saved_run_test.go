package cli_test

// `run` saves the suite before it starts it, writes the report when every
// repetition is done, and otherwise says that the suite is saved.

import (
	"bytes"
	"errors"
	"io"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"mosaic-agent-test/internal/cli"
	"mosaic-agent-test/internal/domain"
	"mosaic-agent-test/internal/report"
	"mosaic-agent-test/internal/suite"
	"mosaic-agent-test/internal/suitesession"
)

// progressThreeOfEight matches the progress of outcomeOf.
var progressThreeOfEight = regexp.MustCompile(`\b3\s*(/|of)\s*8\b`)

func completeSessions() *MockSessions {
	return &MockSessions{outcomes: []suitesession.Outcome{outcomeOf(suite.EndComplete, passingResult("main"))}}
}

func TestSavedRun_SavesBeforeRunningAndClosesTheSession(t *testing.T) {
	r := runSaved(t, completeSessions())

	if want := []string{"start", "next"}; !slices.Equal(r.sessions.calls, want) {
		t.Errorf("calls = %v, want %v", r.sessions.calls, want)
	}
	if r.sessions.closed != 1 {
		t.Errorf("queue closed %d times, want 1", r.sessions.closed)
	}
	if r.factory.callCount() != 0 {
		t.Errorf("the suite factory was called %d times, want 0", r.factory.callCount())
	}
	if len(r.sessions.options) == 1 && r.sessions.options[0].Progress == nil {
		t.Error("the run got no progress sink")
	}
}

func TestSavedRun_PassesTheRunSettingsToTheSavedSuite(t *testing.T) {
	r := runSaved(t, completeSessions(),
		"--workspace-root", "sandboxes", "--keep-sandbox", "--max-concurrent-runs", "7",
		"--repetitions", "4", "--timeout", "90s", "--tests", "alpha,beta", "--fixtures", "fx")

	if len(r.sessions.started) != 1 || len(r.sessions.started[0]) != 1 {
		t.Fatalf("started = %+v, want one call with one suite", r.sessions.started)
	}
	got := r.sessions.started[0][0]
	if got.WorkspaceRoot != "sandboxes" || got.Retention != domain.RetainAlways || got.MaxConcurrentRuns != 7 {
		t.Errorf("workspace %q, retention %q, concurrency %d; want sandboxes, %q, 7",
			got.WorkspaceRoot, got.Retention, got.MaxConcurrentRuns, domain.RetainAlways)
	}
	in := got.Input
	if in.SuitePath != "main.suite.yaml" || in.HarnessID != "claude-code" || in.FixtureRoot != "fx" {
		t.Errorf("input = %+v, want the suite path, harness and fixture root of the invocation", in)
	}
	o := in.Overrides
	if o.Repetitions == nil || *o.Repetitions != 4 || o.Timeout == nil || *o.Timeout != 90*time.Second ||
		!slices.Equal(o.TestIDs, []string{"alpha", "beta"}) {
		t.Errorf("overrides = %+v, want the values of the flags", o)
	}
	if got.Plan.Suite.ID != "main" {
		t.Errorf("plan suite = %q, want the preflighted plan", got.Plan.Suite.ID)
	}
}

func TestSavedRun_SavedSuiteGetsTheConfiguredWorkspaceRootWithoutTheFlag(t *testing.T) {
	r := runSaved(t, completeSessions())

	if len(r.sessions.started) != 1 || len(r.sessions.started[0]) != 1 {
		t.Fatalf("started = %+v, want one call with one suite", r.sessions.started)
	}
	// The root baseOptionsWithFactory configures.
	if got := r.sessions.started[0][0].WorkspaceRoot; got != "workspace-root" {
		t.Errorf("WorkspaceRoot = %q, want the configured %q", got, "workspace-root")
	}
}

func TestSavedRun_CompleteRunWritesTheReportOfTheSavedSuite(t *testing.T) {
	tests := []struct {
		name  string
		flags []string
		path  string
	}{
		{"default path", nil, "default-report.json"},
		{"chosen path", []string{"--report-path", "chosen.json"}, "chosen.json"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			sessions := completeSessions()

			r := runSaved(t, sessions, tc.flags...)

			var want bytes.Buffer
			if err := report.RenderJSON(&want, sessions.outcomes[0].Report); err != nil {
				t.Fatal(err)
			}
			if len(r.written) != 1 || !bytes.Equal(r.written[tc.path], want.Bytes()) {
				t.Errorf("written = %v, want the saved suite's report at %q", r.written, tc.path)
			}
			if r.code != cli.ExitSuccess {
				t.Errorf("exit = %d, want %d", r.code, cli.ExitSuccess)
			}
		})
	}
}

func TestSavedRun_CompleteRunPrintsTheReportOfTheSavedSuite(t *testing.T) {
	four := 4
	tests := []struct {
		name        string
		flags       []string
		render      func(io.Writer, report.Result) error
		repetitions *int
	}{
		{"text", nil, report.RenderText, nil},
		{"json", []string{"--format", "json"}, report.RenderJSON, nil},
		{"text with repetitions", []string{"--repetitions", "4"}, report.RenderText, &four},
		{"json with repetitions", []string{"--format", "json", "--repetitions", "4"}, report.RenderJSON, &four},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			sessions := completeSessions()

			r := runSaved(t, sessions, tc.flags...)

			result := sessions.outcomes[0].Report
			result.EffectiveRepetitions = tc.repetitions
			var want bytes.Buffer
			if err := tc.render(&want, result); err != nil {
				t.Fatal(err)
			}
			if r.stdout.String() != want.String() {
				t.Errorf("stdout =\n%s\nwant exactly\n%s", r.stdout.String(), want.String())
			}
		})
	}
}

func TestSavedRun_PassesTheChosenHarnessModelAndRetention(t *testing.T) {
	r := runSaved(t, completeSessions(),
		"--harness", "opencode", "--subject-model", "chosen-subject", "--keep-sandbox-on-failure")

	if len(r.sessions.started) != 1 || len(r.sessions.started[0]) != 1 {
		t.Fatalf("started = %+v, want one call with one suite", r.sessions.started)
	}
	got := r.sessions.started[0][0]
	if got.Input.HarnessID != "opencode" || got.Input.Overrides.SubjectModel != "chosen-subject" {
		t.Errorf("harness %q, model %q; want opencode and chosen-subject",
			got.Input.HarnessID, got.Input.Overrides.SubjectModel)
	}
	if got.Retention != domain.RetainOnFailure {
		t.Errorf("retention = %q, want %q", got.Retention, domain.RetainOnFailure)
	}
}

func TestSavedRun_NoReportSuppressesTheFile(t *testing.T) {
	r := runSaved(t, completeSessions(), "--no-report")

	if len(r.sessions.started) != 1 || len(r.written) != 0 {
		t.Errorf("started %d, written %v; want a saved run and no file", len(r.sessions.started), r.written)
	}
}

func TestSavedRun_CompleteRunKeepsTheExitCodesOfARun(t *testing.T) {
	sessions := &MockSessions{outcomes: []suitesession.Outcome{outcomeOf(suite.EndComplete, failedTestResult("main"))}}

	r := runSaved(t, sessions)

	if r.code != cli.ExitTestsFailed {
		t.Errorf("exit = %d, want %d", r.code, cli.ExitTestsFailed)
	}
}

func TestSavedRun_UnfinishedRunWritesNoReportAndSaysItIsSaved(t *testing.T) {
	tests := []struct {
		reason suite.EndReason
		code   int
	}{
		{suite.EndStopped, cli.ExitUnfinished},
		{suite.EndBlocked, cli.ExitUnfinished},
		{suite.EndSubjectChanged, cli.ExitFailure},
		{suite.EndSaveFailed, cli.ExitFailure},
	}
	for _, tc := range tests {
		t.Run(string(tc.reason), func(t *testing.T) {
			outcome := outcomeOf(tc.reason, passingResult("main"))
			if tc.code == cli.ExitFailure {
				outcome.End.Err = errors.New("cause-of-the-end")
			}
			sessions := &MockSessions{outcomes: []suitesession.Outcome{outcome}}

			r := runSaved(t, sessions, "--report-path", "chosen.json")

			if len(r.written) != 0 {
				t.Errorf("an unfinished run wrote %v", r.written)
			}
			if r.code != tc.code {
				t.Errorf("exit = %d, want %d", r.code, tc.code)
			}
			notice := r.stderr.String()
			if !strings.Contains(notice, fakeSavedID) || !progressThreeOfEight.MatchString(notice) {
				t.Errorf("stderr = %q, want the saved suite's ID and its progress 3 of 8", notice)
			}
			if outcome.End.Err != nil && !strings.Contains(notice, "cause-of-the-end") {
				t.Errorf("stderr = %q, want the cause of the end", notice)
			}
		})
	}
}

func TestSavedRun_UnfinishedJSONRunLeavesStandardOutputEmpty(t *testing.T) {
	sessions := &MockSessions{outcomes: []suitesession.Outcome{outcomeOf(suite.EndStopped, passingResult("main"))}}

	r := runSaved(t, sessions, "--format", "json")

	if r.stdout.Len() != 0 {
		t.Errorf("stdout = %q, want nothing", r.stdout.String())
	}
	if !strings.Contains(r.stderr.String(), fakeSavedID) {
		t.Errorf("stderr = %q, want the notice", r.stderr.String())
	}
}

func TestSavedRun_FailureBeforeTheRunStartsNothingAndWritesNothing(t *testing.T) {
	tests := []struct {
		name     string
		sessions *MockSessions
		code     int
		calls    []string
	}{
		{"saving fails", &MockSessions{startErr: errors.New("disk-is-full")}, cli.ExitFailure, []string{"start"}},
		{"harness unavailable", &MockSessions{preflightErr: errors.New("disk-is-full")}, cli.ExitFailure, nil},
		{"preflight rejects", &MockSessions{diagnostics: failingReport()}, cli.ExitPreflight, nil},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			r := runSaved(t, tc.sessions)

			if r.code != tc.code {
				t.Errorf("exit = %d, want %d", r.code, tc.code)
			}
			if !slices.Equal(r.sessions.calls, tc.calls) || len(r.written) != 0 {
				t.Errorf("calls %v, written %v; want calls %v and no file", r.sessions.calls, r.written, tc.calls)
			}
			if r.stderr.Len() == 0 {
				t.Error("nothing was said on standard error")
			}
		})
	}
}

func TestSavedRun_SavedSuitesFlagIsAccepted(t *testing.T) {
	r := runSaved(t, completeSessions(), "--saved-suites", "somewhere")

	if r.code != cli.ExitSuccess {
		t.Errorf("exit = %d (%s), want %d", r.code, r.stderr.String(), cli.ExitSuccess)
	}
}
