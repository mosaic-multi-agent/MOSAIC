package tui

// repetition_flow_test.go drives the repetition setting from suite selection to
// the values given to the run: what the user sees for several suites, and which
// override reaches pre-flight.

import (
	"fmt"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"mosaic-agent-test/internal/authoring"
	"mosaic-agent-test/internal/preflight"
	"mosaic-agent-test/internal/tui/screens"
)

const (
	alphaSuite = "suites/alpha.suite.yaml"
	betaSuite  = "suites/beta.suite.yaml"
)

func rangeDefaults(min, max int) SuiteDefaults {
	return SuiteDefaults{Repetitions: &screens.RepetitionRange{Min: min, Max: max}}
}

func fixedDefaults(n int) SuiteDefaults { return rangeDefaults(n, n) }

// repetitionRun is a fixture with two or more suites that records what
// pre-flight receives.
type repetitionRun struct {
	opts   Options
	inputs []preflight.Input
}

func newRepetitionRun(defaults map[string]SuiteDefaults, suites ...string) *repetitionRun {
	r := &repetitionRun{}
	r.opts = newFixtureOptions(suites, newFakeSuiteRunner())
	r.opts.ResolveSuiteDefaults = testResolver(defaults)
	r.opts.Preflight = func(in preflight.Input) (preflight.Plan, authoring.Report) {
		r.inputs = append(r.inputs, in)
		return fixturePlan("suite-under-test"), authoring.Report{}
	}
	return r
}

func alphaBetaRun() *repetitionRun {
	return newRepetitionRun(map[string]SuiteDefaults{
		alphaSuite: fixedDefaults(100),
		betaSuite:  fixedDefaults(5),
	}, alphaSuite, betaSuite)
}

// toRepetitions confirms the retention screen.
func toRepetitions(t *testing.T, m Model) Model {
	t.Helper()
	m, _ = safeUpdate(t, m, keyMsg("\r"))
	if m.Screen() != ScreenRepetitions {
		t.Fatalf("Screen() = %q, want %q", m.Screen(), ScreenRepetitions)
	}
	return m
}

// advanceToRepetitions confirms the suite under the cursor and the retention.
func advanceToRepetitions(t *testing.T, m Model) Model {
	t.Helper()
	return toRepetitions(t, advanceToSettingsFlow(t, m))
}

func press(t *testing.T, m Model, msgs ...tea.Msg) Model {
	t.Helper()
	for _, msg := range msgs {
		m, _ = safeUpdate(t, m, msg)
	}
	return m
}

func typed(t *testing.T, m Model, text string) Model {
	t.Helper()
	for _, r := range text {
		m = press(t, m, keyMsg(string(r)))
	}
	return m
}

func enter(t *testing.T, m Model) Model     { return press(t, m, keyMsg("\r")) }
func escape(t *testing.T, m Model) Model    { return press(t, m, keyType(tea.KeyEsc)) }
func backspace(t *testing.T, m Model) Model { return press(t, m, keyType(tea.KeyBackspace)) }

// runFrom confirms the remaining settings from the report path screen and runs
// the queue-wide pre-flight.
func runFrom(t *testing.T, m Model) Model {
	t.Helper()
	var cmd tea.Cmd
	for i := 0; i < 10 && m.Screen() != ScreenPreflightNotice; i++ {
		m, cmd = safeUpdate(t, m, keyMsg("\r"))
	}
	if m.Screen() != ScreenPreflightNotice || cmd == nil {
		t.Fatalf("Screen() = %q, want %q with a command", m.Screen(), ScreenPreflightNotice)
	}
	m, _ = safeUpdate(t, m, runCmd(t, cmd))
	return m
}

func assertOverride(t *testing.T, got *int, want int) {
	t.Helper()
	switch {
	case want == 0 && got != nil:
		t.Errorf("override = %d, want none", *got)
	case want != 0 && got == nil:
		t.Errorf("override = none, want %d", want)
	case want != 0 && *got != want:
		t.Errorf("override = %d, want %d", *got, want)
	}
}

// assertRunOverrides checks that both selected suites were pre-flighted with
// the override, 0 meaning none.
func assertRunOverrides(t *testing.T, inputs []preflight.Input, want int) {
	t.Helper()
	if len(inputs) != 2 {
		t.Fatalf("pre-flight ran %d times, want once for each of 2 suites", len(inputs))
	}
	for _, in := range inputs {
		assertOverride(t, in.Overrides.Repetitions, want)
	}
}

func assertViewShows(t *testing.T, m Model, parts ...string) {
	t.Helper()
	view := safeView(t, m)
	flat := strings.Join(strings.Fields(view), " ")
	for _, p := range parts {
		if !strings.Contains(flat, p) {
			t.Errorf("view does not show %q:\n%s", p, view)
		}
	}
}

// ---------------------------------------------------------------------------
// From suite selection to the run
// ---------------------------------------------------------------------------

func TestRepetitionFlow_EnterShowsAndKeepsEachSuitesDefault(t *testing.T) {
	r := alphaBetaRun()
	m := toRepetitions(t, selectSuites(t, NewModel(r.opts), []int{0, 1}))

	assertViewShows(t, m, "not set", "alpha: 100", "beta: 5", "Enter: each suite keeps its own default")
	m = runFrom(t, enter(t, m))

	assertOverride(t, m.Repetitions(), 0)
	assertRunOverrides(t, r.inputs, 0)
}

func TestRepetitionFlow_TypedValueEqualToADefaultOverridesAllSuites(t *testing.T) {
	r := alphaBetaRun()
	m := toRepetitions(t, selectSuites(t, NewModel(r.opts), []int{0, 1}))

	m = typed(t, m, "100")
	assertViewShows(t, m, "Enter: 100 repetitions for all selected suites")
	m = runFrom(t, enter(t, m))

	assertOverride(t, m.Repetitions(), 100)
	assertRunOverrides(t, r.inputs, 100)
}

func TestRepetitionFlow_OverrideIsShownOnReturnAndCanBeCleared(t *testing.T) {
	r := alphaBetaRun()
	m := toRepetitions(t, selectSuites(t, NewModel(r.opts), []int{0, 1}))
	m = enter(t, typed(t, m, "7"))

	m = escape(t, m)
	assertViewShows(t, m, "Enter: 7 repetitions for all selected suites", "alpha: 100", "beta: 5")
	m = backspace(t, m)
	assertViewShows(t, m, "not set")
	m = runFrom(t, enter(t, m))

	assertOverride(t, m.Repetitions(), 0)
	assertRunOverrides(t, r.inputs, 0)
}

func TestRepetitionFlow_ValueTypedAndErasedCommitsNothing(t *testing.T) {
	r := alphaBetaRun()
	m := toRepetitions(t, selectSuites(t, NewModel(r.opts), []int{0, 1}))

	m = backspace(t, typed(t, m, "8"))
	assertViewShows(t, m, "not set")
	m = runFrom(t, enter(t, m))

	assertOverride(t, m.Repetitions(), 0)
	assertRunOverrides(t, r.inputs, 0)
}

func TestRepetitionFlow_ZeroRemovesTheOverride(t *testing.T) {
	r := alphaBetaRun()
	m := toRepetitions(t, selectSuites(t, NewModel(r.opts), []int{0, 1}))
	m = escape(t, enter(t, typed(t, m, "7")))
	assertOverride(t, m.Repetitions(), 7)

	m = runFrom(t, enter(t, typed(t, backspace(t, m), "0")))

	assertOverride(t, m.Repetitions(), 0)
	assertRunOverrides(t, r.inputs, 0)
}

func TestRepetitionFlow_EscWithoutConfirmingDropsTheEdit(t *testing.T) {
	m := toRepetitions(t, selectSuites(t, NewModel(alphaBetaRun().opts), []int{0, 1}))

	m = toRepetitions(t, escape(t, typed(t, m, "7")))

	assertViewShows(t, m, "not set", "Enter: each suite keeps its own default")
	assertOverride(t, m.Repetitions(), 0)
}

func TestRepetitionFlow_EscWithoutConfirmingKeepsTheEarlierOverride(t *testing.T) {
	m := toRepetitions(t, selectSuites(t, NewModel(alphaBetaRun().opts), []int{0, 1}))
	m = escape(t, enter(t, typed(t, m, "7")))

	m = toRepetitions(t, escape(t, typed(t, m, "1")))

	assertViewShows(t, m, "Enter: 7 repetitions for all selected suites")
	assertOverride(t, m.Repetitions(), 7)
}

func TestRepetitionFlow_OverrideIsKeptForAnotherSelection(t *testing.T) {
	m := advanceToRepetitions(t, NewModel(alphaBetaRun().opts))
	m = escape(t, enter(t, typed(t, m, "7")))
	m = escape(t, escape(t, m))
	if m.Screen() != ScreenSuiteSelect {
		t.Fatalf("Screen() = %q, want %q", m.Screen(), ScreenSuiteSelect)
	}

	m = press(t, m, keyType(tea.KeyDown))
	m = toRepetitions(t, enter(t, m))

	assertViewShows(t, m, "Enter: 7 repetitions for all selected suites", "beta: 5")
	assertOverride(t, m.Repetitions(), 7)
}

func TestRepetitionFlow_OverrideReachesEverySuiteOfTheSavedQueue(t *testing.T) {
	sessions := &MockSessions{}
	q := newTestSavedQueue(t, sessions)
	q.model = toRepetitions(t, q.model)
	q.model = escape(t, enter(t, typed(t, q.model, "9")))
	q.model = escape(t, q.model)

	q.run(t)

	assertRunOverrides(t, sessions.inputs, 9)
}

// ---------------------------------------------------------------------------
// What the screen says about each suite
// ---------------------------------------------------------------------------

func TestRepetitionFlow_SuiteDescriptions(t *testing.T) {
	cases := []struct {
		name     string
		defaults SuiteDefaults
		want     string
	}{
		{"varying counts", rangeDefaults(3, 5), "alpha: 3-5 (varies by test)"},
		{"counts not determined", SuiteDefaults{}, "alpha: not known"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r := newRepetitionRun(map[string]SuiteDefaults{alphaSuite: c.defaults}, alphaSuite)

			m := advanceToRepetitions(t, NewModel(r.opts))

			assertViewShows(t, m, c.want)
		})
	}
}

func TestRepetitionFlow_WithoutResolverEverySuiteIsNotKnown(t *testing.T) {
	r := alphaBetaRun()
	r.opts.ResolveSuiteDefaults = nil

	m := toRepetitions(t, selectSuites(t, NewModel(r.opts), []int{0, 1}))

	assertViewShows(t, m, "alpha: not known", "beta: not known")
}

func TestRepetitionFlow_SuitesWithTheSameNameAreShownByPath(t *testing.T) {
	const one, two = "one/alpha.suite.yaml", "two/alpha.suite.yaml"
	r := newRepetitionRun(map[string]SuiteDefaults{one: fixedDefaults(2), two: fixedDefaults(3)}, one, two)

	m := toRepetitions(t, selectSuites(t, NewModel(r.opts), []int{0, 1}))

	assertViewShows(t, m, one+": 2", two+": 3")
}

func TestRepetitionFlow_UnreadableLaterSuiteKeepsUserOnSelection(t *testing.T) {
	r := newRepetitionRun(map[string]SuiteDefaults{alphaSuite: fixedDefaults(1)}, alphaSuite, betaSuite)

	m := selectAndConfirm(t, NewModel(r.opts))

	if m.Screen() != ScreenSuiteSelect {
		t.Fatalf("Screen() = %q, want %q", m.Screen(), ScreenSuiteSelect)
	}
	if !m.statusError || !strings.HasPrefix(m.statusMsg, "cannot load suite defaults") {
		t.Errorf("status = %q (error %v), want an error beginning %q", m.statusMsg, m.statusError, "cannot load suite defaults")
	}
	if !strings.Contains(m.statusMsg, "beta") {
		t.Errorf("status = %q, want it to name the suite", m.statusMsg)
	}
}

// selectAndConfirm toggles the first two suites and presses Enter.
func selectAndConfirm(t *testing.T, m Model) Model {
	t.Helper()
	m = advanceToRunFlow(t, m)
	return enter(t, press(t, m, keyMsg(" "), keyType(tea.KeyDown), keyMsg(" ")))
}

// ---------------------------------------------------------------------------
// Terminal size
// ---------------------------------------------------------------------------

func manySuiteRun(n int) (*repetitionRun, []int) {
	defaults := map[string]SuiteDefaults{}
	var suites []string
	var indices []int
	for i := 0; i < n; i++ {
		path := fmt.Sprintf("suites/s%02d.suite.yaml", i)
		defaults[path] = fixedDefaults(1)
		suites = append(suites, path)
		indices = append(indices, i)
	}
	return newRepetitionRun(defaults, suites...), indices
}

func assertFitsTerminal(t *testing.T, m Model, width, height int) {
	t.Helper()
	view := safeView(t, m)
	lines := strings.Split(view, "\n")
	if len(lines) > height {
		t.Errorf("view is %d lines high, want <= %d:\n%s", len(lines), height, view)
	}
	for _, line := range lines {
		if len([]rune(line)) > width {
			t.Errorf("line is wider than %d: %q", width, line)
		}
	}
	assertViewShows(t, m, "Repetitions", "not set", "s00: 1")
}

func TestRepetitionFlow_ScreenHasTheCurrentTerminalSize(t *testing.T) {
	const width, height = 50, 14
	size := tea.WindowSizeMsg{Width: width, Height: height}
	resizes := map[string]func(*testing.T, Model, []int) Model{
		"resized on suite selection": func(t *testing.T, m Model, all []int) Model {
			return toRepetitions(t, selectSuites(t, press(t, m, size), all))
		},
		"resized on the screen before": func(t *testing.T, m Model, all []int) Model {
			return toRepetitions(t, press(t, selectSuites(t, m, all), size))
		},
		"resized on the screen after": func(t *testing.T, m Model, all []int) Model {
			m = enter(t, toRepetitions(t, selectSuites(t, m, all)))
			return escape(t, press(t, m, size))
		},
		"resized on the screen itself": func(t *testing.T, m Model, all []int) Model {
			return press(t, toRepetitions(t, selectSuites(t, m, all)), size)
		},
	}
	for name, reach := range resizes {
		t.Run(name, func(t *testing.T) {
			r, all := manySuiteRun(20)

			m := reach(t, NewModel(r.opts), all)

			assertFitsTerminal(t, m, width, height)
		})
	}
}
