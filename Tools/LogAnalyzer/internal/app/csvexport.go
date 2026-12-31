package app

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"strings"
	"time"

	"mosaic-log-analyzer/internal/domain"
)

// CSVExportRequest parameterises a CSV export of subagent dispatches.
type CSVExportRequest struct {
	Report    domain.Report
	RunIDs    []string          // empty = all named runs; ignored when Groups is set
	Groups    []domain.RunGroup // non-empty = rows once per group
	OutPath   string            // must satisfy domain.IsCSVFileName
	Overwrite bool
}

// CSVExportStatus is the coarse result of a CSV export.
type CSVExportStatus uint8

const (
	CSVExportWritten     CSVExportStatus = iota // file written
	CSVExportFileExists                         // nothing written
	CSVExportInvalidPath                        // nothing written
)

// CSVExportResult reports what a CSV export did.
type CSVExportResult struct {
	Status  CSVExportStatus
	OutPath string
	Rows    int // data rows written; 0 unless Written
	Runs    int // distinct runs covered; 0 unless Written
}

// ExportCSV writes one row per subagent dispatch of the covered runs through
// Deps.CSVFiles. It returns an error only for a nil writer, a cancelled ctx or a
// write failure other than domain.ErrCSVFileExists.
func (s *Service) ExportCSV(ctx context.Context, req CSVExportRequest) (CSVExportResult, error) {
	if err := ctx.Err(); err != nil {
		return CSVExportResult{}, err
	}
	res := CSVExportResult{OutPath: req.OutPath}
	if !domain.IsCSVFileName(req.OutPath) {
		res.Status = CSVExportInvalidPath
		return res, nil
	}
	if s.deps.CSVFiles == nil {
		return CSVExportResult{}, errors.New("export CSV: no CSV file writer configured")
	}
	table, runs := dispatchTable(req)
	err := s.deps.CSVFiles.WriteCSV(ctx, req.OutPath, table, req.Overwrite)
	switch {
	case errors.Is(err, domain.ErrCSVFileExists):
		res.Status = CSVExportFileExists
		return res, nil
	case err != nil:
		return CSVExportResult{}, err
	}
	res.Status = CSVExportWritten
	res.Rows = len(table.Rows)
	res.Runs = runs
	return res, nil
}

// dispatchColumns is the header of the export; dispatchCells follows its order.
var dispatchColumns = []string{
	"run_id", "display_name", "group", "agent_type", "instance", "model", "state",
	"status", "status_reason_codes", "start_time_utc", "duration_seconds",
	"cost", "cost_state", "currency",
	"input_tokens", "cache_read_tokens", "cache_write_tokens",
	"cache_write_5m_tokens", "cache_write_1h_tokens", "output_tokens", "reasoning_tokens",
}

// dispatchTable builds the rows of the request and counts the distinct runs they
// cover, runs without any dispatch included.
func dispatchTable(req CSVExportRequest) (domain.CSVTable, int) {
	table := domain.CSVTable{Header: slices.Clone(dispatchColumns)}
	currency := req.Report.Currency
	if currency == "" {
		currency = domain.DefaultCurrency
	}
	covered := map[string]bool{}
	addRuns := func(group string, include func(id string) bool) {
		for _, run := range req.Report.Runs {
			if !include(run.Run.ID) {
				continue
			}
			covered[run.Run.ID] = true
			for _, byType := range run.ByAgentType {
				for _, d := range byType.Dispatches {
					table.Rows = append(table.Rows, dispatchCells(run, group, byType.AgentType, currency, d))
				}
			}
		}
	}

	if len(req.Groups) > 0 {
		for _, g := range req.Groups {
			addRuns(g.Name, func(id string) bool { return slices.Contains(g.RunIDs, id) })
		}
	} else {
		addRuns("", func(id string) bool {
			return len(req.RunIDs) == 0 || slices.Contains(req.RunIDs, id)
		})
	}
	return table, len(covered)
}

// dispatchCells renders one dispatch. Only identifiers, codes and figures go in,
// never text taken from a response or a tool; an unknown value stays empty.
func dispatchCells(run domain.RunReport, group, agentType string, currency domain.CurrencyCode, d domain.Dispatch) []string {
	inv := d.Invocation
	state, status, reasons := "open", "", ""
	if inv.State == domain.InvocationClosed {
		state, status, reasons = "closed", inv.StatusCode, reasonCodesCell(inv.ReasonCodes)
	}
	start := ""
	if !inv.StartedAt.IsZero() {
		start = inv.StartedAt.UTC().Format(time.DateTime)
	}
	cost, costState := costCells(d.Totals.Money)
	tokens := d.Totals.Tokens
	return []string{
		run.Run.ID, run.DisplayName, group, agentType, string(inv.Actor.Instance), modelsCell(d),
		state, status, reasons, start, durationCell(inv),
		cost, costState, string(currency),
		tokenCell(tokens.Input), tokenCell(tokens.CacheRead), tokenCell(tokens.CacheCreation),
		tokenCell(tokens.CacheCreation5m), tokenCell(tokens.CacheCreation1h),
		tokenCell(tokens.Output), tokenCell(tokens.Reasoning),
	}
}

// modelsCell lists the models of the dispatch's usage, falling back to the model
// its end reported.
func modelsCell(d domain.Dispatch) string {
	if len(d.Models) == 0 {
		return string(d.Invocation.Model)
	}
	models := make([]string, len(d.Models))
	for i, m := range d.Models {
		models[i] = string(m)
	}
	slices.Sort(models)
	return strings.Join(models, ";")
}

// reasonCodesCell tells unknown (empty), no code ("none") and codes apart. Badly
// formatted values appear only as the word "malformed".
func reasonCodesCell(c domain.StatusReasonCodes) string {
	switch {
	case !c.IsKnown():
		return ""
	case c.IsWithoutCode():
		return "none"
	}
	parts := c.Codes()
	if c.MalformedCount() > 0 {
		parts = append(parts, "malformed")
	}
	return strings.Join(parts, ";")
}

// durationCell is the duration in seconds with at most three decimals.
func durationCell(inv domain.Invocation) string {
	d, ok := inv.Duration()
	if !ok {
		return ""
	}
	seconds := float64(d.Round(time.Millisecond).Milliseconds()) / 1000
	return strconv.FormatFloat(seconds, 'f', -1, 64)
}

// costCells returns the known amount, if any, and how complete it is.
func costCells(m domain.CategoryMoney) (cost, state string) {
	switch m.Total.State {
	case domain.MoneyKnown:
		if !m.Complete {
			return m.Total.Amount.String(), "partial"
		}
		return m.Total.Amount.String(), "complete"
	case domain.MoneyUnpriced:
		return "", "unpriced"
	default:
		return "", "no_usage"
	}
}

func tokenCell(t domain.TokenCount) string {
	v, ok := t.Value()
	if !ok {
		return ""
	}
	return strconv.FormatInt(v, 10)
}
