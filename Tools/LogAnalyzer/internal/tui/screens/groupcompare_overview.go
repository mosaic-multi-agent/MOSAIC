package screens

// The overview page of the group comparison: one row per agent type with the
// SUCCESS share and number of dispatches of each group.

import (
	"mosaic-common/tui/kit/textwidth"

	"mosaic-log-analyzer/internal/domain"
)

const (
	gcSuccessCode = "SUCCESS"
	gcMissing     = "missing"
	gcShareWidth  = 4 // "100%"
)

// typeText is the agent type as shown; the unknown type has its own label.
func typeText(agentType string) string {
	if agentType == "" {
		return UnknownTypeLabel
	}
	return agentType
}

// overviewBody is the legend and column heading followed by the visible rows.
// The window and total are in body lines, for the scroll hint.
func (s *GroupCompareScreen) overviewBody(width, height int) ([]string, Window, int) {
	st := s.styles
	cols := s.columns(width)
	head := []string{
		st.Muted.Render(textwidth.Truncate(gcOverviewLegend, width)),
		s.heading(cols, st),
	}
	if len(s.cmp.Types) == 0 {
		return append(head, st.Muted.Render("(no agent types)")), Window{}, 0
	}

	var lines []string
	var start, end int
	for i, t := range s.cmp.Types {
		row := gcRow{label: escapeControls(typeText(t.AgentType)), cells: overviewCells(t), selectable: true, highlighted: i == s.cursor}
		drawn := cols.lines(row, width, st)
		if i == s.cursor {
			start, end = len(lines), len(lines)+len(drawn)-1
		}
		lines = append(lines, drawn...)
	}
	budget := max(height-len(head), 0)
	// The last line of the highlighted row first, so its first line wins when
	// both do not fit.
	w := ScrollWindow(s.offset, end, len(lines), budget)
	w = ScrollWindow(w.Offset, start, len(lines), budget)
	s.offset = w.Offset
	return append(head, lines[w.Offset:w.End()]...), w, len(lines)
}

// overviewCells are one type's cells, by group.
func overviewCells(t domain.ComparedAgentType) []string {
	cells := make([]string, len(t.Groups))
	for i, g := range t.Groups {
		if !g.Present {
			cells[i] = gcMissing
			continue
		}
		share := gcShare(g.Figures.Statuses.Share(gcSuccessCode))
		cells[i] = textwidth.Pad(share, gcShareWidth, false) + "  " + formatGrouped(int64(g.Figures.Figures.Invocations))
	}
	return cells
}

// gcShare is a whole percentage, the absent marker when the ratio is undefined.
func gcShare(r domain.Ratio) string {
	return sharePercentText(r.Numerator, r.Denominator, r.Denominator > 0)
}

// gcCount is a grouped count.
func gcCount(n int) string { return formatGrouped(int64(n)) }
