package tui

// The list of saved suites: how it is reached, what it shows and how it copes
// with many entries and narrow windows.

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"mosaic-agent-test/internal/savedsuite"
)

// progressPattern matches "done of planned" in either usual spelling.
func progressPattern(done, planned int) *regexp.Regexp {
	return regexp.MustCompile(fmt.Sprintf(`\b%d\s*(/|of)\s*%d\b`, done, planned))
}

func TestSavedSuites_StartScreenOffersTheEntryBetweenRunAndProcess(t *testing.T) {
	s := newTestSavedScreen(t, newTestSavedSessions())

	view := safeView(t, s.model)

	run := strings.Index(view, "Run Tests")
	saved := strings.Index(view, "Saved Suites")
	process := strings.Index(view, "Process Test Reports")
	if run < 0 || saved < run || process < saved {
		t.Errorf("want Run Tests, Saved Suites, Process Test Reports in this order:\n%s", view)
	}
}

func TestSavedSuites_EveryEntryOfTheStartScreenStillLeadsToItsPlace(t *testing.T) {
	for downs, want := range []Screen{ScreenSuiteSelect, ScreenSavedSuites, ScreenProcessSelect} {
		s := newTestSavedScreen(t, newTestSavedSessions())
		for range downs {
			s.press(t, keyType(tea.KeyDown))
		}

		s.press(t, keyType(tea.KeyEnter))

		if got := s.model.Screen(); got != want {
			t.Errorf("entry %d leads to %q, want %q", downs, got, want)
		}
	}
}

func TestSavedSuites_WithoutSessionsTheListCannotBeOpened(t *testing.T) {
	for downs := range 3 {
		m := NewModel(newFixtureOptions([]string{"a.yaml"}, newFakeSuiteRunner()))
		for range downs {
			m, _ = safeUpdate(t, m, keyType(tea.KeyDown))
		}

		m, _ = safeUpdate(t, m, keyType(tea.KeyEnter))

		if m.Screen() == ScreenSavedSuites {
			t.Errorf("the list was opened without sessions, %d entries down", downs)
		}
	}
}

func TestSavedSuites_ListIsLoadedInTheBackground(t *testing.T) {
	s := newTestSavedScreen(t, newTestSavedSessions(newTestSummary("alpha-suite", 3, 8)))
	s.press(t, keyType(tea.KeyDown))

	m, cmd := safeUpdate(t, s.model, keyType(tea.KeyEnter))

	if s.called("list") {
		t.Fatal("the saved suites were loaded inside Update")
	}
	s.model = m
	s.drain(t, cmd, "")
	s.assertScreen(t, ScreenSavedSuites)
	s.assertShows(t, "alpha-suite")
}

func TestSavedSuites_ListShowsAllItemsOfEverySuite(t *testing.T) {
	other := newTestSummary("beta-suite", 8, 8)
	other.HarnessID, other.Model = "opencode", "model-y"
	s := newTestOpenList(t, newTestSavedSessions(newTestSummary("alpha-suite", 3, 8), other))

	for _, want := range []struct {
		suite, harness, model string
		done                  int
	}{
		{"alpha-suite", "claude-code", "model-x", 3},
		{"beta-suite", "opencode", "model-y", 8},
	} {
		line := s.line(t, want.suite)
		for _, text := range []string{want.harness, want.model, "2026-03-04", ":34"} {
			if !strings.Contains(line, text) {
				t.Errorf("entry %s does not show %q: %q", want.suite, text, line)
			}
		}
		if !progressPattern(want.done, 8).MatchString(line) {
			t.Errorf("entry %s does not show %d of 8: %q", want.suite, want.done, line)
		}
	}
}

func TestSavedSuites_ListShowsTheStateOfEverySuite(t *testing.T) {
	inUse := newTestSummary("gamma-suite", 2, 8)
	inUse.InUse = true
	damaged := savedsuite.Summary{ID: "saved-delta-suite", Problem: "header is unreadable"}
	s := newTestOpenList(t, newTestSavedSessions(
		newTestSummary("alpha-suite", 3, 8),
		newTestSummary("beta-suite", 8, 8),
		inUse, damaged,
	))

	for entry, state := range map[string]string{
		"alpha-suite":       `(?i)unfinished`,
		"beta-suite":        `(?i)\bfinished`,
		"gamma-suite":       `(?i)in use`,
		"saved-delta-suite": `(?i)damaged`,
	} {
		if line := s.line(t, entry); !regexp.MustCompile(state).MatchString(line) {
			t.Errorf("entry %s does not show its state %s: %q", entry, state, line)
		}
	}
}

func TestSavedSuites_ListShowsSuitesOfAQueueThatHadNotStarted(t *testing.T) {
	s := newTestOpenList(t, newTestSavedSessions(
		newTestSummary("alpha-suite", 3, 8), newTestSummary("waiting-suite", 0, 6),
	))

	if line := s.line(t, "waiting-suite"); !progressPattern(0, 6).MatchString(line) {
		t.Errorf("entry does not show 0 of 6: %q", line)
	}
}

func TestSavedSuites_EmptyListSaysSoAndOffersTheWayBack(t *testing.T) {
	s := newTestOpenList(t, newTestSavedSessions())

	if view := safeView(t, s.model); !regexp.MustCompile(`(?i)no saved suites`).MatchString(view) {
		t.Errorf("view does not say that there are no saved suites:\n%s", view)
	}
	s.press(t, keyContinue, keyReport, keyDelete)
	s.assertScreen(t, ScreenSavedSuites)
	if s.called("check:") || s.called("report:") || s.called("delete:") {
		t.Errorf("an action ran on an empty list: %v", s.saved.calls)
	}
	s.press(t, keyBack)
	s.assertScreen(t, ScreenModeSelect)
}

func TestSavedSuites_ListThatCannotBeReadShowsTheCause(t *testing.T) {
	sessions := newTestSavedSessions()
	sessions.listErr = errors.New("folder-is-gone")
	s := newTestSavedScreen(t, sessions)

	s.press(t, keyType(tea.KeyDown), keyType(tea.KeyEnter))

	s.assertShows(t, "folder-is-gone")
}

func TestSavedSuites_KeyHelpNamesTheActions(t *testing.T) {
	s := newTestOpenList(t, newTestSavedSessions(newTestSummary("alpha-suite", 3, 8)))

	view := safeView(t, s.model)

	for _, action := range []string{`(?i)continue|reopen`, `(?i)report`, `(?i)delete|discard`} {
		if !regexp.MustCompile(action).MatchString(view) {
			t.Errorf("key help does not name %s:\n%s", action, view)
		}
	}
}

func TestSavedSuites_BackLeadsToTheStartScreenAndTheListCanBeOpenedAgain(t *testing.T) {
	s := newTestOpenList(t, newTestSavedSessions(newTestSummary("alpha-suite", 3, 8)))

	s.press(t, keyBack)

	s.assertScreen(t, ScreenModeSelect)
	s.saved.saved = append(s.saved.saved, newTestSummary("late-suite", 1, 2))
	s.press(t, keyType(tea.KeyUp), keyType(tea.KeyUp))
	s.open(t)
	s.assertShows(t, "late-suite")
}

func TestSavedSuites_LongListScrollsAndActsOnTheChosenSuite(t *testing.T) {
	var saved []savedsuite.Summary
	for i := range 60 {
		saved = append(saved, newTestSummary(fmt.Sprintf("suite-%02d", i), 1, 8))
	}
	s := newTestOpenList(t, newTestSavedSessions(saved...))
	s.model, _ = safeUpdate(t, s.model, tea.WindowSizeMsg{Width: 100, Height: 20})

	for range 59 {
		s.press(t, keyType(tea.KeyDown))
	}

	if height := lipgloss.Height(safeView(t, s.model)); height > 20 {
		t.Errorf("view is %d lines high in a window of 20", height)
	}
	if line := s.cursorLine(t); !strings.Contains(line, "suite-59") {
		t.Fatalf("cursor line = %q, want the last suite", line)
	}
	s.press(t, keyReport)
	if !s.called("report:saved-suite-59") {
		t.Errorf("calls = %v, want the report of the last suite", s.saved.calls)
	}
}

func TestSavedSuites_NarrowWindowShortensTextsButKeepsTheProgress(t *testing.T) {
	long := newTestSummary("a-very-long-suite-name-that-cannot-fit-the-window", 13, 48)
	long.Model = "provider/a-very-long-model-identifier-2026-01-01"
	s := newTestOpenList(t, newTestSavedSessions(long))

	s.model, _ = safeUpdate(t, s.model, tea.WindowSizeMsg{Width: 40, Height: 20})

	line := s.cursorLine(t)
	if !progressPattern(13, 48).MatchString(line) {
		t.Errorf("entry does not show 13 of 48: %q\n%s", line, safeView(t, s.model))
	}
	if width := lipgloss.Width(line); width > 40 {
		t.Errorf("entry is %d wide in a window of 40: %q", width, line)
	}
}
