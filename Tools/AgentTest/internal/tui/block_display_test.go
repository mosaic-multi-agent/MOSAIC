package tui

// What the progress screen shows while launches are blocked: that the suite is
// blocked, the harness's message, when the next try is due and how many tries
// are left.

import (
	"regexp"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"mosaic-agent-test/internal/domain"
)

const blockMessage = "provider overloaded, please retry later"

var blockWord = regexp.MustCompile(`(?i)block`)

// triesLeft matches a line giving n as the number of tries left.
func triesLeft(n string) *regexp.Regexp {
	return regexp.MustCompile(`(?i)\b` + n + `\b[^\n]*\btr(y|ies)\b|\btr(y|ies)\b[^\n]*\b` + n + `\b`)
}

// localTime is hh:mm of a fixed day in the local zone, so its rendering does not
// depend on the zone the screen formats in.
func localTime(hour, minute int) time.Time {
	return time.Date(2026, 8, 7, hour, minute, 0, 0, time.Local)
}

func blockStatusEvent(message string, next time.Time, left int) domain.ProgressEvent {
	return domain.ProgressEvent{
		Kind:  domain.ProgressBlockStatus,
		Block: &domain.BlockStatus{Message: message, NextTry: next, TriesLeft: left},
	}
}

// newTestProgressScreen is a model showing the progress of a running suite.
func newTestProgressScreen(t *testing.T, width int) Model {
	t.Helper()
	m := NewModel(newFixtureOptions([]string{"suite-a.yaml"}, newFakeSuiteRunner()))
	m, _ = safeUpdate(t, m, tea.WindowSizeMsg{Width: width, Height: 40})
	m.screen = ScreenProgress
	m.running = true
	return foldAll(t, m, []domain.ProgressEvent{
		{Kind: domain.ProgressSuiteStarted, SuiteID: "main", TotalTests: 1, TotalRuns: 3},
	})
}

// assertBlockShown checks the four items of a block on the screen.
func assertBlockShown(t *testing.T, view, message, next, left string) {
	t.Helper()
	if !blockWord.MatchString(view) {
		t.Errorf("view does not say that the suite is blocked:\n%s", view)
	}
	if !strings.Contains(view, message) {
		t.Errorf("view does not show the harness's message %q:\n%s", message, view)
	}
	if !strings.Contains(view, next) {
		t.Errorf("view does not show the time of the next try (%s):\n%s", next, view)
	}
	if !triesLeft(left).MatchString(view) {
		t.Errorf("view does not show the %s tries left:\n%s", left, view)
	}
}

func TestBlockDisplay_ShowsBlockedMessageNextTryAndTriesLeft(t *testing.T) {
	m := newTestProgressScreen(t, 100)

	m = safeFold(t, m, blockStatusEvent(blockMessage, localTime(9, 47), 11))

	assertBlockShown(t, safeView(t, m), blockMessage, "09:47", "11")
}

func TestBlockDisplay_ShowsTheLatestTry(t *testing.T) {
	m := newTestProgressScreen(t, 100)

	m = foldAll(t, m, []domain.ProgressEvent{
		blockStatusEvent(blockMessage, localTime(9, 47), 11),
		blockStatusEvent("quota still exceeded", localTime(10, 2), 10),
	})

	view := safeView(t, m)
	assertBlockShown(t, view, "quota still exceeded", "10:02", "10")
	if strings.Contains(view, "09:47") || strings.Contains(view, blockMessage) {
		t.Errorf("view still shows the previous try:\n%s", view)
	}
}

func TestBlockDisplay_DisappearsWhenTheBlockEnds(t *testing.T) {
	endings := map[string]domain.ProgressEvent{
		"next event without a block":   {Kind: domain.ProgressTestStarted, TestID: "alpha", Repetition: 1, Repetitions: 3},
		"block status without a block": {Kind: domain.ProgressBlockStatus},
	}
	for name, ending := range endings {
		t.Run(name, func(t *testing.T) {
			m := newTestProgressScreen(t, 100)
			m = safeFold(t, m, blockStatusEvent(blockMessage, localTime(9, 47), 11))
			assertBlockShown(t, safeView(t, m), blockMessage, "09:47", "11")

			m = safeFold(t, m, ending)

			view := safeView(t, m)
			if strings.Contains(view, blockMessage) || strings.Contains(view, "09:47") ||
				blockWord.MatchString(view) || triesLeft("11").MatchString(view) {
				t.Errorf("view still shows the block:\n%s", view)
			}
		})
	}
}

// While a try runs the suite is still blocked, also during the last try, when
// no tries are left.
func TestBlockDisplay_StaysShownWhileATryRuns(t *testing.T) {
	for name, left := range map[string]int{"tries left": 3, "last try": 0} {
		t.Run(name, func(t *testing.T) {
			m := newTestProgressScreen(t, 100)
			event := blockStatusEvent(blockMessage, localTime(9, 47), left)
			event.Block.Trying = true

			m = safeFold(t, m, event)

			view := safeView(t, m)
			if !blockWord.MatchString(view) || !strings.Contains(view, blockMessage) {
				t.Errorf("view does not show the block during a try:\n%s", view)
			}
		})
	}
}

func TestBlockDisplay_ShortensALongMessageToTheWindow(t *testing.T) {
	const width = 60
	long := "provider overloaded " + strings.Repeat("and more detail ", 40) + "TAIL-OF-MESSAGE"
	m := newTestProgressScreen(t, width)

	m = safeFold(t, m, blockStatusEvent(long, localTime(9, 47), 11))

	view := safeView(t, m)
	assertBlockShown(t, view, "provider overloaded", "09:47", "11")
	if strings.Contains(view, "TAIL-OF-MESSAGE") {
		t.Errorf("the message was not shortened:\n%s", view)
	}
	for _, line := range strings.Split(view, "\n") {
		if lipgloss.Width(line) > width {
			t.Errorf("line is wider than %d: %q", width, line)
		}
	}
}

// A message of several lines must not push the other items off the screen.
func TestBlockDisplay_ShowsAMultiLineMessageShortened(t *testing.T) {
	long := "provider overloaded\n" + strings.Repeat("stack frame\n", 60) + "TAIL-OF-MESSAGE"
	m := newTestProgressScreen(t, 80)

	m = safeFold(t, m, blockStatusEvent(long, localTime(9, 47), 11))

	view := safeView(t, m)
	assertBlockShown(t, view, "provider overloaded", "09:47", "11")
	if lines := strings.Count(view, "\n"); lines >= 40 {
		t.Errorf("view has %d lines, want it to fit the window of 40:\n%s", lines+1, view)
	}
}
