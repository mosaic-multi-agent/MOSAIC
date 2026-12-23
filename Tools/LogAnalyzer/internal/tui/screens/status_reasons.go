package screens

import (
	"cmp"
	"slices"
	"strings"

	"github.com/charmbracelet/lipgloss"

	tuicommon "mosaic-common/tui"
	"mosaic-common/tui/kit/chrome"
	"mosaic-common/tui/kit/textwidth"

	"mosaic-log-analyzer/internal/domain"
)

// The reason code breakdown of the By status tables: full-width lines under a
// status row, one per code and per problem count. Lines are used instead of a
// column because a table cell is cut and its column dropped on a narrow terminal,
// while these lines wrap.

const (
	malformedLabel    = "(badly formatted)"
	unknownCodesLabel = "(" + unknownReasonText + ")"

	// breakdownIndent sets a breakdown line apart from a status row.
	breakdownIndent = "    "
	// breakdownGap separates a count from its label.
	breakdownGap = "  "
)

// breakdownItem is one count of the breakdown of a status.
type breakdownItem struct {
	count string
	label string
	style lipgloss.Style
}

// breakdownItems are the entries of one status: codes by count, highest first,
// then the badly formatted and unknown counts that are above zero.
func breakdownItems(r domain.StatusReasonCounts, st Styles) []breakdownItem {
	codes := slices.Clone(r.Codes)
	slices.SortFunc(codes, func(a, b domain.ReasonCodeCount) int {
		return cmp.Or(cmp.Compare(b.Dispatches, a.Dispatches), strings.Compare(a.Code, b.Code))
	})
	var items []breakdownItem
	add := func(n int, label string, style lipgloss.Style) {
		items = append(items, breakdownItem{formatGrouped(int64(n)), label, style})
	}
	for _, c := range codes {
		add(c.Dispatches, c.Code, st.Body)
	}
	if r.Malformed > 0 {
		add(r.Malformed, malformedLabel, st.Theme.Style(tuicommon.RoleSignalWarning))
	}
	if r.Unknown > 0 {
		add(r.Unknown, unknownCodesLabel, st.Theme.Style(tuicommon.RoleSignalMuted))
	}
	return items
}

// breakdownLines draws the breakdown of one status within width cells. A label
// that does not fit continues on further lines under its start; no line is wider
// than the terminal.
func breakdownLines(r domain.StatusReasonCounts, width int, st Styles) []string {
	items := breakdownItems(r, st)
	countWidth := 0
	for _, it := range items {
		countWidth = max(countWidth, textwidth.Of(it.count))
	}
	prefixWidth := len(breakdownIndent) + countWidth + len(breakdownGap)
	var out []string
	for _, it := range items {
		prefix := breakdownIndent + textwidth.Pad(it.count, countWidth, true) + breakdownGap
		for _, part := range WrapText(it.label, max(width-prefixWidth, 1)) {
			out = append(out, clip(it.style, width, prefix+part))
			prefix = textwidth.Pad("", prefixWidth, false)
		}
	}
	return out
}

// statusReasonsLegend explains the breakdown in the help overlay. It is a group
// of its own because its entries are not columns.
func statusReasonsLegend() chrome.HelpGroup {
	return chrome.HelpGroup{Title: "Reason codes under a status", Entries: []tuicommon.HelpEntry{
		{Key: "number", Desc: "How many dispatches with the status reported the code. A dispatch with several codes counts under each, so the numbers can add up to more than the dispatches."},
		{Key: malformedLabel, Desc: "Dispatches that reported at least one code in the wrong format."},
		{Key: unknownCodesLabel, Desc: "Dispatches whose codes cannot be told, because the log has no readable answer for the logged status (for example no status was returned, or the run comes from an older digest); not the same as reporting no code."},
	}}
}
