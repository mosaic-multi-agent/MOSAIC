package app

import (
	"sync"

	"mosaic-log-analyzer/internal/analysis"
	"mosaic-log-analyzer/internal/domain"
)

// Session holds the aggregated, not-yet-priced state so prices supplied after
// the fact re-price the report from memory. The logs are never re-read.
type Session struct {
	// mu guards aggregate and entered, which an export may replace while the
	// session is read from another goroutine.
	mu        sync.RWMutex
	aggregate domain.Aggregate
	// entered are the display names entered while the tool is open, by run ID.
	entered  domain.RunNames
	table    domain.PricingTable
	settings domain.AnalysisSettings
	source   domain.Source
	// exportFindings are the findings an export carries: log-reading findings
	// attributed to their run folder, plus findings carried inside digests.
	exportFindings []domain.Finding
	// usageIngest is each run's pending-usage state by run id, probed once.
	usageIngest map[string]domain.UsageIngestState
}

// Aggregate exposes the cached pre-pricing aggregate.
func (s *Session) Aggregate() domain.Aggregate {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.aggregate
}

// Table exposes the pricing table the current report was priced with.
func (s *Session) Table() domain.PricingTable { return s.table }

// Reprice applies additional entries and returns a freshly priced report. It
// performs no I/O and does not persist anything; persistence is Service.SavePricing.
func (s *Session) Reprice(entries ...domain.ModelPricing) domain.Report {
	table := s.table
	for _, entry := range entries {
		table = table.With(entry)
	}
	report, _ := analysis.Price(s.Aggregate(), table, s.settings, s.source)
	applyUsageIngest(&report, s.usageIngest)
	return report
}

// Settings exposes the analysis settings loaded for this session.
func (s *Session) Settings() domain.AnalysisSettings { return s.settings }
