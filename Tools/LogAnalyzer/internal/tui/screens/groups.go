package screens

import (
	"errors"
	"slices"

	tea "github.com/charmbracelet/bubbletea"

	"mosaic-common/tui/widgets"

	"mosaic-log-analyzer/internal/domain"
)

// ScreenGroups is the run groups screen.
const ScreenGroups ScreenID = "groups"

// Reasons a group action is refused. Returned by tui.RunGroups; declared here
// because the screen shows ErrNoRunsSelected itself and cannot import tui.
var (
	ErrGroupNameBlank = errors.New("enter a group name")
	ErrGroupNameUsed  = errors.New("a group with this name already exists")
	ErrNoRunsSelected = errors.New("select runs on the runs list first")
)

// twoGroupsNeeded is said when there is nothing to compare.
const twoGroupsNeeded = "a comparison needs at least two groups"

// GroupAction is what the groups screen asks the model to do.
type GroupAction uint8

const (
	GroupNone        GroupAction = iota
	GroupCreate                  // Name
	GroupRename                  // Group, Name
	GroupDelete                  // Group; sent after confirmation
	GroupAddSelected             // Group
	GroupRemoveRun               // Group, RunID
	GroupCompare                 // Groups
)

// GroupRequest is one request of the groups screen.
type GroupRequest struct {
	Action GroupAction
	Group  string // the group acted on
	Name   string // the entered name
	RunID  string
	Groups []string // chosen groups, in list order
}

// groupEntry is the name entry of a new or renamed group. It is kept after the
// name was submitted, so that a refused name can be edited.
type groupEntry struct {
	input   *widgets.TextInput
	open    bool
	rename  string // the group being renamed, "" for a new group
	refusal string // why the submitted name was refused
}

// GroupsScreen lists the run groups and their members.
type GroupsScreen struct {
	groups   []domain.RunGroup
	names    domain.RunNames
	selected int // runs selected on the runs list
	chosen   map[string]bool

	cursor, offset int // of the group list
	member         string
	inMembers      bool // the member list of the group named member is showing
	memberCursor   int
	memberOffset   int

	entry    groupEntry
	deleting string // group whose deletion is being asked about, "" for none
	status   string // shown until the next key

	request GroupRequest
	back    bool

	width, height int
	styles        Styles
	pageChrome
}

// NewGroupsScreen builds the groups screen; selected is the number of runs
// selected on the runs list.
func NewGroupsScreen(groups []domain.RunGroup, names domain.RunNames, selected, width, height int, styles Styles) *GroupsScreen {
	return &GroupsScreen{
		groups:   groups,
		names:    names,
		selected: selected,
		chosen:   map[string]bool{},
		width:    width,
		height:   height,
		styles:   styles,
	}
}

// Request returns the pending request; Reset clears it.
func (s *GroupsScreen) Request() GroupRequest { return s.request }

// SetGroups replaces the shown groups. Choices stay with their group, also
// across a rename.
func (s *GroupsScreen) SetGroups(groups []domain.RunGroup) {
	s.carryRenamedChoice(groups)
	s.groups = groups
	for name := range s.chosen {
		if indexOfGroup(groups, name) < 0 {
			delete(s.chosen, name)
		}
	}
	s.cursor = clampIndex(s.cursor, len(groups))
	if !s.inMembers {
		return
	}
	if i := indexOfGroup(groups, s.member); i >= 0 {
		s.memberCursor = clampIndex(s.memberCursor, len(groups[i].RunIDs))
		return
	}
	s.inMembers = false
}

// carryRenamedChoice moves the choice of the group last renamed to its new name.
func (s *GroupsScreen) carryRenamedChoice(groups []domain.RunGroup) {
	old := s.entry.rename
	if old == "" || s.entry.open || !s.chosen[old] || indexOfGroup(groups, old) >= 0 {
		return
	}
	renamed := domain.NormalizeDisplayName(s.entry.input.Value())
	if indexOfGroup(groups, renamed) >= 0 {
		delete(s.chosen, old)
		s.chosen[renamed] = true
	}
}

func indexOfGroup(groups []domain.RunGroup, name string) int {
	return slices.IndexFunc(groups, func(g domain.RunGroup) bool { return g.Name == name })
}

// SetStatus shows one status line until the next key.
func (s *GroupsScreen) SetStatus(text string) { s.status = text }

// RefuseName keeps the name entry open with its text and shows the message.
func (s *GroupsScreen) RefuseName(text string) {
	if s.entry.input == nil {
		s.status = text
		return
	}
	s.entry.open = true
	s.entry.refusal = text
}

// ID implements Screen.
func (s *GroupsScreen) ID() ScreenID { return ScreenGroups }

// Init implements Screen.
func (s *GroupsScreen) Init() tea.Cmd { return nil }

// Update implements Screen. An open name entry, question or help overlay takes
// every key.
func (s *GroupsScreen) Update(msg tea.Msg) (Screen, tea.Cmd) {
	key, isKey := msg.(tea.KeyMsg)
	if s.entry.open {
		return s, s.updateEntry(msg)
	}
	if !isKey {
		return s, nil
	}
	k := key.String()
	s.status = ""
	switch {
	case s.deleting != "":
		s.answerDelete(k)
	case s.help.handle(k):
	case s.inMembers:
		s.handleMemberKey(k)
	default:
		return s, s.handleListKey(k)
	}
	return s, nil
}

func (s *GroupsScreen) updateEntry(msg tea.Msg) tea.Cmd {
	cmd := s.entry.input.Update(msg)
	switch {
	case s.entry.input.Back():
		s.entry = groupEntry{}
	case s.entry.input.Done():
		s.entry.input.Reset()
		s.entry.open, s.entry.refusal = false, ""
		s.request = GroupRequest{Action: GroupCreate, Name: s.entry.input.Value()}
		if s.entry.rename != "" {
			s.request.Action, s.request.Group = GroupRename, s.entry.rename
		}
	}
	return cmd
}

// openEntry asks for the name of a new group, or of the group rename.
func (s *GroupsScreen) openEntry(rename string) tea.Cmd {
	label := "Name of the new group:"
	if rename != "" {
		label = "New name of the group:"
	}
	input := widgets.NewTextInput(label, "", s.width, textInputStyles(s.styles))
	input.SetValue(rename)
	s.entry = groupEntry{input: input, open: true, rename: rename}
	return input.Init()
}

func (s *GroupsScreen) answerDelete(key string) {
	switch key {
	case "y", "Y":
		s.request = GroupRequest{Action: GroupDelete, Group: s.deleting}
		s.deleting = ""
	case "n", "N", "esc":
		s.deleting = ""
	}
}

func (s *GroupsScreen) handleListKey(key string) tea.Cmd {
	switch key {
	case "up", "k":
		s.cursor = clampIndex(s.cursor-1, len(s.groups))
	case "down", "j":
		s.cursor = clampIndex(s.cursor+1, len(s.groups))
	case "esc", "q":
		s.back = true
	case KeyNewGroup:
		if s.selected == 0 {
			s.status = ErrNoRunsSelected.Error()
			return nil
		}
		return s.openEntry("")
	case KeyCompare:
		s.requestComparison()
	default:
		return s.handleGroupKey(key)
	}
	return nil
}

// handleGroupKey applies the keys that act on the highlighted group.
func (s *GroupsScreen) handleGroupKey(key string) tea.Cmd {
	if len(s.groups) == 0 {
		return nil
	}
	name := s.groups[s.cursor].Name
	switch key {
	case "enter":
		s.inMembers, s.member = true, name
		s.memberCursor, s.memberOffset = 0, 0
	case KeySelectRun:
		if s.chosen[name] {
			delete(s.chosen, name)
		} else {
			s.chosen[name] = true
		}
	case KeyAddToGroup:
		s.request = GroupRequest{Action: GroupAddSelected, Group: name}
	case KeyRenameGroup:
		return s.openEntry(name)
	case KeyDelete:
		s.deleting = name
	}
	return nil
}

func (s *GroupsScreen) handleMemberKey(key string) {
	ids := s.memberIDs()
	switch key {
	case "up", "k":
		s.memberCursor = clampIndex(s.memberCursor-1, len(ids))
	case "down", "j":
		s.memberCursor = clampIndex(s.memberCursor+1, len(ids))
	case "esc", "q":
		s.inMembers = false
	case KeyDelete:
		if len(ids) > 0 {
			s.request = GroupRequest{Action: GroupRemoveRun, Group: s.member, RunID: ids[s.memberCursor]}
		}
	}
}

// memberIDs are the runs of the group whose member list is showing.
func (s *GroupsScreen) memberIDs() []string {
	if i := indexOfGroup(s.groups, s.member); i >= 0 {
		return s.groups[i].RunIDs
	}
	return nil
}

// requestComparison asks for the chosen groups, or all without a choice.
func (s *GroupsScreen) requestComparison() {
	var names []string
	for _, g := range s.groups {
		if len(s.chosen) == 0 || s.chosen[g.Name] {
			names = append(names, g.Name)
		}
	}
	if len(names) < 2 {
		s.status = twoGroupsNeeded
		return
	}
	s.request = GroupRequest{Action: GroupCompare, Groups: names}
}

// Back implements RunView.
func (s *GroupsScreen) Back() bool { return s.back }

// Requested implements RunView.
func (s *GroupsScreen) Requested() (ScreenID, bool) { return "", false }

// Reset implements RunView.
func (s *GroupsScreen) Reset() {
	s.back = false
	s.request = GroupRequest{}
}
