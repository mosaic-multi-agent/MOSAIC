package screens

// The reason-code page of the group comparison: the codes of one agent type by
// level and status, one column per group.

import (
	"strings"

	"mosaic-common/tui/kit/textwidth"

	"mosaic-log-analyzer/internal/domain"
)

const (
	gcBaseNote    = "Shares are of the returns with known codes, including those without a code."
	gcOverlapNote = "They can add up to more than 100 %, because one return can have several codes."
	gcNoReasons   = "No reason code is known for this agent type."
	gcUnknown     = "unknown"
	gcReasonsName = "reason codes"
)

// reasonsBody is the column heading followed by the visible part of the codes.
func (s *GroupCompareScreen) reasonsBody(width, height int) ([]string, Window, int) {
	rows := reasonPageRows(s.cmp.Types[s.cursor], s.columns(width).label-1)
	return s.scrolledBody(rows, &s.reasonsOffset, width, height)
}

// reasonPageRows are the statements the shares rest on, the returns per group by
// what is known of their codes, then every level with its statuses.
func reasonPageRows(t domain.ComparedAgentType, labelWidth int) []gcRow {
	count := func(label string, of func(domain.ReasonReturns) int) gcRow {
		return typeRow(t, label, func(g domain.AgentTypeInGroup) string { return gcCount(of(g.ReasonReturns)) })
	}
	rows := []gcRow{
		{label: gcBaseNote, note: true},
		{label: gcOverlapNote, note: true},
		count("known codes", func(r domain.ReasonReturns) int { return r.Known }),
		count("without a code", func(r domain.ReasonReturns) int { return r.WithoutCode }),
		count("badly formatted", func(r domain.ReasonReturns) int { return r.Malformed }),
		count("unknown codes", func(r domain.ReasonReturns) int { return r.Unknown }),
		{label: "Reason codes by status", section: true},
	}
	if len(t.Reasons) == 0 {
		return append(rows, gcRow{label: gcNoReasons, note: true})
	}
	return appendReasonRows(rows, t, t.Reasons, 0, labelWidth)
}

// appendReasonRows adds the levels depth first, each followed by its statuses
// and then by the levels below it.
func appendReasonRows(rows []gcRow, t domain.ComparedAgentType, reasons []domain.ComparedReason, depth, labelWidth int) []gcRow {
	for _, r := range reasons {
		name := escapeControls(reasonName(r.Code))
		rows = append(rows, shareRow(t, indentedLabel(name, depth, labelWidth), r.Returns))
		for _, st := range r.ByStatus {
			status := indentedStatus(escapeControls(st.Status), depth+1, labelWidth)
			rows = append(rows, shareRow(t, status, st.Returns))
		}
		rows = appendReasonRows(rows, t, r.Children, depth+1, labelWidth)
	}
	return rows
}

// indentedLabel wraps a label too long for its column, keeping the indentation
// of its level on every line.
func indentedLabel(text string, depth, width int) string {
	indent := strings.Repeat(reasonLevelIndent, depth)
	lines := WrapText(text, max(width-len(indent), 1))
	return indent + strings.Join(lines, "\n"+indent)
}

// indentedStatus is indentedLabel for a status name, which has no spaces: it is
// broken after its underscores so that its words stay whole.
func indentedStatus(status string, depth, width int) string {
	room := width - len(reasonLevelIndent)*depth
	var lines []string
	line := ""
	for _, part := range strings.SplitAfter(status, "_") {
		if line != "" && textwidth.Of(line+part) > room {
			lines = append(lines, line)
			line = ""
		}
		line += part
	}
	// The line breaks are kept; only a word wider than the column is still cut.
	return indentedLabel(strings.Join(append(lines, line), "\n"), depth, width)
}

// shareRow shows the returns of each group and their share of its returns with
// known codes. A group without any such return says why there is no share.
func shareRow(t domain.ComparedAgentType, label string, returns []int) gcRow {
	cells := make([]string, len(t.Groups))
	for i, g := range t.Groups {
		base := g.ReasonReturns
		switch {
		case !g.Present:
			cells[i] = gcMissing
		case base.Known == 0 && base.Unknown > 0:
			cells[i] = gcUnknown
		case base.Known == 0:
			cells[i] = AbsentMarker
		default:
			cells[i] = formatGrouped(int64(returns[i])) + "  " + gcShare(base.Share(returns[i]))
		}
	}
	return gcRow{label: label, cells: cells}
}
