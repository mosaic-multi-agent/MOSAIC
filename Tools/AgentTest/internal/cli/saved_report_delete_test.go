package cli_test

// `report` creates the report of a saved suite; `delete` removes a saved
// suite.

import (
	"bytes"
	"slices"
	"strings"
	"testing"

	"mosaic-agent-test/internal/cli"
	"mosaic-agent-test/internal/report"
	"mosaic-agent-test/internal/savedsuite"
)

func partialResult() report.Result {
	result := failedTestResult("main")
	result.Partial = true
	result.DoneRepetitions = 3
	result.PlannedRepetitions = 8
	result.SavedSuiteID = fakeSavedID
	return result
}

func reportSessions() *MockStoredSessions {
	sessions := newStoredSessions()
	sessions.result = partialResult()
	return sessions
}

func TestReport_WritesThePartialReportAndNamesTheFile(t *testing.T) {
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
			sessions := reportSessions()

			r := runCommandLine(t, sessions, noUser(t), append([]string{"report", fakeSavedID}, tc.flags...)...)

			// A report was created, whatever the verdicts in it are.
			if r.code != cli.ExitSuccess {
				t.Errorf("exit = %d (%s), want %d", r.code, r.stderr.String(), cli.ExitSuccess)
			}
			if !slices.Equal(sessions.reported, []string{fakeSavedID}) || sessions.ran() {
				t.Errorf("reported %v, calls %v; want the report alone", sessions.reported, sessions.calls)
			}
			written := string(r.written[tc.path])
			if len(r.written) != 1 || written != renderedJSON(t, sessions.result) {
				t.Fatalf("written = %v, want the report at %q", r.written, tc.path)
			}
			if !strings.Contains(written, `"partial": true`) {
				t.Errorf("report = %s, want it marked as partial", written)
			}
			if !strings.Contains(r.stdout.String()+r.stderr.String(), tc.path) {
				t.Errorf("output does not name the written file %q", tc.path)
			}
			if tc.flags == nil && !slices.Equal(r.pathsFor, []string{savedSuitePath}) {
				t.Errorf("default path asked for %v, want the saved suite's %q", r.pathsFor, savedSuitePath)
			}
		})
	}
}

func TestReport_PrintsTheReportAsText(t *testing.T) {
	sessions := reportSessions()

	r := runCommandLine(t, sessions, noUser(t), "report", fakeSavedID)

	var want bytes.Buffer
	if err := report.RenderText(&want, sessions.result); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(r.stdout.String(), want.String()) {
		t.Errorf("stdout =\n%s\nwant the report\n%s", r.stdout.String(), want.String())
	}
}

func TestReport_JSONStandardOutputHoldsOnlyTheReport(t *testing.T) {
	sessions := reportSessions()

	r := runCommandLine(t, sessions, noUser(t), "report", fakeSavedID, "--format", "json")

	if want := renderedJSON(t, sessions.result); r.stdout.String() != want {
		t.Errorf("stdout =\n%s\nwant exactly\n%s", r.stdout.String(), want)
	}
	if !strings.Contains(r.stderr.String(), "default-report.json") {
		t.Errorf("stderr = %q, want the written file named", r.stderr.String())
	}
}

func TestReport_NoReportWritesNoFile(t *testing.T) {
	sessions := reportSessions()

	r := runCommandLine(t, sessions, noUser(t), "report", fakeSavedID, "--no-report", "--format", "json")

	if r.code != cli.ExitSuccess || len(r.written) != 0 {
		t.Errorf("exit %d, written %v; want success and no file", r.code, r.written)
	}
	if want := renderedJSON(t, sessions.result); r.stdout.String() != want {
		t.Errorf("stdout = %q, want the report", r.stdout.String())
	}
}

func TestReport_UnavailableSavedSuiteWritesNothing(t *testing.T) {
	tests := []struct {
		name    string
		id      string
		openErr error
	}{
		{"unknown", "no-such-suite", nil},
		{"damaged", fakeSavedID, savedsuite.ErrDamaged},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			sessions := reportSessions()
			sessions.openErr = tc.openErr

			r := runCommandLine(t, sessions, noUser(t), "report", tc.id, "--format", "json")

			if r.code != cli.ExitFailure {
				t.Errorf("exit = %d, want %d", r.code, cli.ExitFailure)
			}
			if len(r.written) != 0 || r.stdout.Len() != 0 || r.stderr.Len() == 0 {
				t.Errorf("written %v, stdout %q, stderr %q; want only a message",
					r.written, r.stdout.String(), r.stderr.String())
			}
		})
	}
}

// deleteSessions holds the named suite after one that must stay and has a
// different progress.
func deleteSessions() *MockStoredSessions {
	sessions := newStoredSessions()
	other := unfinishedSummary("saved-other")
	other.Done, other.Planned = 1, 9
	sessions.summaries = append([]savedsuite.Summary{other}, sessions.summaries...)
	return sessions
}

func TestDelete_NamesTheSuiteWithItsProgressBeforeAsking(t *testing.T) {
	sessions := deleteSessions()
	r := &commandRun{}
	var shown string
	var deletedBeforeAnswer int
	term := terminal{interactive: true, input: &observedReader{
		answer: strings.NewReader("y\n"),
		beforeAnswer: func() {
			shown = r.stderr.String()
			deletedBeforeAnswer = len(sessions.deleted)
		},
	}}

	r.execCommand(t, r.options(t, sessions, term), []string{"delete", fakeSavedID})

	if !lineMatching(shown, fakeSavedID, progressThreeOfEight) {
		t.Errorf("shown before the question = %q, want the suite with progress 3 of 8", shown)
	}
	if deletedBeforeAnswer != 0 {
		t.Error("deleted before the user answered")
	}
}

func TestDelete_AgreedRemovesExactlyTheNamedSuite(t *testing.T) {
	tests := []struct {
		name  string
		term  func(*testing.T) terminal
		flags []string
	}{
		{"answer y", func(*testing.T) terminal { return userTypes("y\n") }, nil},
		{"answer yes", func(*testing.T) terminal { return userTypes("yes\n") }, nil},
		{"--yes without a user", noUser, []string{"--yes"}},
		{"--yes with a user", func(t *testing.T) terminal {
			term := noUser(t)
			term.interactive = true
			return term
		}, []string{"--yes"}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			sessions := deleteSessions()

			r := runCommandLine(t, sessions, tc.term(t), append([]string{"delete", fakeSavedID}, tc.flags...)...)

			if !slices.Equal(sessions.deleted, []string{fakeSavedID}) {
				t.Errorf("deleted = %v, want exactly %q", sessions.deleted, fakeSavedID)
			}
			if r.code != cli.ExitSuccess {
				t.Errorf("exit = %d (%s), want %d", r.code, r.stderr.String(), cli.ExitSuccess)
			}
		})
	}
}

func TestDelete_FinishedAndDamagedSuitesCanBeDeleted(t *testing.T) {
	finished := unfinishedSummary(fakeSavedID)
	finished.Done = finished.Planned
	damaged := unfinishedSummary(fakeSavedID)
	damaged.Problem = "manifest-is-cut-short"
	for name, summary := range map[string]savedsuite.Summary{"finished": finished, "damaged": damaged} {
		t.Run(name, func(t *testing.T) {
			sessions := newStoredSessions()
			sessions.summaries = []savedsuite.Summary{summary}

			r := runCommandLine(t, sessions, noUser(t), "delete", fakeSavedID, "--yes")

			if r.code != cli.ExitSuccess || !slices.Equal(sessions.deleted, []string{fakeSavedID}) {
				t.Errorf("exit %d, deleted %v; want it deleted", r.code, sessions.deleted)
			}
		})
	}
}

func TestDelete_NotConfirmedDeletesNothing(t *testing.T) {
	for name, answer := range map[string]string{"no": "n\n", "other word": "sure\n", "end of input": ""} {
		t.Run(name, func(t *testing.T) {
			sessions := deleteSessions()

			r := runCommandLine(t, sessions, userTypes(answer), "delete", fakeSavedID)

			if len(sessions.deleted) != 0 || r.code != cli.ExitFailure {
				t.Errorf("deleted %v, exit %d; want nothing deleted and %d", sessions.deleted, r.code, cli.ExitFailure)
			}
		})
	}
}

func TestDelete_WithoutAUserDeletesNothingAndNamesYes(t *testing.T) {
	sessions := deleteSessions()

	r := runCommandLine(t, sessions, noUser(t), "delete", fakeSavedID)

	if len(sessions.deleted) != 0 || r.code != cli.ExitFailure {
		t.Errorf("deleted %v, exit %d; want nothing deleted and %d", sessions.deleted, r.code, cli.ExitFailure)
	}
	if !strings.Contains(r.stderr.String(), "--yes") {
		t.Errorf("stderr = %q, want --yes named", r.stderr.String())
	}
}

func TestDelete_UnavailableSavedSuiteIsReported(t *testing.T) {
	tests := []struct {
		name      string
		id        string
		deleteErr error
	}{
		{"unknown", "no-such-suite", nil},
		{"in use", fakeSavedID, savedsuite.ErrInUse},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			sessions := deleteSessions()
			sessions.deleteErr = tc.deleteErr

			r := runCommandLine(t, sessions, noUser(t), "delete", tc.id, "--yes")

			if r.code != cli.ExitFailure {
				t.Errorf("exit = %d, want %d", r.code, cli.ExitFailure)
			}
			if r.stderr.Len() == 0 || len(sessions.deleted) != 0 {
				t.Errorf("stderr %q, deleted %v; want a message and nothing deleted", r.stderr.String(), sessions.deleted)
			}
		})
	}
}
