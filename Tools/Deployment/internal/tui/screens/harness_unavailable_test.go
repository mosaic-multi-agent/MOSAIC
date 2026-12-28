package screens_test

// harness_unavailable_test.go verifies how the harness screen shows an external module that
// cannot be used: listed under its folder name with its reason, without an id, not selectable.

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"mosaic-deploy/internal/domain"
	"mosaic-deploy/internal/tui/screens"
)

func unavailableModuleRef(folder, reason string) domain.HarnessRef {
	return domain.HarnessRef{
		DisplayName: folder, Tier: domain.TierExternal, RequiresOptIn: true,
		SourcePath: "/harnesses/" + folder, ExecutablePath: "/harnesses/" + folder + "/harness-exec",
		UnusableReason: reason,
	}
}

func TestHarnessScreen_UnavailableModule_ShowsReasonAndNoIDLine(t *testing.T) {
	s := screens.NewHarnessScreen(
		[]domain.HarnessRef{unavailableModuleRef("broken-module", "licence file is missing")},
		400, 30, plainStyles())

	view := s.View()

	for _, want := range []string{"broken-module", "licence file is missing"} {
		if !strings.Contains(view, want) {
			t.Errorf("view lacks %q:\n%s", want, view)
		}
	}
	if strings.Contains(view, "ID:") {
		t.Errorf("a harness without id must have no ID line:\n%s", view)
	}
}

func TestHarnessScreen_ModuleFolderNamedLikeAHarness_HarnessStaysSelectable(t *testing.T) {
	usable := domain.HarnessRef{
		ID: "shared-name", DisplayName: "Usable Harness", Tier: domain.TierBuiltin, Usable: true,
	}
	s := screens.NewHarnessScreen(
		[]domain.HarnessRef{usable, unavailableModuleRef("shared-name", "failed to start")},
		400, 30, plainStyles())
	view := s.View()
	for _, want := range []string{"Usable Harness", "shared-name"} {
		if !strings.Contains(view, want) {
			t.Errorf("view lacks %q:\n%s", want, view)
		}
	}

	s.Update(tea.KeyMsg{Type: tea.KeyEnter})

	if !s.Done() || s.SelectedID() != "shared-name" {
		t.Errorf("Done = %v, SelectedID = %q, want the usable harness selected", s.Done(), s.SelectedID())
	}
}

func TestHarnessScreen_UnavailableModule_CannotBeSelected(t *testing.T) {
	s := screens.NewHarnessScreen(
		[]domain.HarnessRef{unavailableModuleRef("broken-module", "not allowed")},
		400, 30, plainStyles())

	s.Update(tea.KeyMsg{Type: tea.KeyEnter})

	if s.Done() {
		t.Error("an unavailable module was selected")
	}
}
