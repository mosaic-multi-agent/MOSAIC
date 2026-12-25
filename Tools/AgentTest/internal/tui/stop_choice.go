package tui

// Stopping a running session: the choice between letting running runs finish,
// stopping at once and going back. Runs continue while the choice is open.

import (
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	tuicommon "mosaic-common/tui"

	"mosaic-agent-test/internal/suite"
)

// stopRequest is how far the user has asked the session to stop.
type stopRequest int

const (
	stopNotRequested stopRequest = iota
	stopAfterRuns
	stopAtOnce
)

// stopState carries the requests to the running queue. One RunControl serves
// all its suites, so that a stop ends the whole queue.
type stopState struct {
	control   *suite.RunControl
	requested stopRequest
	cursor    int
}

// The entries of the stop choice, in the order shown.
const (
	choiceFinishRuns = iota
	choiceStopAtOnce
	choiceGoBack
)

var stopChoices = []string{"Let running runs finish, then stop", "Stop at once", "Go back"}

// canStop reports whether a saved session is running, which can be stopped and
// continued later.
func (m Model) canStop() bool {
	return m.running && m.queue != nil && m.stop.control != nil
}

func (m Model) openStopChoice() Model {
	if m.screen != ScreenStopChoice {
		m.screen = ScreenStopChoice
		m.stop.cursor = choiceFinishRuns
	}
	return m
}

func (m Model) updateStopChoice(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch {
	case tuicommon.MatchesKey(msg, tuicommon.GlobalKeys.Up):
		if m.stop.cursor > 0 {
			m.stop.cursor--
		}
	case tuicommon.MatchesKey(msg, tuicommon.GlobalKeys.Down):
		if m.stop.cursor < len(stopChoices)-1 {
			m.stop.cursor++
		}
	case tuicommon.MatchesKey(msg, tuicommon.GlobalKeys.Back):
		m.screen = ScreenProgress
	case tuicommon.MatchesKey(msg, tuicommon.GlobalKeys.Select):
		m = m.takeStopChoice()
	}
	return m, nil
}

func (m Model) takeStopChoice() Model {
	switch m.stop.cursor {
	case choiceFinishRuns:
		m.stop.control.FinishRunning()
		m.stop.requested = max(m.stop.requested, stopAfterRuns)
	case choiceStopAtOnce:
		m.stop.control.StopNow()
		m.stop.requested = stopAtOnce
	}
	m.screen = ScreenProgress
	return m
}

func (m Model) viewStopChoice() string {
	width := m.contentWidth()
	lines := make([]string, 0, len(stopChoices))
	for i, choice := range stopChoices {
		prefix := "  "
		if i == m.stop.cursor {
			prefix = "> "
		}
		lines = append(lines, tuicommon.Truncate(prefix+choice, width))
	}
	help := []tuicommon.HelpEntry{
		{Key: "up/down", Desc: "move"},
		{Key: "enter", Desc: "choose"},
		{Key: "esc", Desc: "back"},
	}
	return m.renderScreen("Stop the Session?", "Runs continue while this is open", strings.Join(lines, "\n"), help)
}
