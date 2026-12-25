package fingerprint

import (
	"fmt"
	"os"
	"path/filepath"

	"mosaic-agent-test/internal/domain"
	"mosaic-agent-test/internal/fixtures"
	"mosaic-agent-test/internal/preflight"
)

// Test returns the fingerprint of one test: its definition, stub registry, stub
// agent files, referenced fixtures, the workflows it uses and the other agents
// it deploys. A file that cannot be read is an error that names it.
// fixtureRoot is the shared fixture root of the suite; empty: none.
func (f *Fingerprinter) Test(t preflight.ResolvedTest, catalogFolder, fixtureRoot string) (string, error) {
	d := newDigest()
	steps := []func() error{
		func() error { return addTestFiles(d, t) },
		func() error { return f.addFixtures(d, t, fixtureRoot) },
		func() error { return addCatalogContent(d, t.Definition, catalogFolder) },
	}
	for _, step := range steps {
		if err := step(); err != nil {
			return "", fmt.Errorf("fingerprint: test %q: %w", t.Definition.Name, err)
		}
	}
	return d.String(), nil
}

// addTestFiles adds the definition, the stub registry and the stub agent files.
func addTestFiles(d digest, t preflight.ResolvedTest) error {
	if err := addFile(d, "definition", t.Definition.SourcePath); err != nil {
		return err
	}
	if err := addFile(d, "registry", t.Registry.SourcePath); err != nil {
		return err
	}
	definitionDir := filepath.Dir(t.Definition.SourcePath)
	for _, stub := range t.Definition.StubAgents {
		path := filepath.Join(definitionDir, filepath.FromSlash(stub.SourcePath))
		if err := addFile(d, "stub-agent:"+stub.SourcePath, path); err != nil {
			return err
		}
	}
	return nil
}

// addFile adds the content of a file under the given location-free name.
func addFile(d digest, name, path string) error {
	content, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("reading %s: %w", path, err)
	}
	d.add(name, content)
	return nil
}

// addFixtures resolves the references of seed files and stub side effects the
// way pre-flight does: relative to the document that holds them.
func (f *Fingerprinter) addFixtures(d digest, t preflight.ResolvedTest, fixtureRoot string) error {
	factory, err := fixtures.NewResolverFactory(fixtureRoot)
	if err != nil {
		return fmt.Errorf("resolving fixture root %q: %w", fixtureRoot, err)
	}
	var seedRefs, effectRefs []string
	for _, seed := range t.Definition.SeedFiles {
		seedRefs = append(seedRefs, seed.Ref)
	}
	for _, stub := range t.Registry.Stubs {
		for _, effect := range stub.SideEffects {
			effectRefs = append(effectRefs, effect.Ref)
		}
	}
	if err := addRefs(d, "seed-fixture:", factory, filepath.Dir(t.Definition.SourcePath), seedRefs); err != nil {
		return err
	}
	return addRefs(d, "effect-fixture:", factory, filepath.Dir(t.Registry.SourcePath), effectRefs)
}

// addRefs adds the resolved content of every non-empty reference.
func addRefs(d digest, prefix string, factory fixtures.ResolverFactory, documentDir string, refs []string) error {
	resolver, err := factory(documentDir)
	if err != nil {
		return fmt.Errorf("resolving fixtures of %s: %w", documentDir, err)
	}
	for _, ref := range refs {
		if ref == "" {
			continue
		}
		content, err := resolver.Resolve(ref)
		if err != nil {
			return fmt.Errorf("resolving fixture %q: %w", ref, err)
		}
		d.add(prefix+ref, content)
	}
	return nil
}

// usesCatalogAgents reports whether provisioning the test deploys further
// catalogue agents beside its subject.
func usesCatalogAgents(def domain.TestDefinition) bool {
	return def.ProvisioningPath() != domain.ProvisioningStubAgents
}
