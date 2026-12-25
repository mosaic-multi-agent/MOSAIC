package tui

// The cancel key while a suite runs: the choice between letting running runs
// finish, stopping at once and going back.

import (
	"regexp"
	"slices"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"mosaic-agent-test/internal/suite"
)

var (
	finishing   = regexp.MustCompile(`(?i)finishing|to finish|will finish`)
	continuable = regexp.MustCompile(`(?i)continu`)
)

// assertStopped checks that the queue of a.yaml and b.yaml was stopped during
// its first suite and that both suites are named as ones to continue.
func assertStopped(t *testing.T, s *liveScreen, calls int) {
	t.Helper()
	s.until(t, ScreenResults)
	if s.quit {
		t.Error("the program quit, want the results")
	}
	if got := s.sessions.endReasons(); !slices.Equal(got, []suite.EndReason{suite.EndStopped}) {
		t.Errorf("suites ended %v, want only the first, stopped", got)
	}
	if got := s.sessions.runner.callCount(); got != calls {
		t.Errorf("%d runs were started, want %d", got, calls)
	}
	shown := s.shown(t)
	for _, id := range []string{"saved-a.yaml", "saved-b.yaml"} {
		if !strings.Contains(shown, id) {
			t.Errorf("unfinished saved suite %q is not listed:\n%s", id, shown)
		}
	}
	if !continuable.MatchString(shown) {
		t.Errorf("the user is not told that the suites can be continued:\n%s", shown)
	}
	if len(s.written) != 0 {
		t.Errorf("reports were written for unfinished suites: %d", len(s.written))
	}
}

func newTestStopScreen(t *testing.T) (*liveScreen, *liveRun) {
	t.Helper()
	s := newTestRunningScreen(t, newTestLiveSessions(t), "a.yaml", "b.yaml")
	return s, s.nextRun(t)
}

func TestStop_TheCancelKeyOpensTheChoiceAndRunsContinue(t *testing.T) {
	s, run := newTestStopScreen(t)

	s.openStopChoice(t)

	if run.ctx.Err() != nil {
		t.Fatal("the running run was cancelled, want a question")
	}
	run.pass()
	s.nextRun(t)
	if s.model.Screen() != ScreenStopChoice {
		t.Errorf("screen = %q, want the choice to stay open", s.model.Screen())
	}
}

func TestStop_GoingBackChangesNothing(t *testing.T) {
	backs := map[string]func(t *testing.T, s *liveScreen){
		"choice": func(t *testing.T, s *liveScreen) { s.take(t, choiceBack) },
		"esc":    func(t *testing.T, s *liveScreen) { s.press(t, keyType(tea.KeyEsc)) },
	}
	for name, back := range backs {
		t.Run(name, func(t *testing.T) {
			s := newTestRunningScreen(t, newTestLiveSessions(t), "a.yaml")
			run := s.nextRun(t)
			s.openStopChoice(t)

			back(t, s)

			if s.model.Screen() != ScreenProgress || run.ctx.Err() != nil {
				t.Fatalf("screen = %q, run error = %v; want the running progress", s.model.Screen(), run.ctx.Err())
			}
			run.pass()
			s.nextRun(t).pass()
			s.nextRun(t).pass()
			s.until(t, ScreenResults)
			if got := s.sessions.endReasons(); !slices.Equal(got, []suite.EndReason{suite.EndComplete}) {
				t.Errorf("suite ended %v, want complete", got)
			}
		})
	}
}

func TestStop_GoingBackFromAPauseKeepsThePause(t *testing.T) {
	backs := map[string]func(t *testing.T, s *liveScreen){
		"choice": func(t *testing.T, s *liveScreen) { s.take(t, choiceBack) },
		"esc":    func(t *testing.T, s *liveScreen) { s.press(t, keyType(tea.KeyEsc)) },
	}
	for name, back := range backs {
		t.Run(name, func(t *testing.T) {
			s := newTestRunningScreen(t, newTestLiveSessions(t), "a.yaml")
			run := s.nextRun(t)
			s.press(t, keyMsg("p"))
			run.pass()
			s.assertNoRun(t)
			s.openStopChoice(t)
			s.assertNoRun(t)

			back(t, s)

			if s.model.Screen() != ScreenProgress {
				t.Fatalf("screen = %q, want the progress", s.model.Screen())
			}
			s.assertNoRun(t)
			s.press(t, keyMsg("p"))
			s.nextRun(t)
		})
	}
}

// The choice outlives the suite it was opened in: the next suite of the queue
// starting does not close it, and stopping then ends the queue.
func TestStop_TheNextSuiteStartingKeepsTheChoiceOpen(t *testing.T) {
	s, run := newTestStopScreen(t)
	run.pass()
	s.nextRun(t).pass()
	last := s.nextRun(t)
	s.openStopChoice(t)

	last.pass()
	next := s.nextRun(t)

	if s.model.Screen() != ScreenStopChoice {
		t.Fatalf("screen = %q, want the choice to stay open:\n%s", s.model.Screen(), safeView(t, s.model))
	}
	s.take(t, choiceAtOnce)
	s.until(t, ScreenResults)
	if next.ctx.Err() == nil {
		t.Error("the running run was not cancelled")
	}
	want := []suite.EndReason{suite.EndComplete, suite.EndStopped}
	if got := s.sessions.endReasons(); !slices.Equal(got, want) {
		t.Errorf("suites ended %v, want %v", got, want)
	}
	if got := s.sessions.runner.callCount(); got != liveRuns+1 {
		t.Errorf("%d runs were started, want %d", got, liveRuns+1)
	}
	if shown := s.shown(t); !strings.Contains(shown, "saved-b.yaml") || !continuable.MatchString(shown) {
		t.Errorf("the second suite is not listed as one to continue:\n%s", shown)
	}
}

func TestStop_LettingRunningRunsFinish(t *testing.T) {
	s, run := newTestStopScreen(t)
	if finishing.MatchString(safeView(t, s.model)) {
		t.Fatalf("the screen says runs are finishing before a stop:\n%s", safeView(t, s.model))
	}
	s.openStopChoice(t)

	s.take(t, choiceFinish)

	if s.model.Screen() != ScreenProgress || run.ctx.Err() != nil {
		t.Fatalf("screen = %q, run error = %v; want the run to finish", s.model.Screen(), run.ctx.Err())
	}
	if !finishing.MatchString(safeView(t, s.model)) {
		t.Errorf("the progress screen does not say that runs are finishing:\n%s", safeView(t, s.model))
	}
	run.pass()
	assertStopped(t, s, 1)
	if !strings.Contains(s.shown(t), "1 of 3") {
		t.Errorf("the finished run is not counted as done:\n%s", s.shown(t))
	}
}

func TestStop_AtOnce(t *testing.T) {
	s, run := newTestStopScreen(t)
	s.openStopChoice(t)

	s.take(t, choiceAtOnce)

	assertStopped(t, s, 1)
	if run.ctx.Err() == nil {
		t.Error("the running run was not cancelled")
	}
}

func TestStop_WhileRunsFinish_TheChoiceIsOfferedAgain(t *testing.T) {
	s, run := newTestStopScreen(t)
	s.openStopChoice(t)
	s.take(t, choiceFinish)

	s.openStopChoice(t)
	s.take(t, choiceBack)

	if s.model.Screen() != ScreenProgress || run.ctx.Err() != nil || !finishing.MatchString(safeView(t, s.model)) {
		t.Fatalf("going back changed the finishing stop: screen %q, run error %v:\n%s",
			s.model.Screen(), run.ctx.Err(), safeView(t, s.model))
	}
	s.openStopChoice(t)
	s.take(t, choiceAtOnce)
	assertStopped(t, s, 1)
	if run.ctx.Err() == nil {
		t.Error("the running run was not cancelled")
	}
}

func TestStop_FromAPause(t *testing.T) {
	for name, choice := range map[string]*regexp.Regexp{"finish": choiceFinish, "at once": choiceAtOnce} {
		t.Run(name, func(t *testing.T) {
			s, run := newTestStopScreen(t)
			s.press(t, keyMsg("p"))
			run.pass()
			s.assertNoRun(t)
			s.openStopChoice(t)

			s.take(t, choice)

			assertStopped(t, s, 1)
		})
	}
}

func TestStop_DuringABlock_EndsTheWait(t *testing.T) {
	for name, choice := range map[string]*regexp.Regexp{"finish": choiceFinish, "at once": choiceAtOnce} {
		t.Run(name, func(t *testing.T) {
			s := newTestRunningScreen(t, newTestLiveSessions(t), "a.yaml", "b.yaml")
			s.enterBlock(t)
			s.openStopChoice(t)

			s.take(t, choice)

			assertStopped(t, s, 1)
		})
	}
}

// The request stays in effect for the whole queue: when the first suite ends
// complete with the last run, no run of the next one starts.
func TestStop_DuringTheLastRunOfASuite_EndsTheQueue(t *testing.T) {
	s, run := newTestStopScreen(t)
	run.pass()
	s.nextRun(t).pass()
	last := s.nextRun(t)
	s.openStopChoice(t)
	s.take(t, choiceFinish)

	last.pass()

	s.until(t, ScreenResults)
	// The next suite may end stopped without a run, or not be taken at all.
	got := s.sessions.endReasons()
	if !slices.Equal(got, []suite.EndReason{suite.EndComplete}) &&
		!slices.Equal(got, []suite.EndReason{suite.EndComplete, suite.EndStopped}) {
		t.Errorf("suites ended %v, want the first complete and no further one run", got)
	}
	if got := s.sessions.runner.callCount(); got != liveRuns {
		t.Errorf("%d runs were started, want %d", got, liveRuns)
	}
	if shown := s.shown(t); !strings.Contains(shown, "saved-b.yaml") || !continuable.MatchString(shown) {
		t.Errorf("the second suite is not listed as one to continue:\n%s", shown)
	}
}

func TestStop_TheSuiteFinishingWhileTheChoiceIsOpen_ShowsTheResults(t *testing.T) {
	s := newTestRunningScreen(t, newTestLiveSessions(t), "a.yaml")
	run := s.nextRun(t)
	s.openStopChoice(t)

	run.pass()
	s.nextRun(t).pass()
	s.nextRun(t).pass()

	s.until(t, ScreenResults)
	if len(s.written) != 1 {
		t.Errorf("%d reports written, want one", len(s.written))
	}
}

func TestStop_AfterwardsTheCancelKeyQuits(t *testing.T) {
	s, _ := newTestStopScreen(t)
	s.openStopChoice(t)
	s.take(t, choiceAtOnce)
	s.until(t, ScreenResults)

	s.press(t, keyType(tea.KeyCtrlC))

	if !s.quit {
		t.Errorf("the cancel key did not quit outside a run; screen = %q", s.model.Screen())
	}
}
