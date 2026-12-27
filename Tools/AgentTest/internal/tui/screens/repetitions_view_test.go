package screens_test

// repetitions_view_test.go verifies what the RepetitionsScreen shows: the
// user's input apart from the suite defaults, what Enter does, and that
// nothing is cut off on a small terminal.

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"mosaic-agent-test/internal/tui/screens"
)

const (
	keepDefaultsText = "Enter: each suite keeps its own default"
	suiteHeading     = "Suite defaults"
)

func overrideText(n int) string {
	return fmt.Sprintf("Enter: %d repetitions for all selected suites", n)
}

func suiteRuns(name string, min, max int) screens.SuiteRepetitions {
	return screens.SuiteRepetitions{Suite: name, Range: &screens.RepetitionRange{Min: min, Max: max}}
}

func twoSuites() []screens.SuiteRepetitions {
	return []screens.SuiteRepetitions{suiteRuns("alpha", 100, 100), suiteRuns("beta", 5, 5)}
}

// manySuites returns n suites with names free of digits.
func manySuites(n int) []screens.SuiteRepetitions {
	var suites []screens.SuiteRepetitions
	for i := 0; i < n; i++ {
		suites = append(suites, suiteRuns(manyName(i), 1, 1))
	}
	return suites
}

func manyName(i int) string {
	return "suite-" + string(rune('a'+i/26)) + string(rune('a'+i%26))
}

func shownSuites(view string, n int) int {
	count := 0
	for i := 0; i < n; i++ {
		if strings.Contains(view, manyName(i)+":") {
			count++
		}
	}
	return count
}

// hiddenLineNames reports whether a line of view holds both word and number.
func hiddenLineNames(view, word string, number int) bool {
	for _, line := range strings.Split(strings.ToLower(view), "\n") {
		if strings.Contains(line, word) && slices.Contains(strings.FieldsFunc(line, func(r rune) bool {
			return r < '0' || r > '9'
		}), strconv.Itoa(number)) {
			return true
		}
	}
	return false
}

func assertContains(t *testing.T, view string, parts ...string) {
	t.Helper()
	flat := collapseWhitespace(view)
	for _, p := range parts {
		if !strings.Contains(flat, p) {
			t.Errorf("view does not show %q:\n%s", p, view)
		}
	}
}

func assertLacks(t *testing.T, view string, parts ...string) {
	t.Helper()
	flat := collapseWhitespace(view)
	for _, p := range parts {
		if strings.Contains(flat, p) {
			t.Errorf("view must not show %q:\n%s", p, view)
		}
	}
}

// ---------------------------------------------------------------------------
// Texts
// ---------------------------------------------------------------------------

func TestRepetitionRange_String(t *testing.T) {
	cases := []struct {
		r    screens.RepetitionRange
		want string
	}{
		{screens.RepetitionRange{Min: 5, Max: 5}, "5"},
		{screens.RepetitionRange{Min: 3, Max: 5}, "3-5 (varies by test)"},
	}
	for _, c := range cases {
		if got := c.r.String(); got != c.want {
			t.Errorf("%#v.String() = %q, want %q", c.r, got, c.want)
		}
	}
}

func TestSuiteRepetitions_String(t *testing.T) {
	cases := []struct {
		s    screens.SuiteRepetitions
		want string
	}{
		{suiteRuns("alpha", 5, 5), "alpha: 5"},
		{suiteRuns("beta", 3, 5), "beta: 3-5 (varies by test)"},
		{screens.SuiteRepetitions{Suite: "gamma"}, "gamma: not known"},
	}
	for _, c := range cases {
		if got := c.s.String(); got != c.want {
			t.Errorf("String() = %q, want %q", got, c.want)
		}
	}
}

// ---------------------------------------------------------------------------
// Input and defaults
// ---------------------------------------------------------------------------

func TestRepetitionsView_NothingEnteredShowsUnsetInputAndAllDefaults(t *testing.T) {
	s := screens.NewRepetitionsScreen(nil, twoSuites(), 80, 0, plainStyles())

	view := s.View()

	assertContains(t, view, "not set", suiteHeading, "alpha: 100", "beta: 5", keepDefaultsText)
	flat := collapseWhitespace(view)
	heading, alpha, beta := strings.Index(flat, suiteHeading), strings.Index(flat, "alpha:"), strings.Index(flat, "beta:")
	if !(heading < alpha && alpha < beta) {
		t.Errorf("want the heading, then the suites in the given order:\n%s", view)
	}
}

func TestRepetitionsView_UnknownSuiteShowsNoNumber(t *testing.T) {
	suites := []screens.SuiteRepetitions{{Suite: "gamma"}}
	s := screens.NewRepetitionsScreen(nil, suites, 80, 0, plainStyles())

	assertContains(t, s.View(), "gamma: not known")
}

func TestRepetitionsView_OverrideIsShownAsInputBesideTheDefaults(t *testing.T) {
	override := 7
	s := screens.NewRepetitionsScreen(&override, twoSuites(), 80, 0, plainStyles())

	view := s.View()

	assertContains(t, view, overrideText(7), "alpha: 100", "beta: 5")
	assertLacks(t, view, "not set", keepDefaultsText)
	if !hasInputLine(view, "7") {
		t.Errorf("view does not show 7 in the input, apart from the Enter text:\n%s", view)
	}
}

// hasInputLine reports whether a line other than the Enter text holds value.
func hasInputLine(view, value string) bool {
	for _, line := range strings.Split(view, "\n") {
		if strings.Contains(line, value) && !strings.Contains(line, "Enter:") {
			return true
		}
	}
	return false
}

func TestRepetitionsView_EffectOfEnterFollowsTheInput(t *testing.T) {
	cases := []struct {
		name string
		keys []tea.Msg
		want string
	}{
		{"a value", digits("100"), overrideText(100)},
		{"zero", digits("0"), keepDefaultsText},
		{"typed then erased", []tea.Msg{digitKey('8'), backspaceKey()}, keepDefaultsText},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s := screens.NewRepetitionsScreen(nil, twoSuites(), 80, 0, plainStyles())

			pressKeys(s, c.keys...)

			assertContains(t, s.View(), c.want, "alpha: 100", "beta: 5")
		})
	}
}

func TestRepetitionsView_ClearedOverrideReadsAsUnset(t *testing.T) {
	override := 7
	s := screens.NewRepetitionsScreen(&override, twoSuites(), 80, 0, plainStyles())

	s.Update(backspaceKey())

	assertContains(t, s.View(), "not set", keepDefaultsText)
}

func TestRepetitionsView_UnconfirmedEditIsGoneAfterReset(t *testing.T) {
	s := screens.NewRepetitionsScreen(nil, twoSuites(), 80, 0, plainStyles())
	pressKeys(s, digitKey('9'), escKey())

	s.Reset()

	assertContains(t, s.View(), "not set", keepDefaultsText)
}

// ---------------------------------------------------------------------------
// Size
// ---------------------------------------------------------------------------

func TestRepetitionsView_LongLinesWrapWithoutLoss(t *testing.T) {
	const width = 30
	long := "a-suite-name-that-is-far-wider-than-the-terminal-is"
	s := screens.NewRepetitionsScreen(nil, []screens.SuiteRepetitions{suiteRuns(long, 3, 5)}, width, 0, plainStyles())

	view := s.View()

	assertLinesWithin(t, view, width)
	squeezed := strings.Join(strings.Fields(view), "")
	for _, want := range []string{long + ":3-5(variesbytest)", "Enter:eachsuitekeepsitsowndefault"} {
		if !strings.Contains(squeezed, want) {
			t.Errorf("view lost %q:\n%s", want, view)
		}
	}
}

func TestRepetitionsView_UnlimitedHeightShowsEverySuite(t *testing.T) {
	const n = 30
	s := screens.NewRepetitionsScreen(nil, manySuites(n), 80, 0, plainStyles())

	if got := shownSuites(s.View(), n); got != n {
		t.Errorf("view shows %d suites, want %d", got, n)
	}
}

func TestRepetitionsView_ListThatFitsReportsNoHiddenSuites(t *testing.T) {
	s := screens.NewRepetitionsScreen(nil, twoSuites(), 80, 40, plainStyles())

	view := s.View()

	for hidden := 0; hidden <= 2; hidden++ {
		if hiddenLineNames(view, "above", hidden) || hiddenLineNames(view, "below", hidden) {
			t.Errorf("view reports hidden suites although all fit:\n%s", view)
		}
	}
}

// assertFitsHeight checks the parts that stay visible whatever is scrolled.
func assertFitsHeight(t *testing.T, view string, height int) {
	t.Helper()
	if got := len(strings.Split(view, "\n")); got > height {
		t.Errorf("view is %d lines high, want <= %d:\n%s", got, height, view)
	}
	assertContains(t, view, "Repetitions", "not set", keepDefaultsText)
}

func TestRepetitionsView_ListThatDoesNotFitSaysHowManyAreHidden(t *testing.T) {
	const n, height = 30, 14
	s := screens.NewRepetitionsScreen(nil, manySuites(n), 80, height, plainStyles())

	view := s.View()

	assertFitsHeight(t, view, height)
	shown := shownSuites(view, n)
	if shown < 1 || shown >= n {
		t.Fatalf("view shows %d of %d suites, want some hidden:\n%s", shown, n, view)
	}
	if !hiddenLineNames(view, "below", n-shown) {
		t.Errorf("view does not say that %d suites are hidden below:\n%s", n-shown, view)
	}
}

func TestRepetitionsView_DownAndUpScrollTheList(t *testing.T) {
	const n, height = 30, 14
	s := screens.NewRepetitionsScreen(nil, manySuites(n), 80, height, plainStyles())
	s.View()

	s.Update(tea.KeyMsg{Type: tea.KeyDown})
	down := s.View()
	s.Update(tea.KeyMsg{Type: tea.KeyUp})
	up := s.View()

	assertFitsHeight(t, down, height)
	assertLacks(t, down, manyName(0)+":")
	if !hiddenLineNames(down, "above", 1) {
		t.Errorf("view does not say that 1 suite is hidden above:\n%s", down)
	}
	assertContains(t, up, manyName(0)+":")
	if s.Done() || s.Back() {
		t.Error("scrolling must neither confirm nor go back")
	}
}

func TestRepetitionsView_PageKeysReachBothEnds(t *testing.T) {
	const n, height = 30, 14
	s := screens.NewRepetitionsScreen(nil, manySuites(n), 80, height, plainStyles())
	s.View()

	for i := 0; i < n; i++ {
		s.Update(tea.KeyMsg{Type: tea.KeyPgDown})
	}
	bottom := s.View()
	for i := 0; i < n; i++ {
		s.Update(tea.KeyMsg{Type: tea.KeyPgUp})
	}
	top := s.View()

	assertFitsHeight(t, bottom, height)
	assertContains(t, bottom, manyName(n-1)+":")
	if !hiddenLineNames(bottom, "above", n-shownSuites(bottom, n)) {
		t.Errorf("view does not say how many suites are hidden above:\n%s", bottom)
	}
	assertContains(t, top, manyName(0)+":")
}

func TestRepetitionsView_ResizeAppliesTheNewHeight(t *testing.T) {
	const n = 30
	s := screens.NewRepetitionsScreen(nil, manySuites(n), 80, 0, plainStyles())

	s.Resize(80, 14)

	assertFitsHeight(t, s.View(), 14)
	s.Resize(80, 0)
	if got := shownSuites(s.View(), n); got != n {
		t.Errorf("view shows %d suites with unlimited height, want %d", got, n)
	}
}

func TestRepetitionsView_InputWiderThanTheScreenStaysWithinWidth(t *testing.T) {
	const value = "111112222233333444445555566666777778888899999"
	s := screens.NewRepetitionsScreen(nil, nil, 30, 0, plainStyles())

	pressKeys(s, digits(value)...)

	view := s.View()
	assertLinesWithin(t, view, 30)
	assertContains(t, view, value[len(value)-5:])
}
