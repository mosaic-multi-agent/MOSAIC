package registry_test

// An external harness takes its injection versions from the module's "injections" answer. The
// reference module reads the files in its own folder, which is the harness folder here.

import (
	"os"
	"path/filepath"
	"testing"

	"mosaic-deploy/internal/domain"
	"mosaic-deploy/internal/harness/registry"
)

func tierOrchestratorDoc(version string) string {
	return "---\nversion: \"" + version + "\"\n---\n" +
		"<OrchestratorHarnessConstraints type=\"managed\">\nbody\n</OrchestratorHarnessConstraints>\n"
}

// resolveExternalInjections builds a root with the reference module and returns the harness
// folder together with the resolved module.
func resolveExternalInjections(t *testing.T, folder string) (string, domain.ExternalHarnessModule) {
	t.Helper()
	root := makeRootWithOpenCodeContent(t)
	addProtocolBinary(t, root, folder, buildProtocolBinaryForRegistry(t))
	dir := writeTierFiles(t, root, folder, tierStr(tierVersionedDoc("3.1.0")), tierStr(tierOrchestratorDoc("4.2.0")))

	reg, err := registry.Discover(registry.Options{MosaicRoot: root, AllowExternal: true})
	if err != nil {
		t.Fatalf("Discover: %v", err)
	}
	m, ok := resolveTier(t, reg, referenceModuleID).(domain.ExternalHarnessModule)
	if !ok {
		t.Fatalf("Resolve(%q) does not return a domain.ExternalHarnessModule", referenceModuleID)
	}
	return dir, m
}

func requireExternalVersions(t *testing.T, m domain.ExternalHarnessModule, shared, orchestrator string) {
	t.Helper()
	if err := m.LoadHarnessText(); err != nil {
		t.Fatalf("LoadHarnessText: %v", err)
	}
	desc := m.Descriptor()
	if desc.InjectionsVersion != shared || desc.OrchestratorInjectionsVersion != orchestrator {
		t.Errorf("versions = %q/%q, want %q/%q",
			desc.InjectionsVersion, desc.OrchestratorInjectionsVersion, shared, orchestrator)
	}
}

func TestExternalInjectionVersions_ComeFromTheModulesAnswer(t *testing.T) {
	_, m := resolveExternalInjections(t, uniqueID(t, "ext-ver"))

	requireExternalVersions(t, m, "3.1.0", "4.2.0")
}

func TestExternalInjectionVersions_EditedFileIsSeenByTheNextRun(t *testing.T) {
	dir, m := resolveExternalInjections(t, uniqueID(t, "ext-edit"))
	requireExternalVersions(t, m, "3.1.0", "4.2.0")
	must(t, os.WriteFile(filepath.Join(dir, "HarnessInjections.md"), []byte(tierVersionedDoc("3.2.0")), 0o644))

	if err := m.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}

	requireExternalVersions(t, m, "3.2.0", "4.2.0")
}
