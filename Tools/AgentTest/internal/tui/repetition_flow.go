package tui

// The repetition setting: what the selected suites run by default, the user's
// override, and how both are shown before a run.

import (
	"fmt"
	"path/filepath"
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"mosaic-agent-test/internal/tui/screens"
)

// suiteNames gives each suite path its display name: the file name without
// ".suite.yaml", or the whole path when two of the suites share that name.
func suiteNames(paths []string) []string {
	names := make([]string, len(paths))
	count := map[string]int{}
	for i, path := range paths {
		names[i] = strings.TrimSuffix(filepath.Base(path), ".suite.yaml")
		count[names[i]]++
	}
	for i, name := range names {
		if count[name] > 1 {
			names[i] = paths[i]
		}
	}
	return names
}

// describeSuites resolves what each suite runs without an override. A suite
// that cannot be resolved is described as not known; the error reports the
// first such suite.
func (m Model) describeSuites(paths []string) ([]screens.SuiteRepetitions, error) {
	var firstErr error
	names := suiteNames(paths)
	described := make([]screens.SuiteRepetitions, len(paths))
	for i, path := range paths {
		described[i].Suite = names[i]
		if m.opts.ResolveSuiteDefaults == nil {
			continue
		}
		defaults, err := m.opts.ResolveSuiteDefaults(path)
		if err != nil {
			if firstErr == nil {
				firstErr = fmt.Errorf("cannot load suite defaults for %s: %w", names[i], err)
			}
			continue
		}
		described[i].Range = defaults.Repetitions
	}
	return described, firstErr
}

// coveredSuites are the suites a settings overview speaks about: the confirmed
// ones, or during suite selection those Enter would confirm.
func (m Model) coveredSuites() []string {
	if m.screen != ScreenSuiteSelect && len(m.selectedSuites) > 0 {
		return m.selectedSuites
	}
	if m.suiteMultiSelect != nil {
		if toggled := m.suiteMultiSelect.SelectedIDs(); len(toggled) > 0 {
			return toggled
		}
	}
	if m.suiteCursor < len(m.opts.Suites) {
		return []string{m.opts.Suites[m.suiteCursor]}
	}
	return nil
}

// repetitionsDisplay shows the override, or else the defaults of all covered
// suites.
func (m Model) repetitionsDisplay() string {
	if m.repetitions != nil {
		return fmt.Sprintf("%d (override)", *m.repetitions)
	}
	described, _ := m.describeSuites(m.coveredSuites())
	if len(described) == 0 {
		return "suite default"
	}
	texts := make([]string, len(described))
	for i, d := range described {
		texts[i] = d.String()
	}
	return strings.Join(texts, ", ") + " (suite defaults)"
}

// newRepetitionsScreen builds the screen from the current override, the
// confirmed suites and the terminal size.
func (m Model) newRepetitionsScreen() *screens.RepetitionsScreen {
	var styles screens.Styles // unstyled, like the other setting screens
	return screens.NewRepetitionsScreen(m.repetitions, m.suiteDefaults, m.width, m.height, styles)
}

// showRepetitionsScreen moves to the Repetitions screen. The screen is built
// anew so that it cannot differ from the override or the terminal size.
func (m Model) showRepetitionsScreen() Model {
	m.repetitionsScr = m.newRepetitionsScreen()
	m.screen = ScreenRepetitions
	return m
}

func (m Model) updateRepetitionsScreen(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	if m.repetitionsScr == nil {
		return m, nil
	}
	cmd := m.repetitionsScr.Update(msg)
	if m.repetitionsScr.Done() {
		m.repetitions = m.repetitionsScr.Value()
		m.repetitionsScr.Reset()
		m.screen = ScreenReportPath
	} else if m.repetitionsScr.Back() {
		m.repetitionsScr.Reset()
		m.screen = ScreenRetention
	}
	return m, cmd
}
