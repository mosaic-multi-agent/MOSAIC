package cli_test

// Results are dropped only after the user saw what will be lost and agreed.

import (
	"regexp"
	"slices"
	"strings"
	"testing"

	"mosaic-agent-test/internal/cli"
	"mosaic-agent-test/internal/suitecheck"
)

var (
	countSeventeen   = regexp.MustCompile(`\b17\b`)
	countTwentyThree = regexp.MustCompile(`\b23\b`)
)

func changedSessions() *MockStoredSessions {
	sessions := newStoredSessions()
	sessions.changed = []suitecheck.ChangedTest{
		{ID: "edited-login", Finished: 17},
		{ID: "edited-logout", Finished: 23},
	}
	return sessions
}

func assertAffectedShown(t *testing.T, text string) {
	t.Helper()
	if !lineMatching(text, "edited-login", countSeventeen) {
		t.Errorf("shown = %q, want edited-login with its 17 finished repetitions", text)
	}
	if !lineMatching(text, "edited-logout", countTwentyThree) {
		t.Errorf("shown = %q, want edited-logout with its 23 finished repetitions", text)
	}
}

func assertRestartConfirmed(t *testing.T, sessions *MockStoredSessions) {
	t.Helper()
	if !slices.Contains(sessions.calls, "next") {
		t.Fatalf("calls = %v, want the suite run", sessions.calls)
	}
	confirmed := sessions.continued[len(sessions.continued)-1].confirmed
	for _, id := range []string{"edited-login", "edited-logout"} {
		if !slices.Contains(confirmed, id) {
			t.Errorf("confirmed = %v, want %q in it", confirmed, id)
		}
	}
}

func TestContinueConfirm_ShowsTheAffectedTestsBeforeAsking(t *testing.T) {
	sessions := changedSessions()
	r := &commandRun{}
	var shown string
	var ranBeforeAnswer bool
	term := terminal{interactive: true}
	term.input = &observedReader{
		answer: strings.NewReader("y\n"),
		beforeAnswer: func() {
			shown = r.stderr.String()
			ranBeforeAnswer = sessions.ran()
		},
	}

	r.execCommand(t, r.options(t, sessions, term), []string{"continue", fakeSavedID})

	assertAffectedShown(t, shown)
	if ranBeforeAnswer {
		t.Error("the suite was opened before the user answered")
	}
}

func TestContinueConfirm_YesAnswersRestartTheChangedTests(t *testing.T) {
	for _, answer := range []string{"y\n", "yes\n"} {
		t.Run(strings.TrimSpace(answer), func(t *testing.T) {
			sessions := changedSessions()

			r := runCommandLine(t, sessions, userTypes(answer), "continue", fakeSavedID)

			assertRestartConfirmed(t, sessions)
			if r.code != cli.ExitSuccess {
				t.Errorf("exit = %d, want %d", r.code, cli.ExitSuccess)
			}
		})
	}
}

func TestContinueConfirm_AnyOtherAnswerCancels(t *testing.T) {
	for name, answer := range map[string]string{
		"no": "n\n", "empty line": "\n", "other word": "maybe\n", "longer word": "yess\n", "end of input": "",
	} {
		t.Run(name, func(t *testing.T) {
			sessions := changedSessions()

			r := runCommandLine(t, sessions, userTypes(answer), "continue", fakeSavedID)

			assertAffectedShown(t, r.stderr.String())
			if r.code != cli.ExitFailure {
				t.Errorf("exit = %d, want %d", r.code, cli.ExitFailure)
			}
			if sessions.ran() || len(r.written) != 0 {
				t.Errorf("calls %v, written %v; want nothing dropped or run", sessions.calls, r.written)
			}
		})
	}
}

func TestContinueConfirm_YesFlagAgreesWithoutAsking(t *testing.T) {
	sessions := changedSessions()

	r := runCommandLine(t, sessions, noUser(t), "continue", fakeSavedID, "--yes")

	assertAffectedShown(t, r.stderr.String())
	assertRestartConfirmed(t, sessions)
	if r.code != cli.ExitSuccess {
		t.Errorf("exit = %d, want %d", r.code, cli.ExitSuccess)
	}
}

func TestContinueConfirm_WithoutAUserNothingIsRunAndYesIsNamed(t *testing.T) {
	sessions := changedSessions()
	r := runCommandLine(t, sessions, noUser(t), "continue", fakeSavedID)

	if r.code != cli.ExitFailure {
		t.Errorf("exit = %d, want %d", r.code, cli.ExitFailure)
	}
	if !strings.Contains(r.stderr.String(), "--yes") {
		t.Errorf("stderr = %q, want --yes named", r.stderr.String())
	}
	assertAffectedShown(t, r.stderr.String())
	if sessions.ran() || len(r.written) != 0 {
		t.Errorf("calls %v, written %v; want nothing dropped or run", sessions.calls, r.written)
	}
}

func TestContinueConfirm_ATestChangedAfterTheAgreementRunsNothing(t *testing.T) {
	sessions := newStoredSessions()
	sessions.lateChange = []suitecheck.ChangedTest{{ID: "edited-late", Finished: 4}}

	r := runCommandLine(t, sessions, noUser(t), "continue", fakeSavedID, "--yes")

	if r.code != cli.ExitFailure {
		t.Errorf("exit = %d, want %d", r.code, cli.ExitFailure)
	}
	if !strings.Contains(r.stderr.String(), "edited-late") {
		t.Errorf("stderr = %q, want the changed test named", r.stderr.String())
	}
	if sessions.ran() || len(r.written) != 0 {
		t.Errorf("calls %v, written %v; want nothing dropped or run", sessions.calls, r.written)
	}
}

func TestContinueConfirm_JSONKeepsTheQuestionOffStandardOutput(t *testing.T) {
	sessions := changedSessions()

	r := runCommandLine(t, sessions, userTypes("y\n"), "continue", fakeSavedID, "--format", "json")

	if want := renderedJSON(t, sessions.outcomes[0].Report); r.stdout.String() != want {
		t.Errorf("stdout =\n%s\nwant only the report\n%s", r.stdout.String(), want)
	}
	assertAffectedShown(t, r.stderr.String())
}

func TestContinueConfirm_JSONCancelledLeavesStandardOutputEmpty(t *testing.T) {
	sessions := changedSessions()

	r := runCommandLine(t, sessions, userTypes("n\n"), "continue", fakeSavedID, "--format", "json")

	if r.stdout.Len() != 0 {
		t.Errorf("stdout = %q, want nothing", r.stdout.String())
	}
	assertAffectedShown(t, r.stderr.String())
}
