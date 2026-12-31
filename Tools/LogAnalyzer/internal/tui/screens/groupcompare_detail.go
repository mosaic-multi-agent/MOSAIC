package screens

// The detail page of the group comparison: all figures of one agent type, one
// column per group.

import (
	"fmt"
	"strings"

	"mosaic-log-analyzer/internal/domain"
)

// detailBody is the column heading followed by the visible part of the figures.
func (s *GroupCompareScreen) detailBody(width, height int) ([]string, Window, int) {
	return s.scrolledBody(s.detailRows(s.cmp.Types[s.cursor]), &s.detailOffset, width, height)
}

// scrolledBody is the column heading above the rows visible from offset, which
// it clamps to the content. The window and total are in body lines, for the
// scroll hint.
func (s *GroupCompareScreen) scrolledBody(rows []gcRow, offset *int, width, height int) ([]string, Window, int) {
	cols := s.columns(width)
	head := []string{s.heading(cols, s.styles)}
	var lines []string
	for _, row := range rows {
		lines = append(lines, cols.lines(row, width, s.styles)...)
	}
	w := ScrollWindow(*offset, -1, len(lines), max(height-len(head), 0))
	*offset = w.Offset
	return append(head, lines[w.Offset:w.End()]...), w, len(lines)
}

// detailRows are all rows of one agent type's page.
func (s *GroupCompareScreen) detailRows(t domain.ComparedAgentType) []gcRow {
	rows := s.sizeRows(t)
	rows = append(rows, statusRows(t)...)
	rows = append(rows, s.tokenRows(t)...)
	rows = append(rows, s.costRows(t)...)
	rows = append(rows, s.reworkRows(t)...)
	rows = append(rows, gcRow{label: "Models", section: true})
	return append(rows, typeRow(t, "models", modelsCell))
}

// typeRow is a row whose cells come from the type's figures in each group; a
// group without the type reads as missing.
func typeRow(t domain.ComparedAgentType, label string, cell func(domain.AgentTypeInGroup) string) gcRow {
	cells := make([]string, len(t.Groups))
	for i, g := range t.Groups {
		if !g.Present {
			cells[i] = gcMissing
			continue
		}
		cells[i] = cell(g)
	}
	return gcRow{label: label, cells: cells}
}

func (s *GroupCompareScreen) sizeRows(t domain.ComparedAgentType) []gcRow {
	runs := typeRow(t, "runs", func(g domain.AgentTypeInGroup) string { return gcCount(g.Figures.Runs) })
	for i, g := range t.Groups {
		if g.Present {
			runs.cells[i] += " of " + gcCount(s.cmp.Groups[i].Runs)
		}
	}
	rows := []gcRow{runs}
	if s.anyProvisional() {
		cells := make([]string, len(s.cmp.Groups))
		for i, g := range s.cmp.Groups {
			cells[i] = gcCount(g.ProvisionalRuns)
		}
		rows = append(rows, gcRow{label: ProvisionalLabel, cells: cells})
	}
	return append(rows, typeRow(t, "dispatches", func(g domain.AgentTypeInGroup) string {
		return formatGrouped(int64(g.Figures.Figures.Invocations))
	}))
}

func (s *GroupCompareScreen) anyProvisional() bool {
	for _, g := range s.cmp.Groups {
		if g.ProvisionalRuns > 0 {
			return true
		}
	}
	return false
}

// statusRows are each returned status with its spread over the single runs, then
// the dispatches without a status.
func statusRows(t domain.ComparedAgentType) []gcRow {
	rows := []gcRow{{label: "Returned statuses", section: true}, {label: gcSpreadNote, note: true}}
	for n, code := range t.StatusCodes {
		rows = append(rows, typeRow(t, escapeControls(code), func(g domain.AgentTypeInGroup) string {
			o := g.Figures.Statuses
			return formatGrouped(int64(o.Count(code))) + "  " + gcShare(o.Share(code))
		}))
		spread := typeRow(t, "", func(g domain.AgentTypeInGroup) string { return spreadCell(g.Spreads[n]) })
		for i, g := range t.Groups {
			if !g.Present {
				spread.cells[i] = ""
			}
		}
		rows = append(rows, spread)
	}
	return append(rows,
		typeRow(t, NoStatusLabel, func(g domain.AgentTypeInGroup) string {
			return formatGrouped(int64(g.Figures.Statuses.NoStatus))
		}),
		typeRow(t, OpenLabel, func(g domain.AgentTypeInGroup) string {
			return formatGrouped(int64(g.Figures.Statuses.Open))
		}))
}

// spreadCell is "lowest/median/highest n=runs"; without a covered run there are
// no shares to show.
func spreadCell(s domain.StatusSpread) string {
	if s.Runs == 0 {
		return AbsentMarker + " n=0"
	}
	return fmt.Sprintf("%s/%s/%s n=%d", gcShare(s.Lowest), gcShare(s.Median), gcShare(s.Highest), s.Runs)
}

// averageTokens is a token average rounded to whole tokens.
func averageTokens(r domain.Ratio) string {
	if r.Denominator <= 0 {
		return AbsentMarker
	}
	return formatGrouped((r.Numerator + r.Denominator/2) / r.Denominator)
}

// tokenAverageRow is a row of token averages. A group without any known token
// total has no average either, though its ratio then counts as zero tokens.
func tokenAverageRow(t domain.ComparedAgentType, label string, average func(domain.AgentTypeInGroup) domain.Ratio) gcRow {
	return typeRow(t, label, func(g domain.AgentTypeInGroup) string {
		if _, known := tokenSum(g.Figures.Figures.Totals.Tokens).Value(); !known {
			return AbsentMarker
		}
		return averageTokens(average(g))
	})
}

func (s *GroupCompareScreen) tokenRows(t domain.ComparedAgentType) []gcRow {
	rows := []gcRow{
		{label: "Tokens", section: true},
		typeRow(t, "total", func(g domain.AgentTypeInGroup) string {
			return FormatTokens(tokenSum(g.Figures.Figures.Totals.Tokens))
		}),
		tokenAverageRow(t, "per run", func(g domain.AgentTypeInGroup) domain.Ratio { return g.Figures.PerRunTokens }),
		tokenAverageRow(t, "per dispatch", func(g domain.AgentTypeInGroup) domain.Ratio { return g.PerDispatchTokens }),
	}
	for _, g := range t.Groups {
		if g.Present && g.Figures.Figures.MissingUsage > 0 {
			return append(rows, typeRow(t, MissingUsageLabel, func(g domain.AgentTypeInGroup) string {
				return formatGrouped(int64(g.Figures.Figures.MissingUsage))
			}))
		}
	}
	return rows
}

func (s *GroupCompareScreen) costRows(t domain.ComparedAgentType) []gcRow {
	cur := s.styles.Currency
	average := func(m domain.MoneyStats) string { return moneyCell(cur, m.Average, m.Complete).Text }
	rows := []gcRow{
		{label: "Cost", section: true},
		typeRow(t, "total", func(g domain.AgentTypeInGroup) string {
			return formatMoneyTotal(cur, g.Figures.Figures.Totals.Money)
		}),
		typeRow(t, "per run", func(g domain.AgentTypeInGroup) string { return average(g.Figures.PerRunMoney) }),
		typeRow(t, "per dispatch", func(g domain.AgentTypeInGroup) string { return average(g.PerDispatchMoney) }),
	}
	return append(rows, costNoteRows(t)...)
}

// costNoteRows name what makes a cost incomplete or estimated, when anything does.
func costNoteRows(t domain.ComparedAgentType) []gcRow {
	var unpriced, assumed bool
	for _, g := range t.Groups {
		unpriced = unpriced || len(g.Figures.Figures.UnpricedModels) > 0
		assumed = assumed || g.Figures.Figures.Totals.AssumedTierCacheWrite > 0
	}
	var rows []gcRow
	if unpriced {
		rows = append(rows, typeRow(t, UnpricedMarker+" models", func(g domain.AgentTypeInGroup) string {
			var names []string
			for _, m := range g.Figures.Figures.UnpricedModels {
				names = append(names, escapeControls(m.String()))
			}
			return strings.Join(names, "\n")
		}))
	}
	if assumed {
		rows = append(rows, typeRow(t, "assumed tier", func(g domain.AgentTypeInGroup) string {
			totals := g.Figures.Figures.Totals
			return FormatAssumedTier(totals.AssumedTierCacheWrite, totals.AssumedTiers)
		}))
	}
	return rows
}

func (s *GroupCompareScreen) reworkRows(t domain.ComparedAgentType) []gcRow {
	cur := s.styles.Currency
	return []gcRow{
		{label: "Likely rework (estimate)", section: true},
		typeRow(t, "amount", func(g domain.AgentTypeInGroup) string {
			f := g.LikelyRework.Figures
			if f.Invocations == 0 {
				return FormatMoney(cur, domain.MoneyValue{State: domain.MoneyKnown})
			}
			return formatMoneyTotal(cur, f.Totals.Money)
		}),
		typeRow(t, "of subagent cost", func(g domain.AgentTypeInGroup) string {
			r := g.LikelyRework
			text := gcShare(r.Share)
			if r.Share.Denominator > 0 && !r.Complete {
				text += " (partial)"
			}
			return text
		}),
		{label: gcReworkNote, note: true},
		{label: domain.ReworkLimitNote, note: true},
	}
}

// modelsCell lists the models, one per line.
func modelsCell(g domain.AgentTypeInGroup) string {
	if len(g.Models) == 0 {
		return AbsentMarker
	}
	names := make([]string, len(g.Models))
	for i, m := range g.Models {
		names[i] = escapeControls(string(m))
	}
	return strings.Join(names, "\n")
}
