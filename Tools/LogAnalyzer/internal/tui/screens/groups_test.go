package screens_test

// The groups screen: what it lists, how it scrolls, how it fits narrow
// terminals and which keys it names. Its requests are in groups_actions_test.go.

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
	"testing"
	"unicode"

	tea "github.com/charmbracelet/bubbletea"

	"mosaic-log-analyzer/internal/domain"
	"mosaic-log-analyzer/internal/tui/screens"
)

var _ screens.RunView = (*screens.GroupsScreen)(nil)

const (
	groupNamedRun   = "20260201T000000Z-aaaa"
	groupUnnamedRun = "20260202T000000Z-bbbb"
	groupRunName    = "nightly baseline"
	groupsW         = 120
)

func groupNames() domain.RunNames { return domain.RunNames{groupNamedRun: groupRunName} }

// numberedRunIDs returns n distinct run IDs.
func numberedRunIDs(n int) []string {
	ids := make([]string, n)
	for i := range ids {
		ids[i] = fmt.Sprintf("run-%02d", i+1)
	}
	return ids
}

// threeGroups have 7, 5 and 0 members. The first starts with a named and an
// unnamed run.
func threeGroups() []domain.RunGroup {
	return []domain.RunGroup{
		{Name: "SCL", RunIDs: append([]string{groupNamedRun, groupUnnamedRun}, numberedRunIDs(5)...)},
		{Name: "KPA", RunIDs: numberedRunIDs(5)},
		{Name: "Empty", RunIDs: nil},
	}
}

func manyGroups(n int) []domain.RunGroup {
	groups := make([]domain.RunGroup, n)
	for i := range groups {
		groups[i] = domain.RunGroup{Name: fmt.Sprintf("group-%02d", i+1), RunIDs: []string{groupUnnamedRun}}
	}
	return groups
}

// newGroupsPage is a groups screen with three selected runs on the runs list.
func newGroupsPage(groups []domain.RunGroup, width, height int) *screens.GroupsScreen {
	return screens.NewGroupsScreen(groups, groupNames(), 3, width, height, paletteStyles())
}

func groupsView(s *screens.GroupsScreen) string { return stripStyling(s.View(groupsW, tallH)) }

func TestGroupsScreen_ListsEveryGroupWithItsNumberOfRuns(t *testing.T) {
	colourOff(t)
	s := newGroupsPage(threeGroups(), groupsW, tallH)

	view := groupsView(s)

	assertContains(t, rowFor(t, view, "SCL"), "7")
	assertContains(t, rowFor(t, view, "KPA"), "5")
	assertContains(t, rowFor(t, view, "Empty"), "0")
	assertNotContains(t, view, groupRunName, groupUnnamedRun)
}

func TestGroupsScreen_HasItsIDAndRequestsNothingAtFirst(t *testing.T) {
	s := newGroupsPage(threeGroups(), groupsW, tallH)

	if s.ID() != screens.ScreenGroups {
		t.Errorf("ID = %q, want %q", s.ID(), screens.ScreenGroups)
	}
	if got := s.Request(); got.Action != screens.GroupNone {
		t.Errorf("request = %+v, want none", got)
	}
	if s.Back() {
		t.Error("a new screen must not ask to go back")
	}
}

func TestGroupsScreen_WithoutGroupsDrawsAndIgnoresGroupKeys(t *testing.T) {
	colourOff(t)
	s := newGroupsPage(nil, groupsW, tallH)

	press(s, "down", "enter", screens.KeyDelete, "y", screens.KeyAddToGroup, screens.KeyRenameGroup, screens.KeySelectRun)

	if got := s.Request(); got.Action != screens.GroupNone {
		t.Errorf("request = %+v, want none", got)
	}
	if s.View(groupsW, tallH) == "" {
		t.Error("the page must be drawn")
	}
}

func TestGroupsScreen_EnterListsTheMembersByRunTextAndEscReturns(t *testing.T) {
	colourOff(t)
	s := newGroupsPage(threeGroups(), groupsW, tallH)

	press(s, "enter")
	members := groupsView(s)
	assertContains(t, members, groupRunName, groupUnnamedRun, "run-05")
	assertNotContains(t, members, groupNamedRun)

	press(s, "esc")
	if s.Back() {
		t.Fatal("esc in the member list returns to the groups, not to the runs list")
	}
	assertContains(t, groupsView(s), "KPA", "Empty")

	press(s, "esc")
	if !s.Back() {
		t.Error("esc on the group list must go back")
	}
}

func TestGroupsScreen_AnEmptyGroupCanBeOpenedAndLeft(t *testing.T) {
	colourOff(t)
	s := newGroupsPage(threeGroups(), groupsW, tallH)

	press(s, "down", "down", "enter", screens.KeyDelete)

	if got := s.Request(); got.Action != screens.GroupNone {
		t.Errorf("request = %+v, want none", got)
	}
	press(s, "esc")
	assertContains(t, groupsView(s), "SCL", "Empty")
}

func TestGroupsScreen_ManyGroupsScrollAndStayWithinTheHeight(t *testing.T) {
	colourOff(t)
	const height = 14
	s := newGroupsPage(manyGroups(40), groupsW, height)

	first := s.View(groupsW, height)
	assertFits(t, first, height)
	assertContains(t, first, "group-01")
	assertNotContains(t, first, "group-40")

	press(s, repeat("down", 39)...)
	last := s.View(groupsW, height)
	assertFits(t, last, height)
	assertContains(t, last, "group-40")
	assertNotContains(t, last, "group-01")

	press(s, repeat("up", 39)...)
	assertContains(t, s.View(groupsW, height), "group-01")
}

func TestGroupsScreen_ManyMembersScrollAndStayWithinTheHeight(t *testing.T) {
	colourOff(t)
	const height = 14
	s := newGroupsPage([]domain.RunGroup{{Name: "big", RunIDs: numberedRunIDs(40)}}, groupsW, height)
	press(s, "enter")

	first := s.View(groupsW, height)
	assertFits(t, first, height)
	assertContains(t, first, "run-01")
	assertNotContains(t, first, "run-40")

	press(s, repeat("down", 39)...)
	last := s.View(groupsW, height)
	assertFits(t, last, height)
	assertContains(t, last, "run-40")
	assertNotContains(t, last, "run-01")
}

func TestGroupsScreen_TheCursorStaysInRangeWhenTheGroupsShrink(t *testing.T) {
	s := newGroupsPage(manyGroups(5), groupsW, tallH)
	press(s, repeat("down", 4)...)

	s.SetGroups(manyGroups(2))
	press(s, screens.KeyAddToGroup)

	assertRequest(t, s, screens.GroupRequest{Action: screens.GroupAddSelected, Group: "group-02"})
}

func TestGroupsScreen_TheMemberCursorStaysInRangeWhenMembersShrink(t *testing.T) {
	s := newGroupsPage([]domain.RunGroup{{Name: "big", RunIDs: numberedRunIDs(5)}}, groupsW, tallH)
	press(s, "enter")
	press(s, repeat("down", 4)...)

	s.SetGroups([]domain.RunGroup{{Name: "big", RunIDs: numberedRunIDs(2)}})
	press(s, screens.KeyDelete)

	assertRequest(t, s, screens.GroupRequest{Action: screens.GroupRemoveRun, Group: "big", RunID: "run-02"})
}

func TestGroupsScreen_NarrowTerminalsNeverExceedTheWidth(t *testing.T) {
	long := strings.Repeat("very long name ", 12)
	groups := []domain.RunGroup{{Name: long, RunIDs: []string{groupNamedRun, groupUnnamedRun}}, {Name: "KPA"}}
	for _, width := range []int{20, 40, 80} {
		t.Run(fmt.Sprint(width), func(t *testing.T) {
			colourOff(t)
			s := screens.NewGroupsScreen(groups, domain.RunNames{groupNamedRun: long}, 1, width, tallH, paletteStyles())

			assertFitsWidth(t, s.View(width, tallH), width)
			assertContains(t, stripStyling(s.View(width, tallH)), "KPA")
			press(s, screens.KeyRenameGroup)
			assertFitsWidth(t, s.View(width, tallH), width)
			press(s, "esc", screens.KeyDelete)
			assertFitsWidth(t, s.View(width, tallH), width)
			press(s, "n", "enter")
			assertFitsWidth(t, s.View(width, tallH), width)
			press(s, screens.KeyHelp)
			assertFitsWidth(t, s.View(width, tallH), width)
		})
	}
}

// The help lines follow the shared widgets, so only the list rows are checked.
func TestGroupsScreen_ListRowsAreASCIIInASCIIMode(t *testing.T) {
	asciiOn(t)
	s := newGroupsPage(threeGroups(), 80, tallH)
	press(s, screens.KeySelectRun) // the chosen mark is on the first row
	assertASCIIRows := func(needles ...string) {
		t.Helper()
		view := stripStyling(s.View(80, tallH))
		for _, needle := range needles {
			row := rowFor(t, view, needle)
			if strings.ContainsFunc(row, func(r rune) bool { return r > unicode.MaxASCII }) {
				t.Errorf("row must be ASCII: %q", row)
			}
		}
	}

	assertASCIIRows("SCL", "KPA", "Empty")
	press(s, "enter")
	assertASCIIRows(groupRunName, groupUnnamedRun)
}

func TestGroupsScreen_ShortHelpAndOverlayListItsKeys(t *testing.T) {
	colourOff(t)
	keys := []string{
		`n\s+\S*(new|create)`,
		`a\s+\S*add`,
		`r\s+\S*rename`,
		`d\s+\S*(delete|remove)`,
		`c\s+\S*compar`,
		`space\s+\S*(choose|select)`,
	}

	help := tailOf(viewLines(newGroupsPage(threeGroups(), 200, tallH).View(200, tallH)))
	for _, k := range keys {
		if !regexp.MustCompile(`(^|\s)` + k).MatchString(help) {
			t.Errorf("short help must match %q: %q", k, help)
		}
	}

	overlay := strings.ToLower(stripStyling(openOverlay(newGroupsPage(threeGroups(), groupsW, tallH), groupsW, tallH)))
	for _, k := range []string{
		`n\s.*(new|create)`, `a\s.*add`, `r\s.*rename`, `d\s.*(delete|remove)`,
		`c\s.*compar`, `space\s.*(choose|select)`, `esc\s.*`,
	} {
		if !regexp.MustCompile(`(?m)(^|\s)` + k).MatchString(overlay) {
			t.Errorf("help overlay must match %q\n%s", k, overlay)
		}
	}
}

func TestGroupsScreen_TheOpenHelpOverlayTakesEveryKey(t *testing.T) {
	colourOff(t)
	s := newGroupsPage(threeGroups(), groupsW, tallH)

	press(s, screens.KeyHelp, screens.KeyNewGroup, screens.KeyAddToGroup, screens.KeyDelete, "y", "enter", "esc")

	if got := s.Request(); got.Action != screens.GroupNone {
		t.Errorf("request = %+v, want none", got)
	}
	if s.Back() {
		t.Error("esc must only close the overlay")
	}
	press(s, screens.KeyAddToGroup)
	assertRequest(t, s, screens.GroupRequest{Action: screens.GroupAddSelected, Group: "SCL"})
}

func TestRunsList_HelpListsTheGroupsKey(t *testing.T) {
	colourOff(t)

	help := tailOf(viewLines(newRuns(200, tallH).View(200, tallH)))
	if !regexp.MustCompile(`(^|\s)g\s+\S*group`).MatchString(help) {
		t.Errorf("short help must list the groups key: %q", help)
	}

	overlay := strings.ToLower(runsOverlay(newRuns(groupsW, 40), groupsW, 40))
	if !regexp.MustCompile(`(?m)(^|\s)g\s.*group`).MatchString(overlay) {
		t.Errorf("help overlay must list the groups key\n%s", overlay)
	}
}

// assertRequest compares the pending request of the screen.
func assertRequest(t *testing.T, s *screens.GroupsScreen, want screens.GroupRequest) {
	t.Helper()
	got := s.Request()
	if got.Action != want.Action || got.Group != want.Group || got.Name != want.Name ||
		got.RunID != want.RunID || !slices.Equal(got.Groups, want.Groups) {
		t.Errorf("request = %+v, want %+v", got, want)
	}
}

// pressTimes sends a key that keyMsg has no name for.
func pressTimes(s *screens.GroupsScreen, kt tea.KeyType, times int) {
	for range times {
		s.Update(tea.KeyMsg{Type: kt})
	}
}
