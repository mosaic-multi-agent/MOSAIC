package tui

// model_select_test.go covers the TUI's model-selection screen:
//
//   - The screen lists the selected harness's catalog models, and changing the
//     harness changes the offered list.
//   - The chosen subject model reaches the started run's
//     preflight.Input.Overrides.SubjectModel, matching what the equivalent
//     command-line invocation produces.
//   - The screen is reachable and exitable within the existing state machine,
//     and quitting and cancelling still work from it.
//
// The screen has one step: the user picks the model the agent under test runs
// on. There is no stub model to choose.
//
// Navigation: harness_select -> model_select -> suite_select -> progress ->
// results -> detail. Escape returns to harness_select.
//
// When a harness has no catalog entry the screen offers an empty list and
// Enter advances without selecting anything. An unwired catalog must not block
// the frontend.
//
// All tests are in package tui (not tui_test) so they can use the shared
// test helpers from testhelpers_test.go and construct Models without
// needing Update to have reached a given screen first.

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	commonharness "mosaic-common/harness"

	"mosaic-agent-test/internal/authoring"
	"mosaic-agent-test/internal/preflight"
)

// ---------------------------------------------------------------------------
// Fixture helpers
// ---------------------------------------------------------------------------

// twoModelCatalog returns a small, stable model catalog covering two of the
// CLI-backed harnesses, so tests do not depend on the real catalog's
// membership or ordering. The harness IDs match twoHarnessCatalog().
func twoModelCatalog() []commonharness.ModelCatalog {
	return []commonharness.ModelCatalog{
		{
			HarnessID:  "claude-code",
			IDs:        []string{"claude-opus-4-5", "claude-sonnet-4-5"},
			FormatHint: "claude-<model>-<version>",
		},
		{
			HarnessID:  "opencode",
			IDs:        []string{"openai/gpt-4o", "openai/gpt-4-turbo"},
			FormatHint: "provider/model-id",
		},
	}
}

// newModelSelectOptions extends newHarnessFixtureOptions with a model catalog,
// for tests that drive the full harness-select → model-select → suite-select
// flow.
func newModelSelectOptions(suites []string, runner *fakeSuiteRunner) Options {
	o := newHarnessFixtureOptions(suites, runner)
	o.Models = twoModelCatalog()
	return o
}

// advanceToModelSelect drives m from ScreenHarnessSelect to ScreenModelSelect
// by selecting the first offered harness. It handles the
// mode-select entry point: if the model is at ScreenModeSelect, it first
// presses Enter to select "Run Tests" and land on ScreenHarnessSelect. The
// test is failed and the helper returns early if the screen does not reach
// ScreenModelSelect.
func advanceToModelSelect(t *testing.T, m Model) Model {
	t.Helper()
	// Navigate through mode-select if needed.
	m = advanceToRunFlow(t, m)
	if m.Screen() != ScreenHarnessSelect {
		t.Fatalf("advanceToModelSelect: Screen() = %q, want %q (must start at harness-select)", m.Screen(), ScreenHarnessSelect)
	}
	m, _ = safeUpdate(t, m, keyMsg("\r")) // select the first harness
	if m.Screen() != ScreenModelSelect {
		t.Fatalf("advanceToModelSelect: Screen() after harness selection = %q, want %q", m.Screen(), ScreenModelSelect)
	}
	return m
}

// advanceThroughModelSelect drives m through the model-select screen by
// pressing Enter once, accepting the default.
func advanceThroughModelSelect(t *testing.T, m Model) Model {
	t.Helper()
	m, _ = safeUpdate(t, m, keyMsg("\r"))
	return m
}

// ---------------------------------------------------------------------------
// Catalog listing
// ---------------------------------------------------------------------------

// TestModelSelect_ShowsHarnessCatalogModels asserts that the
// model-selection screen renders the currently selected
// harness's catalog model IDs so the user can see what is available to pick.
func TestModelSelect_ShowsHarnessCatalogModels(t *testing.T) {
	m := NewModel(newModelSelectOptions([]string{"suite-a.yaml"}, newFakeSuiteRunner()))
	m = advanceToModelSelect(t, m)

	view := safeView(t, m)
	for _, id := range twoModelCatalog()[0].IDs { // first harness is "claude-code"
		if !strings.Contains(view, id) {
			t.Errorf("model-select view does not contain catalog model %q for the selected harness:\n%s", id, view)
		}
	}
}

// TestModelSelect_ChangeHarness_OfferedListChanges asserts that when the user
// returns to harness-select and picks a different harness, the model-select
// screen offers that harness's catalog instead of the previously selected
// harness's catalog. A selection valid for harness A must not appear for
// harness B.
func TestModelSelect_ChangeHarness_OfferedListChanges(t *testing.T) {
	catalog := twoModelCatalog()
	m := NewModel(newModelSelectOptions([]string{"suite-a.yaml"}, newFakeSuiteRunner()))

	// Select the first harness ("claude-code") and reach model-select.
	m = advanceToModelSelect(t, m)
	// Note the first harness's models; they should not appear for harness B.

	// Escape from the model screen to return to harness-select.
	m, _ = safeUpdate(t, m, keyType(tea.KeyEsc))
	if m.Screen() != ScreenHarnessSelect {
		t.Fatalf("Screen() after Escape from model-select = %q, want %q", m.Screen(), ScreenHarnessSelect)
	}

	// Select the second harness ("opencode").
	m, _ = safeUpdate(t, m, keyType(tea.KeyDown))
	m, _ = safeUpdate(t, m, keyMsg("\r"))
	if m.Screen() != ScreenModelSelect {
		t.Fatalf("Screen() after selecting second harness = %q, want %q", m.Screen(), ScreenModelSelect)
	}

	secondView := safeView(t, m)

	// The first harness's models must NOT appear in the second harness's list.
	for _, id := range catalog[0].IDs {
		if strings.Contains(secondView, id) {
			t.Errorf("model-select view after switching to second harness still shows first harness's model %q; harness change must update the offered list:\n%s", id, secondView)
		}
	}
	// The second harness's models MUST appear.
	for _, id := range catalog[1].IDs {
		if !strings.Contains(secondView, id) {
			t.Errorf("model-select view after switching to second harness does not show second harness's model %q:\n%s", id, secondView)
		}
	}
}

// TestModelSelect_EmptyCatalog_AdvancesOnEnter asserts that when the
// selected harness has no model catalog entry (Options.Models is empty or
// contains no entry for the selected harness), the model-select screen offers
// an empty list and pressing Enter lands on
// ScreenSuiteSelect, so an unwired catalog does not block the frontend.
func TestModelSelect_EmptyCatalog_AdvancesOnEnter(t *testing.T) {
	// Build options with a harness catalog but no model catalog so the
	// selected harness has no known models.
	o := newHarnessFixtureOptions([]string{"suite-a.yaml"}, newFakeSuiteRunner())
	// o.Models is intentionally left empty.
	m := NewModel(o)

	m = advanceToModelSelect(t, m) // harness-select → model-select

	m = advanceThroughModelSelect(t, m)

	if m.Screen() != ScreenSuiteSelect {
		t.Errorf("Screen() after pressing Enter on an empty catalog = %q, want %q (frontend must not block when catalog is absent)", m.Screen(), ScreenSuiteSelect)
	}
}

// ---------------------------------------------------------------------------
// The selection reaches preflight.Input.Overrides
// ---------------------------------------------------------------------------

// TestModelSelect_ChosenSubjectModel_ReachesPreflightOverrides asserts that
// the model chosen on the model screen reaches
// preflight.Input.Overrides.SubjectModel when a suite starts. This is the
// value the runner uses to configure the subject's model.
func TestModelSelect_ChosenSubjectModel_ReachesPreflightOverrides(t *testing.T) {
	catalog := twoModelCatalog()
	wantModel := catalog[0].IDs[1] // "claude-sonnet-4-5" — the second model, reachable via Down

	var captured preflight.Input
	runner := newFakeSuiteRunner()
	o := newModelSelectOptions([]string{"suite-a.yaml"}, runner)
	o.Preflight = func(in preflight.Input) (preflight.Plan, authoring.Report) {
		captured = in
		return fixturePlan("suite-under-test"), authoring.Report{}
	}

	m := NewModel(o)
	m = advanceToModelSelect(t, m)

	// Move cursor down to pick the second catalog model.
	m, _ = safeUpdate(t, m, keyType(tea.KeyDown))
	m, _ = safeUpdate(t, m, keyMsg("\r")) // select subject model

	if m.Screen() != ScreenSuiteSelect {
		t.Fatalf("Screen() after completing model-select = %q, want %q", m.Screen(), ScreenSuiteSelect)
	}

	// Start the suite through the full settings flow to trigger the preflight call.
	m, cmd := startSuiteFromSuiteSelect(t, m)
	if cmd != nil {
		_ = runCmd(t, cmd)
	}

	if captured.Overrides.SubjectModel != wantModel {
		t.Errorf("preflight.Input.Overrides.SubjectModel = %q, want %q (the model chosen on the model screen)", captured.Overrides.SubjectModel, wantModel)
	}
}

// TestModelSelect_SubjectModel_ReachesHarnessID asserts that the harness
// selection made on harness-select (and carried through model-select) still
// reaches preflight.Input.HarnessID, so model selection does not silently
// discard the harness identity chosen before it.
func TestModelSelect_SubjectModel_ReachesHarnessID(t *testing.T) {
	catalog := twoHarnessCatalog()

	var captured preflight.Input
	runner := newFakeSuiteRunner()
	o := newModelSelectOptions([]string{"suite-a.yaml"}, runner)
	o.Preflight = func(in preflight.Input) (preflight.Plan, authoring.Report) {
		captured = in
		return fixturePlan("suite-under-test"), authoring.Report{}
	}

	m := NewModel(o)
	m = advanceToRunFlow(t, m) // navigate through mode-select to ScreenHarnessSelect
	if m.Screen() != ScreenHarnessSelect {
		t.Fatalf("initial Screen() = %q, want %q", m.Screen(), ScreenHarnessSelect)
	}

	// Select the second harness.
	m, _ = safeUpdate(t, m, keyType(tea.KeyDown))
	m, _ = safeUpdate(t, m, keyMsg("\r")) // harness chosen → model-select

	// Proceed through model-select with the default.
	m = advanceThroughModelSelect(t, m)

	// Start the suite through the full settings flow.
	m, cmd := startSuiteFromSuiteSelect(t, m)
	if cmd != nil {
		_ = runCmd(t, cmd)
	}

	if captured.HarnessID != catalog[1].ID {
		t.Errorf("preflight.Input.HarnessID = %q, want %q — harness selection must survive through model-select", captured.HarnessID, catalog[1].ID)
	}
}

// ---------------------------------------------------------------------------
// Navigation
// ---------------------------------------------------------------------------

// TestNavigation_HarnessSelect_AdvancesToModelSelect asserts that selecting a
// harness on the harness-select screen advances to ScreenModelSelect, not
// directly to ScreenSuiteSelect. The model-select screen sits between harness selection and suite selection.
func TestNavigation_HarnessSelect_AdvancesToModelSelect(t *testing.T) {
	m := NewModel(newModelSelectOptions([]string{"suite-a.yaml"}, newFakeSuiteRunner()))
	m = advanceToRunFlow(t, m) // navigate through mode-select to ScreenHarnessSelect
	if m.Screen() != ScreenHarnessSelect {
		t.Fatalf("initial Screen() = %q, want %q", m.Screen(), ScreenHarnessSelect)
	}

	m, _ = safeUpdate(t, m, keyMsg("\r")) // select the first harness

	if m.Screen() != ScreenModelSelect {
		t.Errorf("Screen() after harness selection = %q, want %q (model-select must be presented before suite-select)", m.Screen(), ScreenModelSelect)
	}
}

// TestNavigation_ModelSelect_Escape_ReturnsToHarnessSelect
// asserts that Escape on the model screen returns to ScreenHarnessSelect so
// the user can change their harness choice before committing to a model list.
func TestNavigation_ModelSelect_Escape_ReturnsToHarnessSelect(t *testing.T) {
	m := NewModel(newModelSelectOptions([]string{"suite-a.yaml"}, newFakeSuiteRunner()))
	m = advanceToModelSelect(t, m)

	m, _ = safeUpdate(t, m, keyType(tea.KeyEsc))

	if m.Screen() != ScreenHarnessSelect {
		t.Errorf("Screen() after Escape from model-select = %q, want %q", m.Screen(), ScreenHarnessSelect)
	}
}

// TestNavigation_ModelSelect_Escape_ThenReselect_CanAdvance asserts
// that after escaping from model-select to harness-select and then
// reselecting a harness, the user can proceed through model-select again
// without the screen being stuck.
func TestNavigation_ModelSelect_Escape_ThenReselect_CanAdvance(t *testing.T) {
	m := NewModel(newModelSelectOptions([]string{"suite-a.yaml"}, newFakeSuiteRunner()))
	m = advanceToModelSelect(t, m)

	// Escape to harness-select.
	m, _ = safeUpdate(t, m, keyType(tea.KeyEsc))
	if m.Screen() != ScreenHarnessSelect {
		t.Fatalf("Screen() after Escape = %q, want %q", m.Screen(), ScreenHarnessSelect)
	}

	// Reselect the same harness.
	m, _ = safeUpdate(t, m, keyMsg("\r"))
	if m.Screen() != ScreenModelSelect {
		t.Fatalf("Screen() after re-selecting harness = %q, want %q", m.Screen(), ScreenModelSelect)
	}

	// Must still be able to advance.
	m = advanceThroughModelSelect(t, m)
	if m.Screen() != ScreenSuiteSelect {
		t.Errorf("Screen() after model-select on the second visit = %q, want %q", m.Screen(), ScreenSuiteSelect)
	}
}

// TestNavigation_ModelSelect_CtrlC_Quits asserts that the shared
// Cancel binding (ctrl+c) produces a quit command from the model-select
// screen, exactly as from every other screen.
func TestNavigation_ModelSelect_CtrlC_Quits(t *testing.T) {
	m := NewModel(newModelSelectOptions([]string{"suite-a.yaml"}, newFakeSuiteRunner()))
	m = advanceToModelSelect(t, m)

	_, cmd := safeUpdate(t, m, keyType(tea.KeyCtrlC))
	if cmd == nil {
		t.Error("ctrl+c from model-select produced no command; expected a quit command matching the shared Cancel binding")
	}
}

// TestNavigation_ModelSelect_CursorMovement_DoesNotAdvanceScreen asserts that
// pressing Up/Down on the model-select screen moves the cursor without leaving
// the screen, so navigation keys are not accidentally treated as selection.
func TestNavigation_ModelSelect_CursorMovement_DoesNotAdvanceScreen(t *testing.T) {
	m := NewModel(newModelSelectOptions([]string{"suite-a.yaml"}, newFakeSuiteRunner()))
	m = advanceToModelSelect(t, m)

	m, _ = safeUpdate(t, m, keyType(tea.KeyDown))
	if m.Screen() != ScreenModelSelect {
		t.Errorf("Screen() after Down on model-select = %q, want still on %q", m.Screen(), ScreenModelSelect)
	}

	m, _ = safeUpdate(t, m, keyType(tea.KeyUp))
	if m.Screen() != ScreenModelSelect {
		t.Errorf("Screen() after Up on model-select = %q, want still on %q", m.Screen(), ScreenModelSelect)
	}
}

// TestNavigation_ModelSelect_RendersWithoutPanic is the safest structural
// check: View() must not panic.
func TestNavigation_ModelSelect_RendersWithoutPanic(t *testing.T) {
	m := NewModel(newModelSelectOptions([]string{"suite-a.yaml"}, newFakeSuiteRunner()))
	m = advanceToModelSelect(t, m)
	_ = safeView(t, m)
}

// TestNavigation_ModelSelect_Escape_ThenReselect_CursorResets asserts
// that after escaping from the model-select screen back to harness-select
// and then reselecting a harness, the model-select screen's cursor resets to
// position 0 rather than retaining the position from the previous entry. A
// sticky cursor would cause the wrong model to be selected silently when the
// user accepts the default without moving the cursor after re-entry.
func TestNavigation_ModelSelect_Escape_ThenReselect_CursorResets(t *testing.T) {
	catalog := twoModelCatalog()
	// The model at cursor position 0 for "claude-code" — what an immediate
	// Enter (no cursor movement) must select after re-entry if the cursor reset.
	firstModel := catalog[0].IDs[0] // "claude-opus-4-5"

	var captured preflight.Input
	runner := newFakeSuiteRunner()
	o := newModelSelectOptions([]string{"suite-a.yaml"}, runner)
	o.Preflight = func(in preflight.Input) (preflight.Plan, authoring.Report) {
		captured = in
		return fixturePlan("suite-under-test"), authoring.Report{}
	}

	m := NewModel(o)
	m = advanceToModelSelect(t, m)

	// Move the cursor to position 1 (second model) without confirming, then
	// escape — so the cursor was non-zero when the screen was left.
	m, _ = safeUpdate(t, m, keyType(tea.KeyDown))
	m, _ = safeUpdate(t, m, keyType(tea.KeyEsc))
	if m.Screen() != ScreenHarnessSelect {
		t.Fatalf("Screen() after Escape = %q, want %q", m.Screen(), ScreenHarnessSelect)
	}

	// Reselect the same harness.
	m, _ = safeUpdate(t, m, keyMsg("\r"))
	if m.Screen() != ScreenModelSelect {
		t.Fatalf("Screen() after reselecting harness = %q, want %q", m.Screen(), ScreenModelSelect)
	}

	// Accept immediately with no cursor movement. If the cursor reset to 0, this
	// selects the first model. If the cursor is sticky (position 1), this selects
	// the second model — and the assertion below catches that.
	m = advanceThroughModelSelect(t, m) // accept the cursor position
	if m.Screen() != ScreenSuiteSelect {
		t.Fatalf("Screen() after model-select = %q, want %q", m.Screen(), ScreenSuiteSelect)
	}

	// Start the suite through the full settings flow.
	m, cmd := startSuiteFromSuiteSelect(t, m)
	if cmd != nil {
		_ = runCmd(t, cmd)
	}

	if captured.Overrides.SubjectModel != firstModel {
		t.Errorf("SubjectModel = %q after re-entry with no cursor movement, want %q (cursor position 0); a sticky cursor from the previous entry would select a different model silently",
			captured.Overrides.SubjectModel, firstModel)
	}
}

// TestNavigation_FullFlow_HarnessToResultsViaModelSelect asserts that the
// complete end-to-end flow — harness-select → model-select → suite-select →
// progress → results — reaches ScreenResults, so the inserted model-select
// screen does not break the rest of the navigation chain.
func TestNavigation_FullFlow_HarnessToResultsViaModelSelect(t *testing.T) {
	runner := newFakeSuiteRunner()
	m := NewModel(newModelSelectOptions([]string{"suite-a.yaml"}, runner))
	m = advanceToRunFlow(t, m) // navigate through mode-select to ScreenHarnessSelect

	// Harness-select: choose first harness.
	m, _ = safeUpdate(t, m, keyMsg("\r"))
	if m.Screen() != ScreenModelSelect {
		t.Fatalf("Screen() after harness selection = %q, want %q", m.Screen(), ScreenModelSelect)
	}

	// Model-select: accept the default.
	m = advanceThroughModelSelect(t, m)
	if m.Screen() != ScreenSuiteSelect {
		t.Fatalf("Screen() after model-select = %q, want %q", m.Screen(), ScreenSuiteSelect)
	}

	// Suite-select: select the first suite and run to completion.
	m = runSuiteToCompletion(t, m, runner)
	if m.Screen() != ScreenResults {
		t.Errorf("Screen() after suite completion = %q, want %q", m.Screen(), ScreenResults)
	}
}
