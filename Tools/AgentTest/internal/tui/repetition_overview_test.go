package tui

// repetition_overview_test.go verifies that the Repetitions entry of the
// settings overview shows either the override or the defaults of all suites
// the selection covers.

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
)

func assertRepetitionsEntry(t *testing.T, m Model, want string) {
	t.Helper()
	for _, e := range m.SettingsEntries() {
		if e.Kind == SettingRepetitions {
			if e.Display != want {
				t.Errorf("Repetitions entry = %q, want %q", e.Display, want)
			}
			return
		}
	}
	t.Errorf("SettingsEntries() has no %q entry", SettingRepetitions)
}

func TestRepetitionOverview_CoversTheSuiteUnderTheCursor(t *testing.T) {
	m := advanceToRunFlow(t, NewModel(alphaBetaRun().opts))
	assertRepetitionsEntry(t, m, "alpha: 100 (suite defaults)")

	m = press(t, m, keyType(tea.KeyDown))

	assertRepetitionsEntry(t, m, "beta: 5 (suite defaults)")
}

func TestRepetitionOverview_CoversAllToggledSuites(t *testing.T) {
	m := advanceToRunFlow(t, NewModel(alphaBetaRun().opts))

	m = press(t, m, keyMsg(" "), keyType(tea.KeyDown), keyMsg(" "))

	assertRepetitionsEntry(t, m, "alpha: 100, beta: 5 (suite defaults)")
}

func TestRepetitionOverview_CoversTheConfirmedSuites(t *testing.T) {
	m := selectSuites(t, NewModel(alphaBetaRun().opts), []int{0, 1})

	assertRepetitionsEntry(t, m, "alpha: 100, beta: 5 (suite defaults)")
	assertRepetitionsEntry(t, toRepetitions(t, m), "alpha: 100, beta: 5 (suite defaults)")
}

func TestRepetitionOverview_FollowsASelectionChangedAfterConfirmation(t *testing.T) {
	m := toRepetitions(t, selectSuites(t, NewModel(alphaBetaRun().opts), []int{0, 1}))
	m = escape(t, escape(t, m))
	if m.Screen() != ScreenSuiteSelect {
		t.Fatalf("Screen() = %q, want %q", m.Screen(), ScreenSuiteSelect)
	}

	// Both suites are still toggled and the cursor is on beta: drop it.
	m = press(t, m, keyMsg(" "))
	assertRepetitionsEntry(t, m, "alpha: 100 (suite defaults)")

	m = toRepetitions(t, enter(t, m))

	assertRepetitionsEntry(t, m, "alpha: 100 (suite defaults)")
	assertViewShows(t, m, "alpha: 100")
	if view := safeView(t, m); strings.Contains(view, "beta") {
		t.Errorf("view still shows the dropped suite:\n%s", view)
	}
}

func TestRepetitionOverview_ShowsTheOverrideInsteadOfTheDefaults(t *testing.T) {
	m := toRepetitions(t, selectSuites(t, NewModel(alphaBetaRun().opts), []int{0, 1}))

	m = enter(t, typed(t, m, "100"))

	assertRepetitionsEntry(t, m, "100 (override)")
}

func TestRepetitionOverview_VaryingAndFailingSuites(t *testing.T) {
	r := newRepetitionRun(map[string]SuiteDefaults{alphaSuite: rangeDefaults(3, 5)}, alphaSuite, betaSuite)
	m := advanceToRunFlow(t, NewModel(r.opts))

	m = press(t, m, keyMsg(" "), keyType(tea.KeyDown), keyMsg(" "))

	assertRepetitionsEntry(t, m, "alpha: 3-5 (varies by test), beta: not known (suite defaults)")
}

func TestRepetitionOverview_SuitesWithTheSameNameAreShownByPath(t *testing.T) {
	const one, two = "one/alpha.suite.yaml", "two/alpha.suite.yaml"
	r := newRepetitionRun(map[string]SuiteDefaults{one: fixedDefaults(2), two: fixedDefaults(3)}, one, two)
	m := advanceToRunFlow(t, NewModel(r.opts))

	m = press(t, m, keyMsg(" "), keyType(tea.KeyDown), keyMsg(" "))

	assertRepetitionsEntry(t, m, one+": 2, "+two+": 3 (suite defaults)")
}
