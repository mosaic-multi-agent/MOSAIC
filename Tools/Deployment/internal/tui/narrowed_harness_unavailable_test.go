package tui

// narrowed_harness_unavailable_test.go verifies when the narrowed harness list shows unavailable
// external modules: only when the manifest records a harness the registry does not know.

import (
	"strings"
	"testing"

	"mosaic-deploy/internal/domain"
)

var (
	brokenModuleA = domain.HarnessRef{
		DisplayName: "broken-module-a", Tier: domain.TierExternal, UnusableReason: "failed to start",
	}
	brokenModuleB = domain.HarnessRef{
		DisplayName: "broken-module-b", Tier: domain.TierExternal, UnusableReason: "not allowed",
	}
)

// narrowedViewWithModules opens the Update workspace harness screen over a list that ends with
// two unavailable modules, with a manifest recording recordedIDs.
func narrowedViewWithModules(t *testing.T, recordedIDs ...string) string {
	t.Helper()
	f := newNarrowFlow(t, domain.ModeUpdateWorkspace, recordedIDs)
	f.orig.harnesses = append(f.orig.harnesses, brokenModuleA, brokenModuleB)
	f.reloaded.harnesses = f.orig.harnesses
	f.toHarnessScreen(t)
	return f.m.View()
}

func TestNarrowedHarness_UnknownRecordedHarness_ShowsUnavailableModulesLast(t *testing.T) {
	for _, recorded := range [][]string{{"alpha", ghostHarnessID}, {ghostHarnessID}} {
		t.Run(strings.Join(recorded, "+"), func(t *testing.T) {
			view := narrowedViewWithModules(t, recorded...)

			ghost := strings.Index(view, ghostHarnessID)
			a := strings.Index(view, brokenModuleA.DisplayName)
			b := strings.Index(view, brokenModuleB.DisplayName)
			if ghost < 0 || a < ghost || b < a {
				t.Errorf("want the recorded harness, then both modules in list order:\n%s", view)
			}
		})
	}
}

func TestNarrowedHarness_AllRecordedKnown_HidesUnavailableModules(t *testing.T) {
	view := narrowedViewWithModules(t, "alpha", "bravo")

	if strings.Contains(view, "broken-module") {
		t.Errorf("unavailable modules must not be added:\n%s", view)
	}
}

func TestNarrowedHarness_NothingRecorded_ListsUnavailableModules(t *testing.T) {
	view := narrowedViewWithModules(t)

	for _, want := range []string{brokenModuleA.DisplayName, brokenModuleB.DisplayName} {
		if !strings.Contains(view, want) {
			t.Errorf("view lacks %q:\n%s", want, view)
		}
	}
}
