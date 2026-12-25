package tui

// What the progress screen adds while launches are blocked or the session is
// stopping, and the keys that act on a running session.

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/bubbles/key"
	tea "github.com/charmbracelet/bubbletea"

	tuicommon "mosaic-common/tui"
)

// keyTryNow starts the next try of a block without waiting. Like keyPause it is
// specific to AgentTest's suite scheduler.
var keyTryNow = key.NewBinding(
	key.WithKeys("t"),
	key.WithHelp("t", "try now"),
)

// updateProgress handles a key on the progress screen.
func (m Model) updateProgress(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch {
	case tuicommon.MatchesKey(msg, keyPause) && m.pauseCtl != nil:
		if m.pauseCtl.IsPaused() {
			m.pauseCtl.Resume()
		} else {
			m.pauseCtl.Pause()
		}
	case tuicommon.MatchesKey(msg, keyTryNow) && m.stop.control != nil:
		m.stop.control.TryNow()
	}
	return m, nil
}

// blockLines describes the current block, nothing outside of one. The harness's
// message is shortened to one line of the window.
func (m Model) blockLines() []string {
	block := m.progress.Block()
	if block == nil {
		return nil
	}
	width := m.contentWidth()
	next := "Next try at " + block.NextTry.Local().Format("15:04")
	if block.Trying {
		next = "Trying now"
	}
	return []string{
		tuicommon.Truncate("SUITE BLOCKED: launches keep failing", width),
		tuicommon.Truncate("Message: "+strings.Join(strings.Fields(block.Message), " "), width),
		tuicommon.Truncate(next, width),
		tuicommon.Truncate(fmt.Sprintf("Tries left: %d", block.TriesLeft), width),
	}
}

// stopLines says that a requested stop is under way.
func (m Model) stopLines() []string {
	switch m.stop.requested {
	case stopAfterRuns:
		return []string{tuicommon.Truncate("Stopping: waiting for running runs to finish", m.contentWidth())}
	case stopAtOnce:
		return []string{tuicommon.Truncate("Stopping at once...", m.contentWidth())}
	}
	return nil
}

// progressHelp returns the key hints of the progress screen. While the session
// can be stopped, the cancel key is named for that instead of for quitting.
func (m Model) progressHelp() []tuicommon.HelpEntry {
	help := []tuicommon.HelpEntry{{Key: "p", Desc: "pause/resume"}}
	if m.progress.Block() != nil {
		help = append(help, tuicommon.HelpEntry{Key: "t", Desc: "try now"})
	}
	if !m.canStop() {
		return append(help, tuicommon.EntryScreenHelp()...)
	}
	return append(help, tuicommon.HelpEntry{Key: tuicommon.GlobalKeys.Cancel.Help().Key, Desc: "stop"})
}
