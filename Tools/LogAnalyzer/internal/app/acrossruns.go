package app

import (
	"mosaic-log-analyzer/internal/analysis"
	"mosaic-log-analyzer/internal/domain"
)

// AcrossRuns is analysis.SelectAcrossRuns with the session's current prices and
// settings.
func (s *Session) AcrossRuns(r domain.Report, runIDs []string) domain.AcrossRuns {
	return analysis.SelectAcrossRuns(r, runIDs, s.Table(), s.Settings())
}
