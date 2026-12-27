package tui

// settings_initial_value_test.go verifies that the RepetitionsScreen starts
// unset beside the suite's default, that initSettingScreens initializes the
// MaxConcurrentRunsScreen with the documented package default rather than a hard-coded zero
// when no user override is set, and that the process-reports flow initializes
// the StoreInputScreen with the current working directory rather than an empty
// string.
//
// These tests cover the call-site bugs targeted by I2.1 and I2.3. The screen-
// level contract tests in the screens/ package confirm that the screens handle
// non-zero initial values correctly, but they do not verify that the TUI passes
// those values to the constructors. These tests exercise that call site.

import (
	"fmt"
	"strings"
	"testing"

	"mosaic-agent-test/internal/suite"
)

// ---------------------------------------------------------------------------
// RepetitionsScreen initial state
// ---------------------------------------------------------------------------

// TestInitSettingScreens_RepetitionsScreen_ShowsSuiteDefaultApartFromInput
// verifies that without an override the input is unset and the suite's default
// is listed as a default.
func TestInitSettingScreens_RepetitionsScreen_ShowsSuiteDefaultApartFromInput(t *testing.T) {
	o := newFixtureOptions([]string{"suite-a.yaml"}, newFakeSuiteRunner())
	o.ResolveSuiteDefaults = func(string) (SuiteDefaults, error) {
		return fixedDefaults(5), nil
	}
	m := NewModel(o)

	m = advanceToRepetitions(t, m)

	assertViewShows(t, m, "not set", "Suite defaults", "suite-a.yaml: 5")
}

// TestInitSettingScreens_RepetitionsScreen_EnterWithoutTyping_KeepsNilOverride
// verifies that Enter without typing commits no override, so the suite applies
// its own default.
func TestInitSettingScreens_RepetitionsScreen_EnterWithoutTyping_KeepsNilOverride(t *testing.T) {
	o := newFixtureOptions([]string{"suite-a.yaml"}, newFakeSuiteRunner())
	o.ResolveSuiteDefaults = func(string) (SuiteDefaults, error) {
		return fixedDefaults(5), nil
	}
	m := advanceToRepetitions(t, NewModel(o))

	m, _ = safeUpdate(t, m, keyMsg("\r"))

	if got := m.Repetitions(); got != nil {
		t.Errorf("Repetitions() = %d after Enter without typing, want nil", *got)
	}
}

// ---------------------------------------------------------------------------
// I2.1 call-site: MaxConcurrentRunsScreen initial value
// ---------------------------------------------------------------------------

// TestInitSettingScreens_MaxConcurrentRunsScreen_ShowsDefaultBound_WhenNoOverride
// verifies that when the user has not set an explicit max-concurrent-runs override,
// the MaxConcurrentRunsScreen is initialized with suite.DefaultMaxConcurrentRuns
// and displays it before any input. The current bug: initSettingScreens passes 0,
// so the screen shows "0" rather than the documented conservative default.
func TestInitSettingScreens_MaxConcurrentRunsScreen_ShowsDefaultBound_WhenNoOverride(t *testing.T) {
	// Arrange — no user override; m.maxConcurrentRuns is nil.
	m := NewModel(newFixtureOptions([]string{"suite-a.yaml"}, newFakeSuiteRunner()))

	// Act — navigate to ScreenMaxConcurrentRuns (Enter x5 from suite-select).
	m = advanceToSettingsFlow(t, m) // → ScreenRetention
	for _, want := range []Screen{ScreenRepetitions, ScreenReportPath, ScreenCatalogFolder, ScreenMaxConcurrentRuns} {
		m, _ = safeUpdate(t, m, keyMsg("\r"))
		if m.Screen() != want {
			t.Fatalf("navigation failed: Screen() = %q, want %q", m.Screen(), want)
		}
	}

	// Assert — View must show the default bound (4), not "0".
	wantStr := fmt.Sprintf("%d", suite.DefaultMaxConcurrentRuns)
	view := safeView(t, m)
	if !strings.Contains(view, wantStr) {
		t.Errorf(
			"ScreenMaxConcurrentRuns View() does not contain suite.DefaultMaxConcurrentRuns (%s):\n%s\n"+
				"initSettingScreens must pass suite.DefaultMaxConcurrentRuns to "+
				"NewMaxConcurrentRunsScreen instead of 0 when no user override is set (I2.1)",
			wantStr, view,
		)
	}
}

// ---------------------------------------------------------------------------
// I2.3 call-site: StoreInputScreen initial path
// ---------------------------------------------------------------------------

// TestProcessSelect_StoreReports_InitialPathIsNonEmpty verifies that when the
// user selects "Store Reports" from the process-select screen, the StoreInputScreen
// is initialized with a non-empty initial path (the current working directory).
// The current bug: updateProcessSelect passes "" to NewStoreInputScreen; after
// I2.3 it must pass os.Getwd() (falling back to "." on error).
func TestProcessSelect_StoreReports_InitialPathIsNonEmpty(t *testing.T) {
	// Arrange
	m := NewModel(newProcessOptions())

	// Act — navigate to ScreenStoreInput via mode-select and process-select.
	m = advanceToProcessSelect(t, m) // → ScreenProcessSelect (cursor on "Store Reports")
	m, _ = safeUpdate(t, m, keyMsg("\r")) // Enter on "Store Reports" → ScreenStoreInput
	if m.Screen() != ScreenStoreInput {
		t.Fatalf("Screen() = %q, want %q (test setup failed)", m.Screen(), ScreenStoreInput)
	}

	// Assert — the storeInput screen must have been initialized with a non-empty path.
	if m.processReports.storeInput == nil {
		t.Fatal("processReports.storeInput is nil after navigating to ScreenStoreInput")
	}
	path := m.processReports.storeInput.Path()
	if path == "" {
		t.Errorf(
			"processReports.storeInput.Path() is empty; "+
				"process_reports.go must pass os.Getwd() to NewStoreInputScreen "+
				"instead of \"\" so the screen defaults to the current working directory (I2.3)",
		)
	}
}
