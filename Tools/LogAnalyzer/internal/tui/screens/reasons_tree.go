package screens

import (
	"slices"
	"strings"

	tuicommon "mosaic-common/tui"
	"mosaic-common/tui/kit/table"

	"mosaic-log-analyzer/internal/domain"
)

// The reason tree as a table: one row per level, children below their parent.

// Statements about what the reason figures mean and where they stop being exact.
const (
	reasonReporterNote  = "agent types and models are those that reported the reason, not those whose work was wrong"
	reasonHeuristicNote = "likely rework is a heuristic; " + domain.ReworkLimitNote
	reasonOverlapNote   = "an invocation counts in full under each of its reasons, so costs can add up to more than the total"
)

const (
	reasonTitle       = "reason"
	reasonLevelIndent = "  "
	reasonMinWidth    = 16
	noReasonsInRun    = "No reason codes found in this run."
	noReasonsInAnyRun = "No reason codes found in any run."
)

// reasonRow is one level of the tree and its depth below the first level.
type reasonRow struct {
	node  domain.StatusReason
	depth int
}

// newReasonSortCycle offers the sorts of the tree, returns first.
func newReasonSortCycle() SortCycle {
	return NewSortCycle(SortOrder{SortReturns, true}, SortOrder{SortCost, true},
		SortOrder{SortReworkCost, true}, SortOrder{SortName, false})
}

// reasonName is the last level of a code.
func reasonName(code string) string { return code[strings.LastIndex(code, ".")+1:] }

// reasonRows lists the levels depth first, siblings in the order of the sort.
func reasonRows(nodes []domain.StatusReason, o SortOrder, depth int) []reasonRow {
	order := sortedOrder(len(nodes), o,
		func(i int) string { return reasonName(nodes[i].Code) },
		func(key SortKey, i int) (int64, bool) {
			switch key {
			case SortReturns:
				return int64(nodes[i].Returns.Invocations), true
			case SortCost:
				return moneyNanos(nodes[i].Returns.Totals.Money.Total)
			case SortReworkCost:
				return moneyNanos(nodes[i].LikelyRework.Totals.Money.Total)
			}
			return 0, false
		})
	var out []reasonRow
	for _, i := range order {
		out = append(out, reasonRow{node: nodes[i], depth: depth})
		out = append(out, reasonRows(nodes[i].Children, o, depth+1)...)
	}
	return out
}

// rows are the rows of the tree in the active order.
func (p *reasonsPage) rows() []reasonRow {
	if p.scope.emptyLine != "" {
		return nil
	}
	return reasonRows(p.figures.Tree, p.sort.Active(), 0)
}

// reasonColumns lists the columns: the reason, its returns, runs and cost stay;
// flags are dropped first, then the likely rework cost.
func reasonColumns(acrossRuns bool) []table.Column {
	right := table.AlignRight
	cols := []table.Column{
		{Title: reasonTitle, Flex: true, MinWidth: reasonMinWidth},
		{Title: "returns", Align: right},
	}
	if acrossRuns {
		cols = append(cols, table.Column{Title: "runs", Align: right})
	}
	return append(cols,
		table.Column{Title: "cost", Align: right},
		table.Column{Title: "likely rework cost", Align: right, Priority: 1},
		table.Column{Title: "flags", Priority: 2})
}

// reasonSortColumn is the title of the column that shows the sort key.
func reasonSortColumn(cols []table.Column, key SortKey) int {
	title := string(key)
	switch key {
	case SortName:
		title = reasonTitle
	case SortReworkCost:
		title = "likely rework cost"
	}
	i := slices.IndexFunc(cols, func(c table.Column) bool { return c.Title == title })
	if i < 0 {
		return table.NoSort
	}
	return i
}

// reasonFlags are the incompleteness labels of the returns and of their likely
// rework, each label once.
func reasonFlags(n domain.StatusReason) []string {
	var out []string
	for _, f := range []domain.GroupFigures{n.Returns, n.LikelyRework} {
		for _, label := range figureLabels(f) {
			if !slices.Contains(out, label) {
				out = append(out, label)
			}
		}
	}
	return out
}

// figureLabels are the incompleteness labels of one set of figures.
func figureLabels(f domain.GroupFigures) []string {
	return incompleteness(f.UnpricedModels, f.Totals.AssumedTierCacheWrite, f.Totals.AssumedTiers, f.MissingUsage, f.Open)
}

// reasonTable is the tree as a table with the cursor on the given row.
func reasonTable(rows []reasonRow, acrossRuns bool, o SortOrder, cursor int, st Styles) table.Table {
	cols := reasonColumns(acrossRuns)
	cells := make([][]table.Cell, len(rows))
	for i, r := range rows {
		n := r.node
		row := []table.Cell{
			{Text: strings.Repeat(reasonLevelIndent, r.depth) + escapeControls(reasonName(n.Code)), Role: tuicommon.RoleDataActor},
			{Text: formatGrouped(int64(n.Returns.Invocations))},
		}
		if acrossRuns {
			row = append(row, table.Cell{Text: formatGrouped(int64(n.Runs))})
		}
		cells[i] = append(row,
			moneyTotalCell(st.Currency, n.Returns.Totals.Money),
			moneyTotalCell(st.Currency, n.LikelyRework.Totals.Money),
			warningCell(badgeLabels(reasonFlags(n))))
	}
	return table.Table{Columns: cols, Rows: cells, Cursor: cursor, SortColumn: reasonSortColumn(cols, o.Key), SortDesc: o.Desc}
}

// treePage is every line of the tree page and where the cursor is in it.
type treePage struct {
	lines      []string
	cursorLine int
	rowCount   int
}

// treePage renders the statements, the tree and the parts outside it.
func (p *reasonsPage) treePage(width int, st Styles) treePage {
	if p.scope.emptyLine != "" {
		return treePage{lines: []string{clip(st.Body, width, p.scope.emptyLine)}}
	}
	rows := p.rows()
	p.cursor = clampIndex(p.cursor, len(rows))
	if len(rows) == 0 {
		line := noReasonsInRun
		if p.scope.acrossRuns {
			line = noReasonsInAnyRun
		}
		lines := []string{clip(st.Body, width, line)}
		return treePage{lines: append(lines, p.outsideLines(width, st)...)}
	}
	lines := noteLines(width, st, reasonReporterNote, reasonHeuristicNote, reasonOverlapNote)
	lines = append(lines, "")
	drawn := renderTableLines(reasonTable(rows, p.scope.acrossRuns, p.sort.Active(), p.cursor, st), width, len(rows), st)
	cursorLine := len(lines) + len(drawn) - len(rows) + p.cursor
	lines = append(lines, drawn...)
	if p.figures.WithoutCode.Figures.Invocations > 0 {
		lines = append(lines, withoutCodeLines(p.figures.WithoutCode, width, st)...)
	}
	lines = append(lines, p.outsideLines(width, st)...)
	return treePage{lines: lines, cursorLine: cursorLine, rowCount: len(rows)}
}

// noteLines wraps each statement to the width.
func noteLines(width int, st Styles, notes ...string) []string {
	var out []string
	for _, note := range notes {
		for _, l := range strings.Split(tuicommon.Wrap(note, width), "\n") {
			out = append(out, st.Muted.Render(l))
		}
	}
	return out
}
