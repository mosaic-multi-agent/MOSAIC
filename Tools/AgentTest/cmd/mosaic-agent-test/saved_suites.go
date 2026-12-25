package main

// Wiring of the one saved-suite service both frontends are given.

import (
	"context"
	"fmt"
	"path/filepath"

	"mosaic-agent-test/internal/authoring"
	"mosaic-agent-test/internal/domain"
	"mosaic-agent-test/internal/fingerprint"
	"mosaic-agent-test/internal/fixtures"
	"mosaic-agent-test/internal/preflight"
	"mosaic-agent-test/internal/savedsuite"
	"mosaic-agent-test/internal/sideeffects"
	"mosaic-agent-test/internal/suitesession"
	"mosaic-agent-test/internal/workspace"
)

// resolveSavedSuitesFolder returns the absolute folder of the saved suites:
// the flag, else the environment variable, else beside the binary.
func resolveSavedSuitesFolder(args []string, selfDir string) string {
	folder := resolveConfiguredPath(
		args, "--saved-suites", "MOSAIC_AGENT_TEST_SAVED_SUITES",
		filepath.Join(selfDir, "saved-suites"),
	)
	abs, err := filepath.Abs(folder)
	if err != nil {
		return folder
	}
	return abs
}

// savedSuitesFolderOf is the configured folder of the saved suites, or the one
// beside the binary when the configuration names none.
func savedSuitesFolderOf(cfg WiringConfig) string {
	if cfg.SavedSuitesFolder != "" {
		return cfg.SavedSuitesFolder
	}
	return filepath.Join(filepath.Dir(cfg.SelfPath), "saved-suites")
}

// newSessionService builds the saved-suite service over the wired set d.
func newSessionService(d Deps, provenance, folder string) *suitesession.Service {
	return suitesession.New(suitesession.Deps{
		Store: savedsuite.NewStore(folder),
		Fingerprints: fingerprint.New(fingerprint.Options{
			Deployer: func(_, catalogFolder string) (domain.AgentDeployer, error) {
				return d.deployerFor(catalogFolder), nil
			},
			ScratchRoot: d.DeployScratchRoot,
		}),
		Harness:     newSessionHarness(d, provenance),
		Clock:       d.Clock,
		ToolVersion: d.ToolVersion,
	})
}

// newSessionHarness binds a saved suite's configuration to the wired harness.
// New and continued suites of both frontends go through it, so catalogue
// folder and preflight are always resolved the same way.
func newSessionHarness(d Deps, provenance string) suitesession.HarnessFactory {
	return func(c suitesession.HarnessConfig) (suitesession.Harness, error) {
		bundle, err := d.HarnessFactory.Bundle(context.Background(), c.HarnessID)
		if err != nil {
			return suitesession.Harness{}, fmt.Errorf("harness %q: %w", c.HarnessID, err)
		}
		bound, err := d.withFixtureRoot(c.FixtureRoot)
		if err != nil {
			return suitesession.Harness{}, err
		}
		catalog := c.CatalogFolder
		if catalog == "" {
			catalog = d.CatalogFolder
		}
		workspaceRoot := c.WorkspaceRoot
		if workspaceRoot == "" {
			workspaceRoot = d.WorkspaceRoot
		}

		deployer := d.deployerFor(catalog)
		runnerDeps := bound.RunnerDeps(workspace.NewManager(workspaceRoot, d.Clock), c.Progress, bundle)
		runnerDeps.Deploy = deployer
		runnerDeps.CatalogFolder = catalog

		validate := environmentBakedPreflight(bundle.Environment, deployer, d.DeployScratchRoot)
		return suitesession.Harness{
			Runner: testRunnerAdapter{deps: runnerDeps, retention: c.Retention},
			Preflight: func(in preflight.Input) (preflight.Plan, authoring.Report) {
				if in.CatalogFolder == "" {
					in.CatalogFolder = d.CatalogFolder
				}
				in.MosaicRootProvenance = provenance
				in.ResolverFactory = bound.FixtureFactory
				return validate(in)
			},
		}, nil
	}
}

// deployerFor returns the deployer that sources from catalogFolder.
func (d Deps) deployerFor(catalogFolder string) domain.AgentDeployer {
	if catalogFolder == d.CatalogFolder || d.NewDeployer == nil {
		return d.Deploy
	}
	return d.NewDeployer(catalogFolder)
}

// withFixtureRoot returns d with its fixture collaborators bound to root. An
// empty root means no shared root: fixtures are then found only beside the
// documents that reference them, never through the wired root.
func (d Deps) withFixtureRoot(root string) (Deps, error) {
	if root == d.FixtureRoot {
		return d, nil
	}
	// The single-root resolver serves only references without a document
	// folder, so without a shared root there is none.
	var resolver fixtures.Resolver
	if root != "" {
		var err error
		if resolver, err = fixtures.NewResolver(root); err != nil {
			return Deps{}, fmt.Errorf("resolving fixture root %q: %w", root, err)
		}
	}
	factory, err := fixtures.NewResolverFactory(root)
	if err != nil {
		return Deps{}, fmt.Errorf("building resolver factory for %q: %w", root, err)
	}
	d.Fixtures = resolver
	d.FixtureFactory = factory
	d.Effects = sideeffects.NewContextualApplier(factory)
	d.FixtureRoot = root
	return d, nil
}
