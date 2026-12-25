package tui

// The screens of the saved suites: their state and the handling of keys. The
// work they start runs in the background, see saved_suites_work.go.

import (
	tea "github.com/charmbracelet/bubbletea"

	tuicommon "mosaic-common/tui"

	"mosaic-agent-test/internal/savedsuite"
	"mosaic-agent-test/internal/suitecheck"
)

// The screens of the saved suites.
const (
	ScreenSavedSuites       Screen = "saved_suites"
	ScreenSavedSuiteConfirm Screen = "saved_suite_confirm" // restart tests or delete
	ScreenSavedSuiteNotice  Screen = "saved_suite_notice"  // refusal, error or written report
)

// savedSuitesView is the state of one visit of the saved suites. It is created
// when the list is opened and dropped when it is left, so a background result
// carrying another view is out of date and is ignored.
type savedSuitesView struct {
	entries []savedsuite.Summary
	cursor  int
	loading bool
	loadErr error

	// busy is true while an action on a suite is in flight; no further action
	// starts meanwhile.
	busy bool

	// target is the suite the confirmation is about.
	target savedsuite.Summary
	// deleting tells whether the confirmation deletes the target; otherwise it
	// restarts the changed tests.
	deleting bool
	changed  []suitecheck.ChangedTest
	// confirmed are the IDs of the changed tests the user agreed to restart.
	confirmed []string

	noticeTitle string
	noticeLines []string

	// scroll is the first visible line of the confirmation or the notice.
	scroll int
}

// selected is the entry under the cursor.
func (v *savedSuitesView) selected() (savedsuite.Summary, bool) {
	if v.cursor < 0 || v.cursor >= len(v.entries) {
		return savedsuite.Summary{}, false
	}
	return v.entries[v.cursor], true
}

// openSavedSuites shows the list and loads it in the background.
func (m Model) openSavedSuites() (tea.Model, tea.Cmd) {
	m.saved = &savedSuitesView{loading: true}
	m.screen = ScreenSavedSuites
	m.statusMsg = ""
	m.statusError = false
	return m, m.listSavedSuites()
}

// updateSavedSuites handles a key on any of the saved-suite screens.
func (m Model) updateSavedSuites(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	if m.saved == nil {
		return m, nil
	}
	switch m.screen {
	case ScreenSavedSuiteConfirm:
		return m.updateSavedConfirm(msg)
	case ScreenSavedSuiteNotice:
		return m.updateSavedNotice(msg), nil
	}
	return m.updateSavedList(msg)
}

func (m Model) updateSavedList(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	v := m.saved
	switch {
	case tuicommon.MatchesKey(msg, tuicommon.GlobalKeys.Back):
		m.saved = nil
		m.statusMsg = ""
		m.statusError = false
		m.screen = ScreenModeSelect
		return m, nil
	case tuicommon.MatchesKey(msg, tuicommon.GlobalKeys.Down):
		if v.cursor < len(v.entries)-1 {
			v.cursor++
		}
		return m, nil
	case tuicommon.MatchesKey(msg, tuicommon.GlobalKeys.Up):
		if v.cursor > 0 {
			v.cursor--
		}
		return m, nil
	}

	entry, ok := v.selected()
	if !ok || v.busy {
		return m, nil
	}
	switch {
	case tuicommon.MatchesKey(msg, tuicommon.GlobalKeys.Select):
		return m.checkSavedSuite(entry)
	case msg.String() == "r":
		return m.reportSavedSuite(entry)
	case msg.String() == "d":
		v.target, v.deleting, v.scroll = entry, true, 0
		m.statusMsg = ""
		m.statusError = false
		m.screen = ScreenSavedSuiteConfirm
	}
	return m, nil
}

func (m Model) updateSavedConfirm(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	v := m.saved
	switch {
	case tuicommon.MatchesKey(msg, tuicommon.GlobalKeys.Back):
		v.confirmed, v.changed = nil, nil
		m.screen = ScreenSavedSuites
	case tuicommon.MatchesKey(msg, tuicommon.GlobalKeys.Select):
		m.screen = ScreenSavedSuites
		if v.deleting {
			return m.deleteSavedSuite(v.target)
		}
		for _, c := range v.changed {
			v.confirmed = append(v.confirmed, c.ID)
		}
		return m.continueSavedSuite(v.target.ID, v.confirmed)
	default:
		m.scrollSaved(msg)
	}
	return m, nil
}

func (m Model) updateSavedNotice(msg tea.KeyMsg) Model {
	switch {
	case tuicommon.MatchesKey(msg, tuicommon.GlobalKeys.Back),
		tuicommon.MatchesKey(msg, tuicommon.GlobalKeys.Select):
		m.screen = ScreenSavedSuites
	default:
		m.scrollSaved(msg)
	}
	return m
}

// scrollSaved moves the confirmation or notice text by one line.
func (m Model) scrollSaved(msg tea.KeyMsg) {
	v := m.saved
	switch {
	case tuicommon.MatchesKey(msg, tuicommon.GlobalKeys.Down):
		if v.scroll < m.maxSavedScroll() {
			v.scroll++
		}
	case tuicommon.MatchesKey(msg, tuicommon.GlobalKeys.Up):
		if v.scroll > 0 {
			v.scroll--
		}
	}
}

// showSavedNotice shows a text until the user goes back to the list.
func (m Model) showSavedNotice(title string, lines ...string) Model {
	m.saved.noticeTitle = title
	m.saved.noticeLines = lines
	m.saved.scroll = 0
	m.screen = ScreenSavedSuiteNotice
	return m
}
