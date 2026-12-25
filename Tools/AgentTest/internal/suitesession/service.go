package suitesession

import (
	"path/filepath"

	"mosaic-agent-test/internal/authoring"
	"mosaic-agent-test/internal/preflight"
	"mosaic-agent-test/internal/report"
	"mosaic-agent-test/internal/savedsuite"
	"mosaic-agent-test/internal/suite"
)

// Service implements Sessions.
type Service struct{ deps Deps }

var _ Sessions = (*Service)(nil)

// New returns a Service over d.
func New(d Deps) *Service { return &Service{deps: d} }

// Preflight validates a suite the way its run will see it.
func (s *Service) Preflight(in preflight.Input) (preflight.Plan, authoring.Report, error) {
	catalog := in.CatalogFolder
	if in.Overrides.CatalogFolder != nil {
		catalog = *in.Overrides.CatalogFolder
	}
	harness, err := s.deps.Harness(HarnessConfig{
		HarnessID:     in.HarnessID,
		FixtureRoot:   in.FixtureRoot,
		CatalogFolder: catalog,
	})
	if err != nil {
		return preflight.Plan{}, authoring.Report{}, err
	}
	plan, diagnostics := harness.Preflight(in)
	return plan, diagnostics, nil
}

// List returns every saved suite.
func (s *Service) List() ([]savedsuite.Summary, error) { return s.deps.Store.List() }

// Report builds the report of a saved suite.
func (s *Service) Report(id string) (report.Result, error) {
	saved, err := s.deps.Store.Load(id)
	if err != nil {
		return report.Result{}, err
	}
	header := saved.Header
	tests := make([]suite.ReportTest, len(header.Tests))
	for i, t := range header.Tests {
		tests[i] = suite.ReportTest{
			ID:          t.ID,
			NumericID:   t.NumericID,
			Description: t.Description,
			Layer:       t.Layer,
			Policy:      policyOf(t.Settings),
		}
	}
	result := suite.BuildReport(suite.ReportInput{
		SuiteID:       header.SuiteID,
		SavedSuiteID:  header.ID,
		CatalogFolder: header.Inputs.CatalogFolder,
		ToolVersion:   s.deps.ToolVersion,
		StartedAt:     header.StartedAt,
		Tests:         tests,
		Repetitions:   saved.Repetitions,
	})
	result.EffectiveRepetitions = header.Inputs.Repetitions
	return result, nil
}

// Delete removes a saved suite.
func (s *Service) Delete(id string) error { return s.deps.Store.Delete(id) }

// absolute makes path absolute. An empty path stays empty.
func absolute(path string) (string, error) {
	if path == "" {
		return "", nil
	}
	return filepath.Abs(path)
}
