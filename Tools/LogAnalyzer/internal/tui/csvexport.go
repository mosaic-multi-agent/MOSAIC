package tui

// csvexport.go drives the CSV export: key x on the runs list, Across runs or the
// group comparison opens the path entry, the write runs as an async command, an
// existing file is only replaced after confirmation, and the outcome is a
// one-line status on the screen the user came from.

import (
	"fmt"

	tea "github.com/charmbracelet/bubbletea"

	tuicommon "mosaic-common/tui"

	"mosaic-log-analyzer/internal/app"
	"mosaic-log-analyzer/internal/tui/screens"
)

// csvExportDoneMsg is sent when Service.ExportCSV completes.
type csvExportDoneMsg struct {
	result app.CSVExportResult
	err    error
}

// csvExportFlow is the state of a CSV export in progress.
type csvExportFlow struct {
	req app.CSVExportRequest // what is exported; path and overwrite are set on submit
}

// csvExportOrigin reports whether the current screen offers the CSV export. An
// open overlay takes every key.
func (m Model) csvExportOrigin() bool {
	switch m.screen {
	case screenRuns:
		return m.runsScreen != nil && !m.runsOverlayOpen()
	case screenAcrossRuns, screenGroupCompare:
		overlays, ok := m.runView.(interface{ HelpOpen() bool })
		return ok && !overlays.HelpOpen()
	}
	return false
}

// startCSVExport opens the path entry. The group comparison exports its groups;
// the other screens export the selected runs, or all without a selection.
func (m Model) startCSVExport() Model {
	req := app.CSVExportRequest{Report: m.report}
	scope := screens.CSVScope{Total: len(m.report.Runs)}
	if view, ok := m.runView.(groupCompareView); ok && m.screen == screenGroupCompare {
		req.Groups = view.groups
		for _, g := range view.groups {
			scope.Groups = append(scope.Groups, g.Name)
		}
	} else {
		scope.Runs = scope.Total
		if m.runsScreen != nil {
			req.RunIDs = m.runsScreen.SelectionIDs()
		}
		if len(req.RunIDs) > 0 {
			scope.Runs = len(req.RunIDs)
		}
	}
	m.export.screen = screens.NewCSVExportScreen(scope, m.width, stylesFromTheme(m.theme))
	m.export.origin = m.screen
	m.export.csv = &csvExportFlow{req: req}
	m.screen = screenExport
	return m
}

// updateCSVExport routes a message to the CSV prompt and acts on its request.
func (m Model) updateCSVExport(msg tea.Msg) (Model, tea.Cmd) {
	sc, flow := m.export.screen, m.export.csv
	_, cmd := sc.Update(msg)
	switch sc.Action() {
	case screens.ExportCancel:
		return m.finishCSVExport("Export cancelled", tuicommon.RoleSignalWarning), nil
	case screens.ExportDecline:
		return m.finishCSVExport("Export cancelled; nothing written", tuicommon.RoleSignalWarning), nil
	case screens.ExportSubmit:
		flow.req.OutPath = sc.Path()
		sc.Reset()
		m.screen = screenLoading
		return m, m.buildCSVExportCmd(false)
	case screens.ExportOverwrite:
		sc.Reset()
		m.screen = screenLoading
		return m, m.buildCSVExportCmd(true)
	}
	return m, cmd
}

// finishCSVExport ends the flow and returns to the origin screen with a status.
func (m Model) finishCSVExport(status string, role tuicommon.StyleRole) Model {
	m.export.csv = nil
	return m.finishExport(status, role)
}

// buildCSVExportCmd returns a Cmd that runs Service.ExportCSV in a goroutine
// under m.ctx and returns only a csvExportDoneMsg.
func (m Model) buildCSVExportCmd(overwrite bool) tea.Cmd {
	svc, ctx, req := m.opts.Service, m.ctx, m.export.csv.req
	req.Overwrite = overwrite
	return func() tea.Msg {
		res, err := svc.ExportCSV(ctx, req)
		return csvExportDoneMsg{result: res, err: err}
	}
}

// handleCSVExportDone reports the outcome of a finished CSV export.
func (m Model) handleCSVExportDone(done csvExportDoneMsg) (tea.Model, tea.Cmd) {
	if done.err != nil {
		return m.finishCSVExport("Export failed: "+done.err.Error(), tuicommon.RoleSignalBad), nil
	}
	res := done.result
	switch res.Status {
	case app.CSVExportWritten:
		msg := fmt.Sprintf("Exported %d row(s) of %d run(s) to %s", res.Rows, res.Runs, res.OutPath)
		return m.finishCSVExport(msg, tuicommon.RoleSignalGood), nil
	case app.CSVExportFileExists:
		if m.export.screen == nil {
			return m.finishCSVExport("Export failed: file already exists", tuicommon.RoleSignalBad), nil
		}
		m.export.screen.AskOverwrite()
		m.screen = screenExport
		return m, nil
	}
	return m.finishCSVExport("Export failed: invalid path", tuicommon.RoleSignalBad), nil
}
