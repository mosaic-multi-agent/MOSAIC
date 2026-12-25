package tui

// The block settings: their place at the end of the run configuration and how
// they are listed.

import (
	"strconv"

	tea "github.com/charmbracelet/bubbletea"

	"mosaic-agent-test/internal/domain"
	"mosaic-agent-test/internal/tui/screens"
)

// blockScreens are the setting screens of one visit of the run configuration.
type blockScreens struct {
	after   *screens.BlockAfterScreen
	maxWait *screens.BlockMaxWaitScreen
	tries   *screens.BlockTriesScreen
}

// effectiveBlock is the block settings in force: what the user entered, with
// the defaults for the rest.
func (m Model) effectiveBlock() domain.BlockSettings {
	s, d := m.blockSettings, domain.DefaultBlockSettings()
	if s.FailedLaunches == 0 {
		s.FailedLaunches = d.FailedLaunches
	}
	if s.LongestWait == 0 {
		s.LongestWait = d.LongestWait
	}
	if s.Tries == 0 {
		s.Tries = d.Tries
	}
	return s
}

func newBlockScreens(initial domain.BlockSettings, width int, styles screens.Styles) blockScreens {
	return blockScreens{
		after:   screens.NewBlockAfterScreen(initial.FailedLaunches, width, styles),
		maxWait: screens.NewBlockMaxWaitScreen(initial.LongestWait, width, styles),
		tries:   screens.NewBlockTriesScreen(initial.Tries, width, styles),
	}
}

// settingScreen is what the block setting screens have in common.
type settingScreen interface {
	Update(msg tea.Msg) tea.Cmd
	View() string
	Done() bool
	Back() bool
	Reset()
	WasEdited() bool
	Resize(width int)
}

// screen returns the block setting screen shown as s, nil for any other screen.
func (b blockScreens) screen(s Screen) settingScreen {
	switch {
	case s == ScreenBlockAfter && b.after != nil:
		return b.after
	case s == ScreenBlockMaxWait && b.maxWait != nil:
		return b.maxWait
	case s == ScreenBlockTries && b.tries != nil:
		return b.tries
	}
	return nil
}

func (b blockScreens) view(s Screen) string {
	if scr := b.screen(s); scr != nil {
		return scr.View()
	}
	return ""
}

func (b blockScreens) resize(s Screen, width int) {
	if scr := b.screen(s); scr != nil {
		scr.Resize(width)
	}
}

// updateBlockScreen drives the three block setting screens. A value is only
// taken over when the user typed it, so that a confirmed default stays unset.
// Confirming the last screen starts the run.
func (m Model) updateBlockScreen(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	scr := m.blockScr.screen(m.screen)
	if scr == nil {
		return m, nil
	}
	cmd := scr.Update(msg)
	previous, next := ScreenMaxConcurrentRuns, ScreenBlockMaxWait
	switch m.screen {
	case ScreenBlockMaxWait:
		previous, next = ScreenBlockAfter, ScreenBlockTries
	case ScreenBlockTries:
		previous, next = ScreenBlockMaxWait, ""
	}
	switch {
	case scr.Done():
		if scr.WasEdited() {
			m = m.takeBlockValue()
		}
		scr.Reset()
		if next == "" {
			return m.startSelectedSuites()
		}
		m.screen = next
	case scr.Back():
		scr.Reset()
		m.screen = previous
	}
	return m, cmd
}

// takeBlockValue stores the value confirmed on the current block screen.
func (m Model) takeBlockValue() Model {
	switch m.screen {
	case ScreenBlockAfter:
		m.blockSettings.FailedLaunches = m.blockScr.after.Value()
	case ScreenBlockMaxWait:
		m.blockSettings.LongestWait = m.blockScr.maxWait.Value()
	case ScreenBlockTries:
		m.blockSettings.Tries = m.blockScr.tries.Value()
	}
	return m
}

// blockEntries lists the block settings, marking those left at their default.
func (m Model) blockEntries() []SettingsEntry {
	effective := m.effectiveBlock()
	mark := func(value string, isDefault bool) string {
		if isDefault {
			return value + " (default)"
		}
		return value
	}
	return []SettingsEntry{
		{
			Kind:     SettingBlockAfter,
			Label:    "Block after failed launches",
			Display:  mark(strconv.Itoa(effective.FailedLaunches), m.blockSettings.FailedLaunches == 0),
			EditMode: EditNumeric,
		},
		{
			Kind:     SettingBlockMaxWait,
			Label:    "Longest wait between tries",
			Display:  mark(screens.FormatWait(effective.LongestWait), m.blockSettings.LongestWait == 0),
			EditMode: EditInline,
		},
		{
			Kind:     SettingBlockTries,
			Label:    "Tries before stopping",
			Display:  mark(strconv.Itoa(effective.Tries), m.blockSettings.Tries == 0),
			EditMode: EditNumeric,
		},
	}
}
