package cli_test

// `continue` runs what is missing of a saved suite, or says why it cannot.

import (
	"errors"
	"regexp"
	"slices"
	"strings"
	"testing"

	"mosaic-agent-test/internal/cli"
	"mosaic-agent-test/internal/savedsuite"
	"mosaic-agent-test/internal/suite"
	"mosaic-agent-test/internal/suitecheck"
	"mosaic-agent-test/internal/suitesession"
)

func TestContinue_RunsTheSuiteAndClosesTheSession(t *testing.T) {
	sessions := newStoredSessions()

	r := runCommandLine(t, sessions, noUser(t), "continue", fakeSavedID)

	if r.code != cli.ExitSuccess {
		t.Errorf("exit = %d (%s), want %d", r.code, r.stderr.String(), cli.ExitSuccess)
	}
	if want := []string{"continue", "next"}; !slices.Equal(sessions.calls, want) {
		t.Fatalf("calls = %v, want %v", sessions.calls, want)
	}
	if got := sessions.continued[len(sessions.continued)-1].id; got != fakeSavedID {
		t.Errorf("continued %q, want %q", got, fakeSavedID)
	}
	if sessions.closed != 1 {
		t.Errorf("queue closed %d times, want 1", sessions.closed)
	}
	if sessions.options[0].Progress == nil {
		t.Error("the run got no progress sink")
	}
}

func TestContinue_SelectionIsWhatTheUserStated(t *testing.T) {
	tests := []struct {
		name  string
		flags []string
		want  suitesession.Selection
	}{
		{"nothing stated means as saved", nil, suitesession.Selection{}},
		{"harness and model", []string{"--harness", "opencode", "--subject-model", "other-model"},
			suitesession.Selection{HarnessID: "opencode", SubjectModel: "other-model"}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			sessions := newStoredSessions()

			runCommandLine(t, sessions, noUser(t), append([]string{"continue", fakeSavedID}, tc.flags...)...)

			requests := append(slices.Clone(sessions.checked), sessions.continued...)
			if len(requests) == 0 {
				t.Fatal("the saved suite was never checked or continued")
			}
			for _, req := range requests {
				if req.selection != tc.want {
					t.Errorf("selection = %+v, want %+v", req.selection, tc.want)
				}
			}
		})
	}
}

func TestContinue_FinishedSuiteWritesTheReportUnderTheSavedSuitePath(t *testing.T) {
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
			sessions := newStoredSessions()

			r := runCommandLine(t, sessions, noUser(t), append([]string{"continue", fakeSavedID}, tc.flags...)...)

			want := renderedJSON(t, sessions.outcomes[0].Report)
			if len(r.written) != 1 || string(r.written[tc.path]) != want {
				t.Errorf("written = %v, want the report at %q", r.written, tc.path)
			}
			if tc.flags == nil && !slices.Contains(r.pathsFor, savedSuitePath) {
				t.Errorf("default path asked for %v, want the saved suite's %q", r.pathsFor, savedSuitePath)
			}
		})
	}
}

func TestContinue_NoReportWritesNoFile(t *testing.T) {
	sessions := newStoredSessions()

	r := runCommandLine(t, sessions, noUser(t), "continue", fakeSavedID, "--no-report")

	if !slices.Contains(sessions.calls, "next") || len(r.written) != 0 {
		t.Errorf("calls %v, written %v; want a run and no file", sessions.calls, r.written)
	}
}

func TestContinue_PrintsTheReportInTheChosenFormat(t *testing.T) {
	sessions := newStoredSessions()

	r := runCommandLine(t, sessions, noUser(t), "continue", fakeSavedID, "--format", "json")

	if want := renderedJSON(t, sessions.outcomes[0].Report); r.stdout.String() != want {
		t.Errorf("stdout =\n%s\nwant exactly\n%s", r.stdout.String(), want)
	}
	if !strings.Contains(r.stderr.String(), progressMarker) {
		t.Errorf("stderr = %q, want the progress there", r.stderr.String())
	}
}

func TestContinue_TextFormatShowsProgressOnStandardOutput(t *testing.T) {
	sessions := newStoredSessions()

	r := runCommandLine(t, sessions, noUser(t), "continue", fakeSavedID)

	if !strings.Contains(r.stdout.String(), progressMarker) {
		t.Errorf("stdout = %q, want the progress in it", r.stdout.String())
	}
}

func TestContinue_FinishedRunKeepsTheExitCodesOfARun(t *testing.T) {
	sessions := newStoredSessions()
	sessions.outcomes = []suitesession.Outcome{outcomeOf(suite.EndComplete, failedTestResult("main"))}

	r := runCommandLine(t, sessions, noUser(t), "continue", fakeSavedID)

	if r.code != cli.ExitTestsFailed {
		t.Errorf("exit = %d, want %d", r.code, cli.ExitTestsFailed)
	}
}

func TestContinue_UnfinishedAgainWritesNoReportAndKeepsTheSuite(t *testing.T) {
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
			sessions := newStoredSessions()
			sessions.outcomes = []suitesession.Outcome{outcomeOf(tc.reason, passingResult("main"))}

			r := runCommandLine(t, sessions, noUser(t), "continue", fakeSavedID, "--format", "json")

			if r.code != tc.code {
				t.Errorf("exit = %d, want %d", r.code, tc.code)
			}
			if len(r.written) != 0 || r.stdout.Len() != 0 {
				t.Errorf("written %v, stdout %q; want neither", r.written, r.stdout.String())
			}
			if !strings.Contains(r.stderr.String(), fakeSavedID) || !progressThreeOfEight.MatchString(r.stderr.String()) {
				t.Errorf("stderr = %q, want the ID and progress 3 of 8", r.stderr.String())
			}
		})
	}
}

func TestContinue_RefusedShowsEveryReasonAndRunsNothing(t *testing.T) {
	for _, format := range []string{"text", "json"} {
		t.Run(format, func(t *testing.T) {
			sessions := newStoredSessions()
			sessions.refusals = []suitecheck.Refusal{
				{Kind: suitecheck.RefusalModel, Detail: "model-differs-detail"},
				{Kind: suitecheck.RefusalTestAdded, Detail: "added-test-detail"},
			}
			sessions.changed = []suitecheck.ChangedTest{{ID: "edited", Finished: 2}}

			r := runCommandLine(t, sessions, noUser(t), "continue", fakeSavedID, "--yes", "--format", format)

			if r.code != cli.ExitFailure {
				t.Errorf("exit = %d, want %d", r.code, cli.ExitFailure)
			}
			for _, want := range []string{"model-differs-detail", "added-test-detail"} {
				if !strings.Contains(r.stderr.String(), want) {
					t.Errorf("stderr = %q, want the reason %q", r.stderr.String(), want)
				}
			}
			if sessions.ran() || len(r.written) != 0 || r.stdout.Len() != 0 {
				t.Errorf("calls %v, written %v, stdout %q; want nothing done", sessions.calls, r.written, r.stdout.String())
			}
		})
	}
}

func TestContinue_UnavailableSavedSuiteIsReported(t *testing.T) {
	tests := []struct {
		name    string
		id      string
		openErr error
	}{
		{"unknown", "no-such-suite", nil},
		{"in use", fakeSavedID, savedsuite.ErrInUse},
		{"damaged", fakeSavedID, savedsuite.ErrDamaged},
		{"other failure", fakeSavedID, errors.New("fingerprint-failed")},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			sessions := newStoredSessions()
			sessions.openErr = tc.openErr

			r := runCommandLine(t, sessions, noUser(t), "continue", tc.id)

			if r.code != cli.ExitFailure {
				t.Errorf("exit = %d, want %d", r.code, cli.ExitFailure)
			}
			if r.stderr.Len() == 0 {
				t.Error("nothing was said on standard error")
			}
			if sessions.ran() || len(r.written) != 0 {
				t.Errorf("calls %v, written %v; want nothing done", sessions.calls, r.written)
			}
		})
	}
}

func TestContinue_NothingToRunSaysSoAndNamesTheReportCommand(t *testing.T) {
	for _, format := range []string{"text", "json"} {
		t.Run(format, func(t *testing.T) {
			sessions := newStoredSessions()
			sessions.nothingToRun = true

			r := runCommandLine(t, sessions, noUser(t), "continue", fakeSavedID, "--format", format)

			if r.code != cli.ExitSuccess {
				t.Errorf("exit = %d, want %d", r.code, cli.ExitSuccess)
			}
			said := r.stderr.String()
			if format == "text" {
				said += r.stdout.String()
			} else if r.stdout.Len() != 0 {
				t.Errorf("stdout = %q, want nothing as there is no report", r.stdout.String())
			}
			named := regexp.MustCompile(`\breport\b.*` + regexp.QuoteMeta(fakeSavedID))
			if !named.MatchString(said) {
				t.Errorf("said %q, want the report command with the ID", said)
			}
			if slices.Contains(sessions.calls, "next") || len(r.written) != 0 {
				t.Errorf("calls %v, written %v; want nothing run or written", sessions.calls, r.written)
			}
		})
	}
}

func TestContinue_ReopensAFinishedSuiteWhoseTestsChanged(t *testing.T) {
	sessions := newStoredSessions()
	sessions.summaries[0].Done = sessions.summaries[0].Planned
	sessions.changed = []suitecheck.ChangedTest{{ID: "edited", Finished: 2}}
	result := passingResult("main")
	result.SavedSuiteID = fakeSavedID
	sessions.outcomes = []suitesession.Outcome{{
		Suite:  suitesession.QueuedSuite{SavedSuiteID: fakeSavedID, SuiteID: "main", SuitePath: savedSuitePath, Done: 8, Planned: 8},
		Report: result,
		End:    suite.End{Reason: suite.EndComplete},
	}}

	r := runCommandLine(t, sessions, userTypes("y\n"), "continue", fakeSavedID)

	if r.code != cli.ExitSuccess || !slices.Contains(sessions.calls, "next") || len(r.written) != 1 {
		t.Errorf("exit %d, calls %v, written %v; want the reopened suite run and reported", r.code, sessions.calls, r.written)
	}
}
