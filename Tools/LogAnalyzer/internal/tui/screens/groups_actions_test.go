package screens_test

// The requests of the groups screen: creating, renaming, deleting, changing
// members and choosing groups for comparison.

import (
	"regexp"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"mosaic-log-analyzer/internal/domain"
	"mosaic-log-analyzer/internal/tui/screens"
)

var twoNeededRE = regexp.MustCompile(`(?i)(at least (two|2)\b|\b(two|2) (or more )?groups)`)

// typeName sends the characters of a name one by one.
func typeName(s *screens.GroupsScreen, name string) {
	for _, r := range name {
		press(s, string(r))
	}
}

func assertNoRequest(t *testing.T, s *screens.GroupsScreen) {
	t.Helper()
	assertRequest(t, s, screens.GroupRequest{})
}

func TestGroupsScreen_NewAsksForANameAndRequestsTheGroup(t *testing.T) {
	s := newGroupsPage(threeGroups(), groupsW, tallH)

	press(s, screens.KeyNewGroup)
	assertNoRequest(t, s)
	typeName(s, "fresh")
	press(s, "enter")

	assertRequest(t, s, screens.GroupRequest{Action: screens.GroupCreate, Name: "fresh"})
	s.Reset()
	assertNoRequest(t, s)
}

func TestGroupsScreen_TheNameEntryTakesEveryKey(t *testing.T) {
	s := newGroupsPage(threeGroups(), groupsW, tallH)
	const name = "ndrac?qu jk"

	press(s, screens.KeyNewGroup)
	typeName(s, name)

	assertNoRequest(t, s)
	if s.Back() {
		t.Fatal("typing must not leave the screen")
	}
	press(s, "enter")
	assertRequest(t, s, screens.GroupRequest{Action: screens.GroupCreate, Name: name})
}

func TestGroupsScreen_EscAbandonsTheNameEntry(t *testing.T) {
	colourOff(t)
	s := newGroupsPage(threeGroups(), groupsW, tallH)

	press(s, screens.KeyNewGroup)
	typeName(s, "abandoned")
	press(s, "esc")

	assertNoRequest(t, s)
	if s.Back() {
		t.Error("esc must only abandon the entry")
	}
	assertNotContains(t, groupsView(s), "abandoned")
	press(s, screens.KeyAddToGroup)
	assertRequest(t, s, screens.GroupRequest{Action: screens.GroupAddSelected, Group: "SCL"})
}

func TestGroupsScreen_NewWithoutSelectedRunsSaysSoWithoutAName(t *testing.T) {
	colourOff(t)
	s := screens.NewGroupsScreen(threeGroups(), groupNames(), 0, groupsW, tallH, paletteStyles())

	press(s, screens.KeyNewGroup)
	assertContains(t, groupsView(s), screens.ErrNoRunsSelected.Error())

	press(s, "enter")
	if got := s.Request(); got.Action == screens.GroupCreate {
		t.Errorf("no group may be requested, got %+v", got)
	}
}

func TestGroupsScreen_RefuseNameKeepsTheEntryAndItsText(t *testing.T) {
	colourOff(t)
	s := newGroupsPage(threeGroups(), groupsW, tallH)
	press(s, screens.KeyNewGroup)
	typeName(s, "KPA")
	press(s, "enter")
	s.Reset()

	s.RefuseName("that one is taken")

	assertContains(t, groupsView(s), "that one is taken", "KPA")
	typeName(s, "-b")
	press(s, "enter")
	assertRequest(t, s, screens.GroupRequest{Action: screens.GroupCreate, Name: "KPA-b"})
}

func TestGroupsScreen_RenameIsPrefilledWithTheGroupName(t *testing.T) {
	s := newGroupsPage(threeGroups(), groupsW, tallH)

	press(s, "down", screens.KeyRenameGroup, "enter")

	assertRequest(t, s, screens.GroupRequest{Action: screens.GroupRename, Group: "KPA", Name: "KPA"})
}

func TestGroupsScreen_RenameRequestsTheEditedName(t *testing.T) {
	s := newGroupsPage(threeGroups(), groupsW, tallH)

	press(s, screens.KeyRenameGroup)
	pressTimes(s, tea.KeyBackspace, len("SCL"))
	typeName(s, "new one")
	press(s, "enter")

	assertRequest(t, s, screens.GroupRequest{Action: screens.GroupRename, Group: "SCL", Name: "new one"})
}

func TestGroupsScreen_DeletingAGroupAsksFirst(t *testing.T) {
	s := newGroupsPage(threeGroups(), groupsW, tallH)

	press(s, "down", screens.KeyDelete)
	assertNoRequest(t, s)
	press(s, "y")

	assertRequest(t, s, screens.GroupRequest{Action: screens.GroupDelete, Group: "KPA"})
}

func TestGroupsScreen_DecliningTheQuestionKeepsTheGroup(t *testing.T) {
	s := newGroupsPage(threeGroups(), groupsW, tallH)

	press(s, screens.KeyDelete, "n")

	assertNoRequest(t, s)
	if s.Back() {
		t.Error("declining must stay on the screen")
	}
	press(s, screens.KeyAddToGroup)
	assertRequest(t, s, screens.GroupRequest{Action: screens.GroupAddSelected, Group: "SCL"})
}

func TestGroupsScreen_AddRequestsTheHighlightedGroup(t *testing.T) {
	s := newGroupsPage(threeGroups(), groupsW, tallH)

	press(s, "down", "down", screens.KeyAddToGroup)

	assertRequest(t, s, screens.GroupRequest{Action: screens.GroupAddSelected, Group: "Empty"})
}

func TestGroupsScreen_DeleteInTheMemberListRemovesTheRunAtOnce(t *testing.T) {
	s := newGroupsPage(threeGroups(), groupsW, tallH)

	press(s, "enter", "down", screens.KeyDelete)

	assertRequest(t, s, screens.GroupRequest{Action: screens.GroupRemoveRun, Group: "SCL", RunID: groupUnnamedRun})
}

func TestGroupsScreen_SetStatusShowsOneLineUntilTheNextKey(t *testing.T) {
	colourOff(t)
	s := newGroupsPage(threeGroups(), groupsW, tallH)

	s.SetStatus("something was refused")
	assertContains(t, groupsView(s), "something was refused")

	press(s, "down")
	assertNotContains(t, groupsView(s), "something was refused")
}

func TestGroupsScreen_ChosenGroupsAreMarkedWithoutColourAndCanBeUnchosen(t *testing.T) {
	colourOff(t)
	s := newGroupsPage(threeGroups(), groupsW, tallH)
	press(s, "down")
	plainRow := rowFor(t, groupsView(s), "SCL")

	press(s, "up", screens.KeySelectRun, "down")
	if got := rowFor(t, groupsView(s), "SCL"); got == plainRow {
		t.Errorf("a chosen group must be marked, row is %q either way", got)
	}

	press(s, "up", screens.KeySelectRun, "down")
	if got := rowFor(t, groupsView(s), "SCL"); got != plainRow {
		t.Errorf("an unchosen group has no mark: %q, want %q", got, plainRow)
	}
}

func TestGroupsScreen_CompareRequestsTheChosenGroupsInListOrder(t *testing.T) {
	s := newGroupsPage(threeGroups(), groupsW, tallH)

	press(s, "down", "down", screens.KeySelectRun, "up", "up", screens.KeySelectRun, screens.KeyCompare)

	assertRequest(t, s, screens.GroupRequest{Action: screens.GroupCompare, Groups: []string{"SCL", "Empty"}})
}

func TestGroupsScreen_CompareWithoutAChoiceRequestsAllGroups(t *testing.T) {
	s := newGroupsPage(threeGroups(), groupsW, tallH)

	press(s, screens.KeyCompare)

	assertRequest(t, s, screens.GroupRequest{Action: screens.GroupCompare, Groups: []string{"SCL", "KPA", "Empty"}})
}

func TestGroupsScreen_CompareNeedsAtLeastTwoGroups(t *testing.T) {
	cases := map[string]struct {
		groups []domain.RunGroup
		keys   []string
	}{
		"one chosen": {threeGroups(), []string{screens.KeySelectRun}},
		"one group":  {threeGroups()[:1], nil},
		"no group":   {nil, nil},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			colourOff(t)
			s := newGroupsPage(c.groups, groupsW, tallH)
			press(s, c.keys...)

			press(s, screens.KeyCompare)

			assertNoRequest(t, s)
			view := groupsView(s)
			if !twoNeededRE.MatchString(view) {
				t.Errorf("the page must say that two groups are needed\n%s", view)
			}
		})
	}
}

func TestGroupsScreen_ARenamedGroupStaysChosen(t *testing.T) {
	s := newGroupsPage(threeGroups(), groupsW, tallH)
	press(s, screens.KeySelectRun, "down", screens.KeySelectRun, "up", screens.KeyRenameGroup)
	typeName(s, "-b")
	press(s, "enter")
	s.Reset()
	renamed := threeGroups()
	renamed[0].Name = "SCL-b"

	s.SetGroups(renamed)
	press(s, screens.KeyCompare)

	assertRequest(t, s, screens.GroupRequest{Action: screens.GroupCompare, Groups: []string{"SCL-b", "KPA"}})
}

func TestGroupsScreen_ADeletedGroupIsNoLongerChosen(t *testing.T) {
	// A fourth, unchosen group: choices kept by list position would move onto it.
	groups := append(threeGroups(), domain.RunGroup{Name: "Last"})
	s := newGroupsPage(groups, groupsW, tallH)
	press(s, screens.KeySelectRun, "down", screens.KeySelectRun, "down", screens.KeySelectRun)

	s.SetGroups(groups[1:])
	press(s, screens.KeyCompare)

	assertRequest(t, s, screens.GroupRequest{Action: screens.GroupCompare, Groups: []string{"KPA", "Empty"}})
}
