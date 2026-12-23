package screens

import (
	"fmt"

	tuicommon "mosaic-common/tui"
	"mosaic-common/tui/kit/table"

	"mosaic-log-analyzer/internal/domain"
)

// The detail of one level of the reason tree: its own figures and how its returns
// split by status, reporting agent type and model.

// detailLines is every line of the detail of the selected level.
func (p *reasonsPage) detailLines(width int, st Styles) []string {
	rows := p.rows()
	n := rows[clampIndex(p.cursor, len(rows))].node

	out := wrappedLines(st.Subtitle, width, escapeControls(n.Code))
	figure := func(name, value string, labels []string) {
		text := name + ": " + value
		if len(labels) > 0 {
			text += "  " + badgeLabels(labels)
		}
		out = append(out, wrappedLines(st.Body, width, text)...)
	}
	figure("Returns", formatGrouped(int64(n.Returns.Invocations)), nil)
	if p.scope.acrossRuns {
		figure("Runs", formatGrouped(int64(n.Runs)), nil)
	}
	figure("Cost", formatMoneyTotal(st.Currency, n.Returns.Totals.Money), figureLabels(n.Returns))
	figure("Likely rework cost", formatMoneyTotal(st.Currency, n.LikelyRework.Totals.Money), figureLabels(n.LikelyRework))
	out = append(out, noteLines(width, st, reasonReporterNote, reasonHeuristicNote)...)

	section := func(title, nameColumn, countColumn string, cells [][]table.Cell) {
		t := table.Table{Columns: detailColumns(nameColumn, countColumn), Rows: cells, Cursor: table.NoCursor, SortColumn: table.NoSort}
		out = append(out, "", clip(st.Subtitle, width, title))
		out = append(out, renderTableLines(t, width, len(cells), st)...)
	}
	section("Statuses", "status", "returns", statusReasonRows(n.ByStatus, st))
	section("Reported by agent type", "agent type", "returns", agentTypeReasonRows(n.ByAgentType, st))
	section("Reported on model", "model", "requests", modelReasonRows(n.ByModel, st))
	return out
}

// detailColumns lists the columns of a split: the name, its number and cost stay.
func detailColumns(name, count string) []table.Column {
	return []table.Column{
		{Title: name, Flex: true, MinWidth: 10},
		{Title: count, Align: table.AlignRight},
		{Title: "cost", Align: table.AlignRight},
		{Title: "flags", Priority: 1},
	}
}

// splitCells is one row of a split.
func splitCells(name table.Cell, count int, money domain.CategoryMoney, labels []string, st Styles) []table.Cell {
	name.Text = escapeControls(name.Text)
	return []table.Cell{
		name,
		{Text: fmt.Sprint(count)},
		moneyTotalCell(st.Currency, money),
		warningCell(badgeLabels(labels)),
	}
}

func statusReasonRows(groups []domain.StatusGroup, st Styles) [][]table.Cell {
	out := make([][]table.Cell, len(groups))
	for i, g := range groups {
		name := table.Cell{Text: statusName(g), Role: StatusGroupRole(g)}
		out[i] = splitCells(name, g.Figures.Invocations, g.Figures.Totals.Money, figureLabels(g.Figures), st)
	}
	return out
}

func agentTypeReasonRows(types []domain.AgentTypeReturns, st Styles) [][]table.Cell {
	out := make([][]table.Cell, len(types))
	for i, a := range types {
		name := table.Cell{Text: typeLabel(a.AgentType), Role: tuicommon.RoleDataActor}
		out[i] = splitCells(name, a.Figures.Invocations, a.Figures.Totals.Money, figureLabels(a.Figures), st)
	}
	return out
}

func modelReasonRows(models []domain.ModelFigures, st Styles) [][]table.Cell {
	out := make([][]table.Cell, len(models))
	for i, m := range models {
		var unpriced []domain.PricingKey
		if !m.Priced && m.Model != "" {
			unpriced = []domain.PricingKey{{Provider: m.Provider, Model: m.Model}}
		}
		labels := incompleteness(unpriced, m.Totals.AssumedTierCacheWrite, m.Totals.AssumedTiers, 0, 0)
		out[i] = splitCells(table.Cell{Text: modelName(m)}, m.Requests, m.Totals.Money, labels, st)
	}
	return out
}
