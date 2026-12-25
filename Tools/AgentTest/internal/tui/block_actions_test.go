package tui

// Trying at once during a block, pausing around one, and giving up.

import (
	"slices"
	"strings"
	"testing"

	"mosaic-agent-test/internal/suite"
)

func TestTryNow_StartsATryDuringABlock(t *testing.T) {
	s := newTestRunningScreen(t, newTestLiveSessions(t), "a.yaml")
	s.enterBlock(t)
	s.assertNoRun(t)

	s.press(t, keyMsg("t"))

	s.nextRun(t).pass()
	s.nextRun(t).pass()
	s.nextRun(t).pass()
	s.until(t, ScreenResults)
	if got := s.sessions.endReasons(); !slices.Equal(got, []suite.EndReason{suite.EndComplete}) {
		t.Errorf("suite ended %v, want complete", got)
	}
}

func TestTryNow_DuringAPauseHasNoEffect_AndWorksAfterResuming(t *testing.T) {
	s := newTestRunningScreen(t, newTestLiveSessions(t), "a.yaml")
	s.enterBlock(t)
	s.press(t, keyMsg("p"))

	s.press(t, keyMsg("t"))
	s.assertNoRun(t)

	s.press(t, keyMsg("p"), keyMsg("t"))
	s.nextRun(t)
}

func TestBlock_ShowsOnTheProgressScreenAndGivingUpEndsTheQueue(t *testing.T) {
	sessions := newTestLiveSessions(t)
	sessions.instantWaits = true
	sessions.runner.autoFail = true
	s := newTestRunningScreen(t, sessions, "a.yaml", "b.yaml")

	s.until(t, ScreenResults)

	shownDuringBlock := slices.ContainsFunc(s.views, func(view string) bool {
		return blockWord.MatchString(view) && strings.Contains(view, blockMessage) &&
			strings.Contains(view, "09:01") && triesLeft("[1-3]").MatchString(view)
	})
	if !shownDuringBlock {
		t.Errorf("no screen showed the block; last progress:\n%s", strings.Join(s.views, "\n---\n"))
	}
	if got := sessions.endReasons(); !slices.Equal(got, []suite.EndReason{suite.EndBlocked}) {
		t.Errorf("suites ended %v, want only the first, blocked", got)
	}
	shown := s.shown(t)
	for _, want := range []string{blockMessage, "saved-a.yaml", "saved-b.yaml"} {
		if !strings.Contains(shown, want) {
			t.Errorf("results do not show %q:\n%s", want, shown)
		}
	}
}
