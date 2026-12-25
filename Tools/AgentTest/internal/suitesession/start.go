package suitesession

import (
	"context"
	"fmt"

	"mosaic-agent-test/internal/domain"
	"mosaic-agent-test/internal/preflight"
	"mosaic-agent-test/internal/savedsuite"
	"mosaic-agent-test/internal/suite"
	"mosaic-agent-test/internal/suitecheck"
)

// Start saves all suites and returns them as a queue.
func (s *Service) Start(ctx context.Context, suites []NewSuite) (Queue, error) {
	headers := make([]savedsuite.Header, len(suites))
	for i, ns := range suites {
		header, err := s.newHeader(ctx, ns)
		if err != nil {
			return nil, fmt.Errorf("suitesession: preparing suite %q: %w", ns.Plan.Suite.ID, err)
		}
		headers[i] = header
	}
	handles, err := s.deps.Store.Create(headers)
	if err != nil {
		return nil, err
	}
	entries := make([]queueEntry, len(handles))
	for i, handle := range handles {
		entries[i] = queueEntry{handle: handle, plan: suites[i].Plan}
	}
	return &queue{service: s, entries: entries}, nil
}

// newHeader is what gets saved of a suite before its first run.
func (s *Service) newHeader(ctx context.Context, ns NewSuite) (savedsuite.Header, error) {
	inputs, workspace, err := savedInputs(ns)
	if err != nil {
		return savedsuite.Header{}, err
	}
	block := withBlockDefaults(ns.Block)
	if err := block.Validate(); err != nil {
		return savedsuite.Header{}, err
	}
	bound := ns.MaxConcurrentRuns
	if bound <= 0 {
		bound = suite.DefaultMaxConcurrentRuns
	}
	agents, err := s.deps.Fingerprints.Agents(ctx, ns.Input.HarnessID, inputs.CatalogFolder, ns.Plan.Tests)
	if err != nil {
		return savedsuite.Header{}, err
	}
	tests := make([]savedsuite.TestPlan, len(ns.Plan.Tests))
	for i, t := range ns.Plan.Tests {
		print, err := s.deps.Fingerprints.Test(t, inputs.CatalogFolder, inputs.FixtureRoot)
		if err != nil {
			return savedsuite.Header{}, err
		}
		tests[i] = testPlan(t, print)
	}
	return savedsuite.Header{
		SuiteID:   ns.Plan.Suite.ID,
		StartedAt: s.deps.Clock.Now(),
		Subject: suitecheck.Subject{
			Agents:    agents,
			Model:     ns.Input.Overrides.SubjectModel,
			HarnessID: ns.Input.HarnessID,
		},
		Tests:             tests,
		Inputs:            inputs,
		WorkspaceRoot:     workspace,
		Retention:         ns.Retention,
		MaxConcurrentRuns: bound,
		Block:             block,
	}, nil
}

// savedInputs returns the inputs and workspace root with absolute paths.
func savedInputs(ns NewSuite) (savedsuite.Inputs, string, error) {
	catalog := ns.Plan.CatalogFolder
	if catalog == "" {
		catalog = ns.Input.CatalogFolder
	}
	paths := []string{ns.Input.SuitePath, ns.Input.FixtureRoot, catalog, ns.WorkspaceRoot}
	for i, path := range paths {
		abs, err := absolute(path)
		if err != nil {
			return savedsuite.Inputs{}, "", fmt.Errorf("resolving %q: %w", path, err)
		}
		paths[i] = abs
	}
	overrides := ns.Input.Overrides
	return savedsuite.Inputs{
		SuitePath:     paths[0],
		FixtureRoot:   paths[1],
		CatalogFolder: paths[2],
		Timeout:       overrides.Timeout,
		TurnLimit:     overrides.TurnLimit,
		Repetitions:   overrides.Repetitions,
		TestIDs:       overrides.TestIDs,
	}, paths[3], nil
}

func withBlockDefaults(b domain.BlockSettings) domain.BlockSettings {
	d := domain.DefaultBlockSettings()
	if b.FailedLaunches == 0 {
		b.FailedLaunches = d.FailedLaunches
	}
	if b.LongestWait == 0 {
		b.LongestWait = d.LongestWait
	}
	if b.Tries == 0 {
		b.Tries = d.Tries
	}
	return b
}

// policyOf is the repetition policy of settings, with its defaults applied.
func policyOf(settings domain.RunSettings) domain.RepetitionPolicy {
	policy := domain.RepetitionPolicy{Repetitions: 1, PassRate: 1.0}
	if settings.Repetitions != nil {
		policy.Repetitions = *settings.Repetitions
	}
	if settings.PassRate != nil {
		policy.PassRate = *settings.PassRate
	}
	return policy
}

// testPlan is what is saved of one resolved test. Repetitions and pass rate
// are always set, so a later change of a default does not reach it.
func testPlan(t preflight.ResolvedTest, print string) savedsuite.TestPlan {
	policy := policyOf(t.Settings)
	settings := t.Settings
	settings.Repetitions = &policy.Repetitions
	settings.PassRate = &policy.PassRate
	return savedsuite.TestPlan{
		Test: suitecheck.Test{
			ID:          t.Definition.Name,
			Version:     t.Definition.Version,
			Fingerprint: print,
			Repetitions: policy.Repetitions,
		},
		NumericID:   t.Definition.NumericID,
		Description: t.Definition.Description,
		Layer:       t.Definition.Layer,
		Settings:    settings,
	}
}
