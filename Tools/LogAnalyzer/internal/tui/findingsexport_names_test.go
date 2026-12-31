package tui

// The findings export hands the writer the display names of the current report,
// from the runs list and from a single run.

import (
	"testing"

	"mosaic-log-analyzer/internal/domain"
	"mosaic-log-analyzer/internal/tui/screens"
)

const exportNameB = "nightly build"

// newNamedFindingsModel is newFindingsFlowModel with exportRunB named.
func newNamedFindingsModel(t *testing.T, writer *tuiFakeFindingsWriter) Model {
	t.Helper()
	m := newFindingsFlowModel(t, newTestDigestStore(false), writer)
	m.report.Runs[1].DisplayName = exportNameB
	m.runsScreen = screens.NewRunsScreen(m.report, m.width, m.height, stylesFromTheme(m.theme))
	return m
}

func assertOnlyRunBNamed(t *testing.T, writer *tuiFakeFindingsWriter) {
	t.Helper()
	if len(writer.writes) != 1 {
		t.Fatalf("writes = %d, want 1", len(writer.writes))
	}
	names := writer.writes[0].names
	if got := names.Of(domain.NamedRun(exportRunB)); got != exportNameB {
		t.Errorf("name of run B passed to the writer = %q, want %q", got, exportNameB)
	}
	if got := names.Of(domain.NamedRun(exportRunA)); got != "" {
		t.Errorf("unnamed run A was given the name %q", got)
	}
}

func TestFindingsExport_FromTheRunsList_PassesTheReportsRunNames(t *testing.T) {
	writer := &tuiFakeFindingsWriter{}
	m := onRunsWithOverlay(t, newNamedFindingsModel(t, writer))

	submitPath(t, press(m, "e"))

	assertOnlyRunBNamed(t, writer)
}

func TestFindingsExport_FromASingleRun_PassesTheReportsRunNames(t *testing.T) {
	writer := &tuiFakeFindingsWriter{}
	m := inRunWithOverlay(t, newNamedFindingsModel(t, writer), screens.ScreenRunDetail)

	submitPath(t, press(m, "e"))

	assertOnlyRunBNamed(t, writer)
}
