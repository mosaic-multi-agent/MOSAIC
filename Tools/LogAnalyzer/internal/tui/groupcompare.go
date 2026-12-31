package tui

// The group comparison in the model: opening it from the groups screen and
// returning there.

import (
	"slices"

	tea "github.com/charmbracelet/bubbletea"

	"mosaic-log-analyzer/internal/app"
	"mosaic-log-analyzer/internal/domain"
	"mosaic-log-analyzer/internal/tui/screens"
)

const screenGroupCompare screenName = screenName(screens.ScreenGroupCompare)

// groupCompareView is the comparison screen together with the groups screen it
// was opened from, which keeps its cursor and chosen groups for the way back.
type groupCompareView struct {
	*screens.GroupCompareScreen
	from   *screens.GroupsScreen
	groups []domain.RunGroup // the compared groups
}

// openGroupCompare compares the named groups on the model's current report; the
// screen stays where it is when there are fewer than two.
func (m Model) openGroupCompare(from *screens.GroupsScreen, names []string) Model {
	var chosen []domain.RunGroup
	for _, g := range m.groups.All() {
		if slices.Contains(names, g.Name) {
			chosen = append(chosen, g)
		}
	}
	cmp, ok := app.CompareGroups(m.report, chosen)
	if !ok {
		return m
	}
	page := screens.NewGroupCompareScreen(cmp, m.width, m.height, m.screenStyles())
	m.runView = groupCompareView{GroupCompareScreen: page, from: from, groups: chosen}
	m.screen = screenGroupCompare
	return m
}

// updateGroupCompare routes a message to the comparison screen.
func (m Model) updateGroupCompare(msg tea.Msg) (tea.Model, tea.Cmd) {
	view, ok := m.runView.(groupCompareView)
	if !ok {
		m.screen = screenRuns
		return m, nil
	}
	_, cmd := view.Update(msg)
	if view.Back() {
		view.Reset()
		m.runView = view.from
		m.screen = screenGroups
	}
	return m, cmd
}
