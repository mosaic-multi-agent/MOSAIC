package screens

// The column layout both comparison pages share: a label column followed by one
// column per group, of which as many neighbouring ones show as the width allows.

import (
	"fmt"
	"strings"

	tuicommon "mosaic-common/tui"
	"mosaic-common/tui/kit/textwidth"
)

const (
	gcLabelWidth     = 23 // fits the longest status code and a gap on the detail page
	gcMinColumnWidth = 19 // lets four groups show together at 100 columns
	gcMaxColumnWidth = 32
)

// gcColumns says which group columns show and how wide everything is.
type gcColumns struct {
	label, width        int
	first, count, total int
}

// columns lays out the group columns for the page width.
func (s *GroupCompareScreen) columns(width int) gcColumns {
	total := len(s.cmp.Groups)
	label := min(gcLabelWidth, max(width/2, 0))
	room := max(width-label, 0)
	count := min(total, max(room/gcMinColumnWidth, 1))
	column := 0
	if count > 0 {
		column = min(room/count, gcMaxColumnWidth)
	}
	return gcColumns{
		label: label, width: column,
		first: max(min(s.firstGroup, total-count), 0), count: count, total: total,
	}
}

// gcRow is one row of a page: a label and one cell per group of the comparison.
// A cell may hold several lines. A row without cells is a full-width text.
type gcRow struct {
	label       string
	cells       []string
	section     bool // the label is a section heading
	note        bool // the label is an explanation, wrapped over the full width
	selectable  bool // the row can be highlighted, so it has a marker cell
	highlighted bool
}

// lines draws the row's shown cells. Text too wide for its column continues on
// further lines, so no figure is cut off.
func (c gcColumns) lines(row gcRow, width int, st Styles) []string {
	switch {
	case row.section:
		return []string{st.Subtitle.Render(textwidth.Truncate(row.label, width))}
	case row.note:
		var out []string
		for _, l := range WrapText(row.label, width) {
			out = append(out, st.Muted.Render(l))
		}
		return out
	}
	marker, style := "", st.Body
	if row.selectable {
		marker = " "
	}
	if row.highlighted {
		marker, style = ">", st.Selected
	}
	indent := len(marker)
	columns := [][]string{gcWrap(row.label, c.label-1-indent)}
	height := len(columns[0])
	for i := c.first; i < c.first+c.count && i < len(row.cells); i++ {
		cell := gcWrap(gcGlyphs(row.cells[i]), c.width-1)
		columns = append(columns, cell)
		height = max(height, len(cell))
	}
	out := make([]string, height)
	for n := range out {
		var b strings.Builder
		b.WriteString(marker)
		for i, column := range columns {
			text, room := "", c.width
			if i == 0 {
				room = c.label - indent
			}
			if n < len(column) {
				text = column[n]
			}
			b.WriteString(textwidth.Pad(text, room, false))
		}
		out[n] = style.Render(strings.TrimRight(b.String(), " "))
		marker = textwidth.Pad("", indent, false)
	}
	return out
}

// gcWrap splits text at its line breaks and wraps only the lines that are too
// wide, which keeps the spacing inside the others.
func gcWrap(text string, width int) []string {
	var out []string
	for _, line := range strings.Split(text, "\n") {
		if textwidth.Of(line) <= width {
			out = append(out, line)
			continue
		}
		out = append(out, WrapText(line, width)...)
	}
	return out
}

// gcGlyphs replaces the absent marker in ASCII mode.
func gcGlyphs(text string) string {
	if tuicommon.CurrentRenderMode().Glyphs == tuicommon.GlyphASCII {
		return strings.ReplaceAll(text, AbsentMarker, "-")
	}
	return text
}

// heading is the column heading line: each shown group's number and name, and in
// the label column the shown range when not all groups fit.
func (s *GroupCompareScreen) heading(c gcColumns, st Styles) string {
	shown := ""
	if c.count < c.total {
		shown = fmt.Sprintf("groups %d-%d of %d", c.first+1, c.first+c.count, c.total)
	}
	var b strings.Builder
	b.WriteString(textwidth.Pad(shown, c.label, false))
	for i := c.first; i < c.first+c.count; i++ {
		name := fmt.Sprintf("%d %s", i+1, escapeControls(s.cmp.Groups[i].Name))
		b.WriteString(textwidth.Pad(textwidth.Truncate(name, c.width-1), c.width, false))
	}
	return st.Subtitle.Render(strings.TrimRight(b.String(), " "))
}
