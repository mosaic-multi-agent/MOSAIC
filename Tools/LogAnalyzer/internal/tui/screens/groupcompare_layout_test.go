package screens_test

// Layout and movement of both comparison pages: columns at the required widths,
// long names, long lists, short terminals, ASCII mode and help.

import (
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"unicode"

	tea "github.com/charmbracelet/bubbletea"

	"mosaic-log-analyzer/internal/domain"
	"mosaic-log-analyzer/internal/tui/screens"
)

var gcsNames = []string{"Alpha", "Bravo", "Cedar", "Delta", "Echo", "Fern"}

// gcsWide is one type over the named groups; group i (from 1) has 100 returns of
// which 10+i are SUCCESS, so every group's share is different.
func gcsWide(names ...string) domain.GroupComparison {
	var groups []domain.AgentTypeInGroup
	for i := range names {
		share := 11 + i
		groups = append(groups, gcsIn(gcsSuccessBlocked, 3,
			gcsEnded(returned("SUCCESS", share), returned("BLOCKED", 100-share))))
		groups[i].Models = []domain.ModelID{"opus-alpha"}
	}
	return gcsComparison(names, gcsType("coder", gcsSuccessBlocked, groups...))
}

func gcsShares(n int) []string {
	var out []string
	for i := range n {
		out = append(out, fmt.Sprintf("%d%%", 11+i))
	}
	return out
}

// gcsPage is one of the two pages, with the line that shows each group's share.
type gcsPage struct {
	name string
	open func(cmp domain.GroupComparison, width, height int) *screens.GroupCompareScreen
	row  string
}

func gcsPages() []gcsPage {
	return []gcsPage{
		{"overview", gcsScreen, "coder"},
		{"detail", func(cmp domain.GroupComparison, w, h int) *screens.GroupCompareScreen {
			return gcsOpen(cmp, 0, w, h)
		}, "SUCCESS"},
	}
}

// shownShares are the groups' shares on the page's share line.
func (p gcsPage) shownShares(t *testing.T, view string) []string {
	t.Helper()
	_, line := gcsLabelled(t, view, p.row)
	var out []string
	for _, v := range gcsValues(line) {
		if strings.HasSuffix(v, "%") {
			out = append(out, v)
		}
	}
	return out
}

func TestGroupCompare_FourGroupsAreVisibleTogetherAt100Columns(t *testing.T) {
	colourOff(t)
	for _, page := range gcsPages() {
		t.Run(page.name, func(t *testing.T) {
			view := gcsView(page.open(gcsWide(gcsNames[:4]...), 100, gcsHigh), 100, gcsHigh)

			assertContains(t, view, gcsNames[:4]...)
			if got := page.shownShares(t, view); !slices.Equal(got, gcsShares(4)) {
				t.Errorf("shares = %v, want %v\n%s", got, gcsShares(4), view)
			}
			assertFitsWidth(t, view, 100)
		})
	}
}

var gcsRangeRE = regexp.MustCompile(`groups (\d+)-(\d+) of (\d+)`)

// assertShownColumns checks that the view's columns are identified and that a
// page without all groups says which it shows. It returns the shown shares.
func assertShownColumns(t *testing.T, page gcsPage, view string, groups int) []string {
	t.Helper()
	shown := page.shownShares(t, view)
	if len(shown) == 0 {
		t.Fatalf("no group column is shown\n%s", view)
	}
	first, _ := strconv.Atoi(strings.TrimSuffix(shown[0], "%"))
	first -= 10
	last := first + len(shown) - 1
	if !slices.Equal(shown, gcsShares(groups)[first-1:last]) {
		t.Errorf("shares %v are not neighbouring groups in order\n%s", shown, view)
	}
	for i := first; i <= last; i++ {
		assertContains(t, view, gcsNames[i-1])
	}
	stated := gcsRangeRE.FindStringSubmatch(view)
	switch {
	case len(shown) == groups:
	case stated == nil:
		t.Errorf("a page showing %d of %d groups must say which\n%s", len(shown), groups, view)
	case stated[1] != strconv.Itoa(first) || stated[2] != strconv.Itoa(last) || stated[3] != strconv.Itoa(groups):
		t.Errorf("page states %q, shows groups %d-%d of %d\n%s", stated[0], first, last, groups, view)
	}
	return shown
}

func TestGroupCompare_EveryGroupCanBeReachedAndIdentified(t *testing.T) {
	colourOff(t)
	cases := []struct{ groups, width int }{{4, 80}, {6, 80}, {6, 100}}
	for _, c := range cases {
		for _, page := range gcsPages() {
			t.Run(fmt.Sprintf("%s %d groups at %d", page.name, c.groups, c.width), func(t *testing.T) {
				s := page.open(gcsWide(gcsNames[:c.groups]...), c.width, gcsHigh)
				seen := map[string]bool{}
				step := func(kt tea.KeyType) []string {
					view := gcsView(s, c.width, gcsHigh)
					assertFitsWidth(t, view, c.width)
					shown := assertShownColumns(t, page, view, c.groups)
					if c.width >= 100 && len(shown) < 4 {
						t.Errorf("four groups must be visible at %d columns, shown %v\n%s", c.width, shown, view)
					}
					for _, v := range shown {
						seen[v] = true
					}
					gcsKey(s, kt, 1)
					return shown
				}
				for range c.groups {
					step(tea.KeyRight)
				}
				if len(seen) != c.groups {
					t.Errorf("reached %d of %d groups moving right", len(seen), c.groups)
				}
				for range c.groups {
					step(tea.KeyLeft)
				}
				if first := step(tea.KeyLeft); first[0] != "11%" {
					t.Errorf("moving left must reach the first group again, shown %v", first)
				}
			})
		}
	}
}

func gcsLongNames() []string {
	var out []string
	for _, n := range gcsNames[:4] {
		out = append(out, n+" long group name of a whole series")
	}
	return out
}

func TestGroupCompare_LongNamesAreShortenedAndListedInFullInTheHelp(t *testing.T) {
	colourOff(t)
	for _, page := range gcsPages() {
		t.Run(page.name, func(t *testing.T) {
			s := page.open(gcsWide(gcsLongNames()...), 100, gcsHigh)

			view := gcsView(s, 100, gcsHigh)
			assertFitsWidth(t, view, 100)
			for i, name := range gcsNames[:4] {
				heading := regexp.MustCompile(fmt.Sprintf(`\b%d\b[^A-Za-z0-9]{0,3}%s`, i+1, name))
				if !heading.MatchString(view) {
					t.Errorf("column %d must be headed by its number and name\n%s", i+1, view)
				}
			}
			if got := page.shownShares(t, view); !slices.Equal(got, gcsShares(4)) {
				t.Errorf("shares = %v, want %v\n%s", got, gcsShares(4), view)
			}

			press(s, screens.KeyHelp)
			overlay := gcsView(s, 100, gcsHigh)
			assertContains(t, overlay, gcsLongNames()...)
		})
	}
}

func TestGroupCompare_ManyAgentTypesScrollWithinAShortTerminal(t *testing.T) {
	colourOff(t)
	const width, height = 80, 14
	s := gcsScreen(gcsManyTypes(40), width, height)
	first := gcsView(s, width, height)
	assertContains(t, first, gcsTypeName(0))
	assertNotContains(t, first, gcsTypeName(39))

	press(s, repeat("down", 45)...)

	view := gcsView(s, width, height)
	assertContains(t, view, gcsTypeName(39), "Alpha", "Bravo")
	assertFits(t, view, height)
	assertFitsWidth(t, view, width)
}

func TestGroupCompare_ALongDetailPageScrollsAndKeepsTheColumnHeadings(t *testing.T) {
	colourOff(t)
	const width, height = 100, 14
	s := gcsOpen(gcsWide(gcsNames[:4]...), 0, width, height)

	var all strings.Builder
	for range gcsHigh {
		view := gcsView(s, width, height)
		assertFits(t, view, height)
		assertFitsWidth(t, view, width)
		assertContains(t, view, gcsNames[:4]...)
		all.WriteString(view + "\n")
		press(s, "down")
	}

	assertContains(t, all.String(), "SUCCESS", "BLOCKED", screens.NoStatusLabel, "opus-alpha", "estimate")
}

func TestGroupCompare_PageContentIsASCIIInASCIIMode(t *testing.T) {
	asciiOn(t)
	cmp := gcsWide(gcsLongNames()...)
	cmp.Types[0].Groups[1] = domain.AgentTypeInGroup{}
	cmp.Types[0].Groups[2] = gcsIn(gcsSuccessBlocked, 1, gcsOutcomes{noStatus: 3})

	for _, page := range gcsPages() {
		t.Run(page.name, func(t *testing.T) {
			view := gcsView(page.open(cmp, 100, gcsHigh), 100, gcsHigh)

			// The heading and the rows; the chrome follows the shared widgets.
			for _, needle := range []string{"Alpha", page.row, "missing"} {
				row := rowFor(t, view, needle)
				if strings.ContainsFunc(row, func(r rune) bool { return r > unicode.MaxASCII }) {
					t.Errorf("line must be ASCII: %q", row)
				}
			}
		})
	}
}

func TestGroupCompare_ShortHelpAndOverlayListTheKeys(t *testing.T) {
	colourOff(t)
	for _, page := range gcsPages() {
		t.Run(page.name, func(t *testing.T) {
			s := page.open(gcsWide(gcsNames...), 160, gcsHigh)

			help := tailOf(viewLines(gcsView(s, 160, gcsHigh)))
			assertContains(t, help, "esc", "?")
			if !regexp.MustCompile(`←|→|left|right`).MatchString(help) {
				t.Errorf("short help must list moving between groups: %q", help)
			}
			if page.name == "overview" {
				assertContains(t, help, "enter")
			}

			press(s, screens.KeyHelp)
			overlay := strings.ToLower(gcsView(s, 160, gcsHigh))
			assertContains(t, overlay, "esc", "group")
			if !regexp.MustCompile(`←|→|left|right`).MatchString(overlay) {
				t.Errorf("help overlay must list moving between groups\n%s", overlay)
			}
		})
	}
}

func TestGroupCompare_TheOpenHelpOverlayTakesEveryKey(t *testing.T) {
	colourOff(t)
	s := gcsScreen(gcsOverviewCase(), wideW, gcsHigh)
	overview := gcsView(s, wideW, gcsHigh)

	press(s, screens.KeyHelp)
	overlay := gcsView(s, wideW, gcsHigh)
	if overlay == overview {
		t.Fatalf("the help overlay must be shown\n%s", overlay)
	}
	press(s, "enter")
	if after := gcsView(s, wideW, gcsHigh); after != overlay {
		t.Errorf("enter must not act behind the overlay\n%s", after)
	}
	press(s, "esc")

	if s.Back() {
		t.Error("esc must only close the overlay")
	}
	assertContains(t, gcsView(s, wideW, gcsHigh), "coder", "planner", "reviewer")
}
