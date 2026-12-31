package tui

// export_name.go carries the display name entered in the export: stating it in
// the request and, once written, showing it on every screen.

// statedName is the display name the export prompt states; nil when the entry
// was left as it was or no name is asked for.
func (m Model) statedName() *string {
	if m.export.screen == nil {
		return nil
	}
	name, changed := m.export.screen.DisplayName()
	if !changed {
		return nil
	}
	return &name
}

// showEnteredName re-prices the report from the session, which now holds the
// entered name, and shows it on the runs list and, when the export was started
// from a per-run view, on that view and the one a Session was opened from. Each
// keeps its place.
func (m Model) showEnteredName() Model {
	m.export.enteredNames = m.session.EnteredNames()
	report := m.session.Reprice()
	report.Quality = m.report.Quality
	m.report = report
	if m.runsScreen != nil {
		m.runsScreen.ReplaceReport(report)
	}
	if m.export.origin == screenRuns {
		return m
	}
	name := m.displayNameOf(m.export.runID)
	for _, view := range []any{m.runView, m.sessionOpener} {
		if v, ok := view.(interface{ SetRunDisplayName(string) }); ok {
			v.SetRunDisplayName(name)
		}
	}
	return m
}
