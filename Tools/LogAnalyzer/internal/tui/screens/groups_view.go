package screens

// Drawing of the groups screen: the group list, the member list, the name entry
// and the question before a group is deleted.

import (
	"fmt"

	tuicommon "mosaic-common/tui"
	"mosaic-common/tui/kit/chrome"
	"mosaic-common/tui/kit/textwidth"

	"mosaic-log-analyzer/internal/domain"
)

const groupsTitle = "Run groups"

// chosenMarker marks a group chosen for comparison; plain ASCII, so it needs no
// colour.
const chosenMarker = "*"

var groupListKeys = []tuicommon.HelpEntry{
	{Key: "↑/↓", Desc: "navigate"}, {Key: "enter", Desc: "members"}, {Key: KeyNewGroup, Desc: "new group"},
	{Key: spaceKeyName, Desc: "choose"}, {Key: KeyCompare, Desc: "compare"}, {Key: KeyAddToGroup, Desc: "add runs"},
	{Key: KeyRenameGroup, Desc: "rename"}, {Key: KeyDelete, Desc: "delete"}, {Key: "esc", Desc: "back"},
}

var groupMemberKeys = []tuicommon.HelpEntry{
	{Key: "↑/↓", Desc: "navigate"}, {Key: KeyDelete, Desc: "remove run"}, {Key: "esc", Desc: "back to the groups"},
}

var groupEntryKeys = []tuicommon.HelpEntry{{Key: "enter", Desc: "save"}, {Key: "esc", Desc: "cancel"}}

var groupDeleteKeys = []tuicommon.HelpEntry{{Key: "y", Desc: "delete"}, {Key: "n/esc", Desc: "keep"}}

func groupsOverlayGroups() []chrome.HelpGroup {
	return []chrome.HelpGroup{
		{Title: "This screen", Entries: []tuicommon.HelpEntry{
			{Key: KeyNewGroup, Desc: "new group from the selected runs"},
			{Key: KeyAddToGroup, Desc: "add the selected runs to the highlighted group"},
			{Key: KeyRenameGroup, Desc: "rename the highlighted group"},
			{Key: KeyDelete, Desc: "delete the group; in its member list, remove the run"},
			{Key: spaceKeyName, Desc: "choose or unchoose the group for a comparison (marked " + chosenMarker + ")"},
			{Key: KeyCompare, Desc: "compare the chosen groups, or all groups without a choice"},
		}},
		{Title: "Navigation", Entries: []tuicommon.HelpEntry{
			{Key: "↑/↓ j/k", Desc: "move the selection"},
			{Key: "enter", Desc: "show the members of the group"},
			{Key: "esc", Desc: "back to the groups, then to the runs list"},
			{Key: "q", Desc: "same as esc"},
			{Key: KeyHelp, Desc: "show or hide this help"},
			{Key: "ctrl+c", Desc: "quit"},
		}},
	}
}

// View implements Screen.
func (s *GroupsScreen) View(width, height int) string {
	s.width, s.height = width, height
	head := s.headLines(width)
	budget := PageBodyHeight(height) - len(head)

	var rows []string
	var w Window
	count := len(s.groups)
	switch {
	case s.inMembers:
		ids := s.memberIDs()
		count = len(ids)
		w = ScrollWindow(s.memberOffset, s.memberCursor, count, budget)
		s.memberOffset = w.Offset
		rows = s.memberRows(ids, w, width)
	default:
		w = ScrollWindow(s.offset, s.cursor, count, budget)
		s.offset = w.Offset
		rows = s.groupRows(w, width)
	}

	page := Page{Title: groupsTitle, Badges: s.badges(), Keys: s.keys(), Help: !s.entry.open && s.deleting == "",
		Hint: FormatScrollHint(w, count)}
	return s.render(page, groupsOverlayGroups(), append(head, rows...), width, height, s.styles)
}

func (s *GroupsScreen) keys() []tuicommon.HelpEntry {
	switch {
	case s.entry.open:
		return groupEntryKeys
	case s.deleting != "":
		return groupDeleteKeys
	case s.inMembers:
		return groupMemberKeys
	}
	return groupListKeys
}

func (s *GroupsScreen) badges() []PageBadge {
	badges := []PageBadge{{Text: countLabel(len(s.groups), "group"), Role: tuicommon.RoleDataActor}}
	if s.selected > 0 {
		badges = append(badges, PageBadge{Text: fmt.Sprintf("%d selected", s.selected), Role: tuicommon.RoleSignalGood})
	}
	return badges
}

// headLines are the lines above the list: the name entry, the question, the
// status, or the heading of the member list.
func (s *GroupsScreen) headLines(width int) []string {
	st := s.styles
	var lines []string
	warn := func(text string) {
		for _, l := range WrapText(text, width) {
			lines = append(lines, st.Warning.Render(l))
		}
	}
	if s.entry.open {
		s.entry.input.Resize(width)
		lines = append(lines, splitLines(s.entry.input.View())...)
		if s.entry.refusal != "" {
			warn(s.entry.refusal)
		}
	}
	if s.deleting != "" {
		warn("Delete the group " + s.deleting + "? (y/n)")
	}
	if s.status != "" {
		warn(s.status)
	}
	if s.inMembers {
		lines = append(lines, st.Subtitle.Render(textwidth.Truncate("Members of "+s.member, width)))
		if len(s.memberIDs()) == 0 {
			lines = append(lines, st.Muted.Render("(no runs)"))
		}
	} else if len(s.groups) == 0 {
		lines = append(lines, st.Muted.Render("(no groups)"))
	}
	return lines
}

// groupRows are the visible rows of the group list. A long name is shortened so
// that the number of runs stays.
func (s *GroupsScreen) groupRows(w Window, width int) []string {
	rows := make([]string, 0, w.Count)
	for i := w.Offset; i < w.End(); i++ {
		g := s.groups[i]
		mark := " "
		if s.chosen[g.Name] {
			mark = chosenMarker
		}
		size := "  " + countLabel(len(g.RunIDs), "run")
		name := textwidth.Truncate(g.Name, max(width-textwidth.Of(size)-3, 1))
		rows = append(rows, s.row(i == s.cursor, mark+" "+name+size, width))
	}
	return rows
}

func (s *GroupsScreen) memberRows(ids []string, w Window, width int) []string {
	rows := make([]string, 0, w.Count)
	for i := w.Offset; i < w.End(); i++ {
		run := domain.RunRef{ID: ids[i]}
		rows = append(rows, s.row(i == s.memberCursor, RunText(run, s.names.Of(run)), width))
	}
	return rows
}

// row draws one list row; the highlighted one has a cursor that needs no colour.
func (s *GroupsScreen) row(highlighted bool, text string, width int) string {
	cursor, style := " ", s.styles.Body
	if highlighted {
		cursor, style = ">", s.styles.Selected
	}
	return style.Render(textwidth.Truncate(cursor+text, width))
}

// Help implements Screen.
func (s *GroupsScreen) Help() string { return shortHelpText("", s.keys()) }
