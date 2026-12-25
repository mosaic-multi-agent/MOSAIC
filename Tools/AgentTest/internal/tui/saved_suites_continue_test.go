package tui

// Continuing and reopening a saved suite from the list: allowed, refused,
// confirmed and cancelled, and what the run then shows.

import (
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"mosaic-agent-test/internal/domain"
	"mosaic-agent-test/internal/savedsuite"
	"mosaic-agent-test/internal/suite"
	"mosaic-agent-test/internal/suitecheck"
	"mosaic-agent-test/internal/suitesession"
)

func changedTests() []suitecheck.ChangedTest {
	return []suitecheck.ChangedTest{{ID: "changed-test-one", Finished: 7}, {ID: "changed-test-two", Finished: 2}}
}

// newTestChosenList is the open list of two suites with the second one chosen.
func newTestChosenList(t *testing.T, sessions *MockSavedSessions) *savedScreen {
	t.Helper()
	sessions.saved = []savedsuite.Summary{
		newTestSummary("alpha-suite", 8, 8), newTestSummary("beta-suite", 3, 8),
	}
	s := newTestOpenList(t, sessions)
	s.choose(t, "beta-suite")
	return s
}

func (s *savedScreen) assertNothingRan(t *testing.T) {
	t.Helper()
	if s.called("run:") || len(s.written) != 0 || s.runner.called {
		t.Errorf("calls %v, written %v; want no run and no report", s.saved.calls, s.written)
	}
}

func TestSavedSuiteContinue_UnchangedSuiteRunsAndWritesItsReport(t *testing.T) {
	s := newTestChosenList(t, newTestSavedSessions())

	s.press(t, keyContinue)

	s.assertScreen(t, ScreenResults)
	want := []string{"check:saved-beta-suite", "continue:saved-beta-suite", "run:suites/beta-suite.yaml"}
	if got := callsWithout(s.saved.calls, "list"); !slices.Equal(got, want) {
		t.Errorf("calls = %v, want %v", got, want)
	}
	for _, sel := range s.saved.selections {
		if sel != (suitesession.Selection{}) {
			t.Errorf("selection = %+v, want the saved harness and model", sel)
		}
	}
	s.assertReportWritten(t, "suites/beta-suite.yaml")
	if len(s.written) != 1 || s.saved.closed != 1 {
		t.Errorf("written %v, closed %d; want one report and one close", s.written, s.saved.closed)
	}
	if o := s.saved.options; len(o) != 1 || o[0].Progress == nil || o[0].Pause == nil {
		t.Errorf("run options = %+v, want progress and pause", o)
	}
}

// press rejects any Check or Continue made inside Update itself.
func TestSavedSuiteContinue_IsCheckedAndContinuedInTheBackground(t *testing.T) {
	for name, c := range map[string]struct {
		changed []suitecheck.ChangedTest
		keys    []tea.KeyMsg
	}{
		"unchanged": {keys: []tea.KeyMsg{keyContinue}},
		"confirmed": {changed: changedTests(), keys: []tea.KeyMsg{keyContinue, keyConfirm}},
	} {
		t.Run(name, func(t *testing.T) {
			sessions := newTestSavedSessions()
			sessions.check.Changed = c.changed
			s := newTestChosenList(t, sessions)

			s.press(t, c.keys...)

			s.assertScreen(t, ScreenResults)
			if !s.called("continue:saved-beta-suite") {
				t.Errorf("calls = %v, want the chosen suite continued", s.saved.calls)
			}
		})
	}
}

func TestSavedSuiteContinue_CheckResultAfterLeavingTheListRunsNothing(t *testing.T) {
	s := newTestChosenList(t, newTestSavedSessions())
	check := s.updateOnly(t, keyContinue)
	s.press(t, keyBack)
	s.assertScreen(t, ScreenModeSelect)

	s.drain(t, check, "")

	s.assertScreen(t, ScreenModeSelect)
	if s.called("continue:") {
		t.Errorf("continued after the user left the list: %v", s.saved.calls)
	}
	s.assertNothingRan(t)
}

func TestSavedSuiteContinue_PressingTwiceBeforeTheCheckReturnsRunsOnce(t *testing.T) {
	s := newTestChosenList(t, newTestSavedSessions())
	first := s.updateOnly(t, keyContinue)
	second := s.updateOnly(t, keyContinue)

	s.drain(t, first, "")
	s.drain(t, second, "")

	calls := strings.Join(s.saved.calls, " ")
	if strings.Count(calls, "continue:") != 1 || strings.Count(calls, "run:") != 1 {
		t.Errorf("calls = %v, want one continue and one run", s.saved.calls)
	}
}

func TestSavedSuiteContinue_ProgressStartsAtTheRepetitionsAlreadyDone(t *testing.T) {
	s := newTestChosenList(t, newTestSavedSessions())
	pending := s.drain(t, s.updateOnly(t, keyContinue), ScreenProgress)
	s.assertScreen(t, ScreenProgress)

	s.model, _ = safeUpdate(t, s.model, ProgressMsg{Event: domain.ProgressEvent{
		Kind: domain.ProgressSuiteStarted, SuiteID: "beta-suite", TotalTests: 2, TotalRuns: 8, DoneRuns: 3,
	}})

	if tally := s.model.Tally(); tally.Finished != 3 || tally.Remaining != 5 {
		t.Errorf("Tally() = %+v, want 3 finished and 5 remaining", tally)
	}
	s.assertShows(t, "Queue: Total: 8 | Remaining: 5")
	for _, next := range pending {
		s.drain(t, next, "")
	}
}

func TestSavedSuiteContinue_UnfinishedAgainSaysSoAndWritesNoReport(t *testing.T) {
	sessions := newTestSavedSessions()
	sessions.ends = map[string]suite.EndReason{"suites/beta-suite.yaml": suite.EndStopped}
	s := newTestChosenList(t, sessions)

	s.press(t, keyContinue)

	s.assertScreen(t, ScreenResults)
	text := s.shown(t)
	if !strings.Contains(text, "saved-beta-suite") || !progressThreeOfEight.MatchString(text) {
		t.Errorf("shown = %q, want the saved suite's ID and its progress 3 of 8", text)
	}
	if len(s.written) != 0 || s.saved.closed != 1 {
		t.Errorf("written %v, closed %d; want no report and one close", s.written, s.saved.closed)
	}
}

func TestSavedSuiteContinue_ShowsNothingOfAnEarlierRun(t *testing.T) {
	s := newTestChosenList(t, newTestSavedSessions())
	s.press(t, keyContinue, keyBack)
	s.assertScreen(t, ScreenModeSelect)
	s.saved.saved[0].Done = 3 // a finished suite has nothing to continue
	s.open(t)
	s.choose(t, "alpha-suite")

	s.press(t, keyContinue)

	s.assertScreen(t, ScreenResults)
	if len(s.model.suiteResults) != 1 || s.model.suiteResults[0].SuiteID != "alpha-suite" {
		t.Errorf("results = %+v, want only those of the continued suite", s.model.suiteResults)
	}
	if view := safeView(t, s.model); strings.Contains(view, "beta-suite") {
		t.Errorf("view shows the earlier run:\n%s", view)
	}
}

func TestSavedSuiteContinue_ChangedTestsAreShownBeforeAnythingIsDropped(t *testing.T) {
	sessions := newTestSavedSessions()
	sessions.check.Changed = changedTests()
	s := newTestChosenList(t, sessions)

	s.press(t, keyContinue)

	s.assertScreen(t, ScreenSavedSuiteConfirm)
	for id, finished := range map[string]string{"changed-test-one": "7", "changed-test-two": "2"} {
		if line := s.line(t, id); !regexp.MustCompile(`\b` + finished + `\b`).MatchString(line) {
			t.Errorf("line of %s = %q, want its %s finished repetitions", id, line, finished)
		}
	}
	if s.called("continue:") {
		t.Errorf("continued before the user confirmed: %v", s.saved.calls)
	}
	s.assertNothingRan(t)
}

func TestSavedSuiteContinue_ConfirmingRestartsTheShownTests(t *testing.T) {
	sessions := newTestSavedSessions()
	sessions.check.Changed = changedTests()
	s := newTestChosenList(t, sessions)

	s.press(t, keyContinue, keyConfirm)

	s.assertScreen(t, ScreenResults)
	if len(s.saved.confirmed) != 1 {
		t.Fatalf("Continue was called %d times, want 1", len(s.saved.confirmed))
	}
	got := slices.Sorted(slices.Values(s.saved.confirmed[0]))
	if want := []string{"changed-test-one", "changed-test-two"}; !slices.Equal(got, want) {
		t.Errorf("confirmed = %v, want %v", got, want)
	}
	s.assertReportWritten(t, "suites/beta-suite.yaml")
}

func TestSavedSuiteContinue_CancellingChangesNothingAndReturnsToTheList(t *testing.T) {
	sessions := newTestSavedSessions()
	sessions.check.Changed = changedTests()
	s := newTestChosenList(t, sessions)

	s.press(t, keyContinue, keyBack)

	s.assertScreen(t, ScreenSavedSuites)
	if s.called("continue:") || s.called("delete:") {
		t.Errorf("cancelling changed something: %v", s.saved.calls)
	}
	s.assertNothingRan(t)
}

func TestSavedSuiteContinue_RefusalShowsEveryReasonAndChangesNothing(t *testing.T) {
	sessions := newTestSavedSessions()
	sessions.check.Refusals = []suitecheck.Refusal{
		{Kind: suitecheck.RefusalModel, Detail: "model-differs"},
		{Kind: suitecheck.RefusalTestAdded, Detail: "test-was-added"},
	}
	// A refused suite asks nothing, even when tests changed too.
	sessions.check.Changed = changedTests()
	s := newTestChosenList(t, sessions)

	s.press(t, keyContinue)

	s.assertScreen(t, ScreenSavedSuiteNotice)
	s.assertShows(t, "model-differs", "test-was-added")
	if s.called("continue:") {
		t.Errorf("continued a refused suite: %v", s.saved.calls)
	}
	s.assertNothingRan(t)
	s.press(t, keyBack)
	s.assertScreen(t, ScreenSavedSuites)
}

func TestSavedSuiteContinue_FailureOfCheckOrContinueShowsTheCause(t *testing.T) {
	refused := &suitesession.RefusedError{Refusals: []suitecheck.Refusal{
		{Kind: suitecheck.RefusalHarness, Detail: "harness-differs"},
		{Kind: suitecheck.RefusalModel, Detail: "model-differs"},
	}}
	for name, c := range map[string]struct {
		checkErr, continueErr error
		shown                 []string
	}{
		"check fails":            {checkErr: errors.New("suite-is-damaged"), shown: []string{"suite-is-damaged"}},
		"suite in use":           {continueErr: savedsuite.ErrInUse, shown: []string{savedsuite.ErrInUse.Error()}},
		"refused on second look": {continueErr: refused, shown: []string{"harness-differs", "model-differs"}},
		"nothing left to run":    {continueErr: suitesession.ErrNothingToRun, shown: []string{"done"}},
	} {
		t.Run(name, func(t *testing.T) {
			sessions := newTestSavedSessions()
			sessions.checkErr, sessions.continueErr = c.checkErr, c.continueErr
			s := newTestChosenList(t, sessions)

			s.press(t, keyContinue)

			s.assertScreen(t, ScreenSavedSuiteNotice)
			s.assertShows(t, c.shown...)
			s.assertNothingRan(t)
			s.press(t, keyBack)
			s.assertScreen(t, ScreenSavedSuites)
		})
	}
}

func TestSavedSuiteContinue_TestChangedAfterTheCheckIsShownAndNotRun(t *testing.T) {
	sessions := newTestSavedSessions()
	sessions.continueErr = &suitesession.ConfirmationError{
		Changed: []suitecheck.ChangedTest{{ID: "late-change", Finished: 4}},
	}
	s := newTestChosenList(t, sessions)

	s.press(t, keyContinue)

	got := s.model.Screen()
	if got != ScreenSavedSuiteConfirm && got != ScreenSavedSuiteNotice {
		t.Fatalf("Screen() = %q, want the confirmation or a notice", got)
	}
	s.assertShows(t, "late-change")
	s.assertNothingRan(t)
	if got != ScreenSavedSuiteConfirm {
		return
	}
	if line := s.line(t, "late-change"); !regexp.MustCompile(`\b4\b`).MatchString(line) {
		t.Errorf("line = %q, want its 4 finished repetitions", line)
	}

	sessions.continueErr = nil
	s.press(t, keyConfirm)

	s.assertScreen(t, ScreenResults)
	last := s.saved.confirmed[len(s.saved.confirmed)-1]
	if !slices.Equal(last, []string{"late-change"}) {
		t.Errorf("confirmed = %v, want the late change", last)
	}
}

func TestSavedSuiteContinue_AllChangedTestsCanBeReadInASmallWindow(t *testing.T) {
	sessions := newTestSavedSessions()
	for i := range 30 {
		sessions.check.Changed = append(sessions.check.Changed,
			suitecheck.ChangedTest{ID: fmt.Sprintf("changed-test-%02d", i), Finished: 1})
	}
	s := newTestChosenList(t, sessions)
	s.model, _ = safeUpdate(t, s.model, tea.WindowSizeMsg{Width: 100, Height: 20})

	s.press(t, keyContinue)

	s.assertScreen(t, ScreenSavedSuiteConfirm)
	var seen strings.Builder
	for range 40 {
		view := safeView(t, s.model)
		if height := lipgloss.Height(view); height > 20 {
			t.Fatalf("view is %d lines high in a window of 20:\n%s", height, view)
		}
		seen.WriteString(view + "\n")
		s.press(t, keyType(tea.KeyDown))
	}
	for _, c := range sessions.check.Changed {
		if !strings.Contains(seen.String(), c.ID) {
			t.Errorf("%s can never be read", c.ID)
		}
	}
}
