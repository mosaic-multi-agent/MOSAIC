package screens_test

// Layout and navigation of the reason-code page: columns at the required widths,
// long and many codes, short terminals, opening, going back and help.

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

const (
	gcsLongSetup    = "tests.integration_environment_setup_failure"
	gcsLongTeardown = "tests.integration_environment_teardown_failure"
)

// gcsReasonWide is one type over the named groups; group i (from 1) has 100
// returns of known codes of which 10+i carried each code.
func gcsReasonWide(names []string, codes ...string) domain.GroupComparison {
	var shares []int
	var counts []*domain.ReasonReturns
	for i := range names {
		shares = append(shares, 11+i)
		counts = append(counts, gcsCounts(100, 0, 0, 0))
	}
	blocked := gcsStatuses(gcsWith("BLOCKED", shares...))
	var children []domain.ComparedReason
	for _, c := range codes {
		children = append(children, gcsReason(c, shares, blocked))
	}
	tests := gcsReason("tests", shares, blocked, children...)
	return gcsComparison(names, gcsReasonType("coder", []domain.ComparedReason{tests}, counts...))
}

func gcsReasonsPage() gcsPage {
	return gcsPage{"reasons", func(cmp domain.GroupComparison, w, h int) *screens.GroupCompareScreen {
		return gcsOpenReasons(cmp, 0, w, h)
	}, "tests"}
}

func gcsManyCodes(n int) []string {
	var out []string
	for i := range n {
		out = append(out, fmt.Sprintf("tests.cause-%c%c", 'a'+i/26, 'a'+i%26))
	}
	return out
}

func TestGroupCompareReasons_FourGroupsAreVisibleTogetherAt100Columns(t *testing.T) {
	colourOff(t)
	page := gcsReasonsPage()
	view := gcsView(page.open(gcsReasonWide(gcsNames[:4], "tests.false_green"), 100, gcsHigh), 100, gcsHigh)

	assertContains(t, view, gcsNames[:4]...)
	assertContains(t, view, "false_green")
	if got := page.shownShares(t, view); !slices.Equal(got, gcsShares(4)) {
		t.Errorf("shares = %v, want %v\n%s", got, gcsShares(4), view)
	}
	assertFitsWidth(t, view, 100)
}

func TestGroupCompareReasons_EveryGroupCanBeReachedAndIdentified(t *testing.T) {
	colourOff(t)
	page := gcsReasonsPage()
	for _, c := range []struct{ groups, width int }{{4, 80}, {6, 80}, {6, 100}} {
		t.Run(fmt.Sprintf("%d groups at %d", c.groups, c.width), func(t *testing.T) {
			s := page.open(gcsReasonWide(gcsNames[:c.groups]), c.width, gcsHigh)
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

// gcsLabelText is the label column of all lines joined, so a code wrapped over
// lines reads as one.
func gcsLabelText(view string) string {
	const labelWidth = 23
	var b strings.Builder
	for _, line := range viewLines(view) {
		r := []rune(line)
		b.WriteString(strings.TrimSpace(string(r[:min(len(r), labelWidth)])))
	}
	return b.String()
}

func TestGroupCompareReasons_LongCodesStayReadableAndKeepTheFigures(t *testing.T) {
	colourOff(t)
	for _, width := range []int{80, 100} {
		t.Run(fmt.Sprint(width), func(t *testing.T) {
			cmp := gcsReasonWide(gcsNames[:4], gcsLongSetup, gcsLongTeardown)
			view := gcsView(gcsOpenReasons(cmp, 0, width, gcsHigh), width, gcsHigh)

			assertFitsWidth(t, view, width)
			label := gcsLabelText(view)
			for _, tail := range []string{"setup_failure", "teardown_failure"} {
				if !strings.Contains(label, tail) {
					t.Errorf("the code ending in %q cannot be told apart\n%s", tail, view)
				}
			}
			lines := 0
			for _, line := range viewLines(view) {
				if gcsSubsequence(gcsValues(line), []string{"11%", "12%", "13%"}) {
					lines++
				}
			}
			if lines < 6 { // each of three levels and its one status
				t.Errorf("%d lines hold the shares of the shown groups, want 6\n%s", lines, view)
			}
		})
	}
}

func TestGroupCompareReasons_ManyCodesScrollWithinAShortTerminal(t *testing.T) {
	colourOff(t)
	const width, height = 100, 14
	codes := gcsManyCodes(40)
	first, last := strings.TrimPrefix(codes[0], "tests."), strings.TrimPrefix(codes[39], "tests.")
	s := gcsOpenReasons(gcsReasonWide(gcsNames[:4], codes...), 0, width, height)

	top := gcsView(s, width, height)
	assertContains(t, top, first)
	assertNotContains(t, top, last)

	var all strings.Builder
	for range 200 {
		view := gcsView(s, width, height)
		assertFits(t, view, height)
		assertFitsWidth(t, view, width)
		assertContains(t, view, gcsNames[:4]...)
		all.WriteString(view + "\n")
		press(s, "down")
	}
	assertContains(t, all.String(), last)
	assertNotContains(t, gcsView(s, width, height), first)

	press(s, repeat("up", 200)...)
	assertContains(t, gcsView(s, width, height), first)
}

func TestGroupCompareReasons_PageContentIsASCIIInASCIIMode(t *testing.T) {
	asciiOn(t)
	code := gcsReason("tests", []int{5, 0, 0}, gcsStatuses(gcsWith("BLOCKED", 5, 0, 0)))
	cmp := gcsComparison([]string{"Alpha", "Bravo", "Cedar"}, gcsReasonType("coder",
		[]domain.ComparedReason{code}, gcsCounts(10, 5, 0, 0), nil, gcsCounts(0, 0, 0, 0)))

	view := gcsView(gcsOpenReasons(cmp, 0, 100, gcsHigh), 100, gcsHigh)

	for _, needle := range []string{"Alpha", "tests", "BLOCKED", "missing"} {
		row := rowFor(t, view, needle)
		if strings.ContainsFunc(row, func(r rune) bool { return r > unicode.MaxASCII }) {
			t.Errorf("line must be ASCII: %q", row)
		}
	}
}

// gcsTwoTypes are two types with one code each.
func gcsTwoTypes() domain.GroupComparison {
	one := func(name, code string) domain.ComparedAgentType {
		r := gcsReason(code, []int{1, 1}, gcsStatuses(gcsWith("BLOCKED", 1, 1)))
		return gcsReasonType(name, []domain.ComparedReason{r}, gcsCounts(2, 1, 0, 0), gcsCounts(2, 1, 0, 0))
	}
	return gcsComparison([]string{"Alpha", "Bravo"}, one("coder", "tests"), one("planner", "plan"))
}

const gcsDetailSection = "Returned statuses"

func TestGroupCompareReasons_OpensFromTheDetailAndGoesBackStepByStep(t *testing.T) {
	colourOff(t)
	for _, back := range []string{"esc", "q", screens.KeyToggleView} {
		t.Run(back, func(t *testing.T) {
			s := gcsOpenReasons(gcsTwoTypes(), 0, wideW, gcsHigh)
			page := gcsView(s, wideW, gcsHigh)
			assertContains(t, page, "coder", "tests")
			assertNotContains(t, page, gcsDetailSection)

			press(s, back)

			assertContains(t, gcsView(s, wideW, gcsHigh), gcsDetailSection)
			if s.Back() {
				t.Error("leaving the reason codes must stay in the comparison")
			}
		})
	}
}

func TestGroupCompareReasons_ShowTheOpenedTypeAndKeepTheOverviewRow(t *testing.T) {
	colourOff(t)
	s := gcsOpenReasons(gcsTwoTypes(), 1, wideW, gcsHigh)
	page := gcsView(s, wideW, gcsHigh)
	assertContains(t, page, "planner")
	gcsCodeLine(t, page, "plan")
	assertNotContains(t, page, "coder", "tests")

	press(s, "esc", "esc")
	if s.Back() {
		t.Fatal("two steps back must reach the overview, not leave the comparison")
	}
	press(s, "enter", screens.KeyToggleView)

	gcsCodeLine(t, gcsView(s, wideW, gcsHigh), "plan")
}

func TestGroupCompareReasons_EscLeavesTheComparisonOnlyFromTheOverview(t *testing.T) {
	colourOff(t)
	s := gcsOpenReasons(gcsTwoTypes(), 0, wideW, gcsHigh)
	gcsCodeLine(t, gcsView(s, wideW, gcsHigh), "tests")

	press(s, "esc", "esc")
	if s.Back() {
		t.Fatal("the overview must still be showing")
	}
	press(s, "esc")

	if !s.Back() {
		t.Error("esc on the overview must go back")
	}
}

func TestGroupCompareReasons_TheOverviewDoesNotOpenThem(t *testing.T) {
	colourOff(t)
	s := gcsScreen(gcsTwoTypes(), wideW, gcsHigh)
	overview := gcsView(s, wideW, gcsHigh)

	press(s, screens.KeyToggleView)

	if after := gcsView(s, wideW, gcsHigh); after != overview {
		t.Errorf("the toggle key must do nothing on the overview\n%s", after)
	}
}

func TestGroupCompareReasons_KeyHintsAndHelpNameTheKeys(t *testing.T) {
	colourOff(t)
	toggleHint := regexp.MustCompile(`(^|\s)` + screens.KeyToggleView + `\s+\S`)
	toggleEntry := regexp.MustCompile(`(?mi)^\s+` + screens.KeyToggleView + `\s+.*(reason|code)`)
	cases := map[string]*screens.GroupCompareScreen{
		"detail":  gcsOpen(gcsTwoTypes(), 0, 160, gcsHigh),
		"reasons": gcsOpenReasons(gcsTwoTypes(), 0, 160, gcsHigh),
	}
	for name, s := range cases {
		t.Run(name, func(t *testing.T) {
			hints := tailOf(viewLines(gcsView(s, 160, gcsHigh)))
			assertContains(t, hints, "esc", "?")
			if !toggleHint.MatchString(hints) {
				t.Errorf("key hints must list %q: %q", screens.KeyToggleView, hints)
			}

			press(s, screens.KeyHelp)
			overlay := gcsView(s, 160, gcsHigh)
			if !toggleEntry.MatchString(overlay) {
				t.Errorf("help must say what %q does with the reason codes\n%s", screens.KeyToggleView, overlay)
			}
		})
	}
}

func TestGroupCompareReasons_TheOpenHelpOverlayTakesEveryKey(t *testing.T) {
	colourOff(t)
	s := gcsOpenReasons(gcsTwoTypes(), 0, wideW, gcsHigh)
	page := gcsView(s, wideW, gcsHigh)
	gcsCodeLine(t, page, "tests")

	press(s, screens.KeyHelp, screens.KeyToggleView, "esc")

	if after := gcsView(s, wideW, gcsHigh); after != page {
		t.Errorf("closing the help must show the reason codes again\n%s", after)
	}
}
