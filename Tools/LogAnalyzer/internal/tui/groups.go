package tui

// The groups screen in the model: opening it and applying its requests to the
// named groups.

import (
	tea "github.com/charmbracelet/bubbletea"

	"mosaic-log-analyzer/internal/tui/screens"
)

const screenGroups screenName = screenName(screens.ScreenGroups)

// openGroups shows the groups screen for the current groups and selection.
func (m Model) openGroups() Model {
	var selected []string
	if m.runsScreen != nil {
		selected = m.runsScreen.SelectionIDs()
	}
	m.runView = screens.NewGroupsScreen(m.groups.All(), m.report.RunNames(), len(selected),
		m.width, m.height, m.screenStyles())
	m.screen = screenGroups
	return m
}

// updateGroups routes a message to the groups screen and applies its request.
func (m Model) updateGroups(msg tea.Msg) (tea.Model, tea.Cmd) {
	page, ok := m.runView.(*screens.GroupsScreen)
	if !ok {
		m.screen = screenRuns
		return m, nil
	}
	_, cmd := page.Update(msg)
	if page.Back() {
		page.Reset()
		m.screen = screenRuns
		return m, nil
	}
	request := page.Request()
	page.Reset()
	if request.Action == screens.GroupCompare {
		return m.openGroupCompare(page, request.Groups), cmd
	}
	m.applyGroupRequest(page, request)
	return m, cmd
}

// applyGroupRequest changes the groups as asked and answers the screen.
func (m *Model) applyGroupRequest(page *screens.GroupsScreen, req screens.GroupRequest) {
	var err error
	switch req.Action {
	case screens.GroupCreate:
		err = m.groups.Create(req.Name, m.runsScreen.SelectionIDs())
	case screens.GroupRename:
		err = m.groups.Rename(req.Group, req.Name)
	case screens.GroupAddSelected:
		err = m.groups.Add(req.Group, m.runsScreen.SelectionIDs())
	case screens.GroupDelete:
		m.groups.Delete(req.Group)
	case screens.GroupRemoveRun:
		m.groups.Remove(req.Group, req.RunID)
	default:
		return
	}
	switch {
	case err == nil:
		page.SetGroups(m.groups.All())
	case req.Action == screens.GroupCreate || req.Action == screens.GroupRename:
		page.RefuseName(err.Error())
	default:
		page.SetStatus(err.Error())
	}
}
