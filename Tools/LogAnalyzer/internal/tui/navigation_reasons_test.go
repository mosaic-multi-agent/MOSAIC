package tui

// The reasons page of the By status view at model level: esc on each of its
// levels, and the export and findings keys.

import (
	"strings"
	"testing"

	"mosaic-log-analyzer/internal/app"
	"mosaic-log-analyzer/internal/domain"
	"mosaic-log-analyzer/internal/tui/screens"
)

// onReasonsPage returns a Model on the reasons page of a run with one reason.
func onReasonsPage(t *testing.T) Model {
	t.Helper()
	run := statusToolsRun(runA, 1000, "ToolA")
	figures := domain.GroupFigures{Invocations: 1, Totals: navCents(500)}
	run.StatusReasons = domain.StatusReasonFigures{Returns: 1, Tree: []domain.StatusReason{{
		Code: "tests", Runs: 1, Returns: figures,
		Children: []domain.StatusReason{{Code: "tests.false_green", Runs: 1, Returns: figures}},
	}}}
	m := send(onRunDetail(t, navViewsReport(run)), screens.KeyViewStatus, screens.KeyToggleView)
	// The export opens only when an analysis session exists.
	m.session = new(app.Session)
	assertOn(t, m, screens.ScreenStatus)
	if view := m.View(); !strings.Contains(view, "false_green") {
		t.Fatalf("v must open the reasons page\n%s", view)
	}
	return m
}

func TestReasonsNavigation_EscOnTheTreeReturnsToTheRunsList(t *testing.T) {
	m := onReasonsPage(t)

	m = send(m, "esc")

	assertOn(t, m, screens.ScreenRuns)
}

func TestReasonsNavigation_EscInTheDetailReturnsToTheTreeFirst(t *testing.T) {
	m := send(onReasonsPage(t), "down", "enter")
	if view := m.View(); !strings.Contains(view, "tests.false_green") {
		t.Fatalf("enter must open the detail\n%s", view)
	}

	m = send(m, "esc")
	assertOn(t, m, screens.ScreenStatus)
	if view := m.View(); strings.Contains(view, "tests.false_green") || !strings.Contains(view, "false_green") {
		t.Errorf("esc must return to the tree\n%s", view)
	}

	m = send(m, "esc")
	assertOn(t, m, screens.ScreenRuns)
}

func TestReasonsNavigation_ExportKeyOpensTheExport(t *testing.T) {
	for _, path := range [][]string{nil, {"enter"}} {
		m := send(onReasonsPage(t), path...)

		m = send(m, screens.KeyExportRun)

		if m.screen != screenExport {
			t.Errorf("after %v: screen = %q, want the export", path, m.screen)
		}
	}
}

func TestReasonsNavigation_FindingsKeyOpensTheFindings(t *testing.T) {
	for _, path := range [][]string{nil, {"enter"}} {
		m := send(onReasonsPage(t), path...)

		m = send(m, screens.KeyFindings)

		view, ok := m.runView.(findingsOverlay)
		if !ok || !view.FindingsOpen() {
			t.Errorf("after %v: the findings overlay must be open\n%s", path, m.View())
		}
	}
}
