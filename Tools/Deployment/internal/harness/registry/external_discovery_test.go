package registry_test

// Discovery of module folders: the executable alone makes a folder an external harness.

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"mosaic-deploy/internal/domain"
	"mosaic-deploy/internal/harness/registry"
)

const notAllowedFlag = "--allow-external"

func TestExternalDiscovery_ExecutableOnly_ListedFromTheHandshake(t *testing.T) {
	root := makeRoot(t)
	dir := addFakeModule(t, root, "some-folder", fakeModule{Harness: newTestFakeHarness(
		"fake-only", "Fake Only", `"experimental": {"reason": "Only agents deploy."}`)})

	reg := discoverModules(t, root, true)

	ref, ok := findRef(reg.List(), "fake-only")
	if !ok {
		t.Fatalf("module not listed under its handshake id: %+v", reg.List())
	}
	if ref.DisplayName != "Fake Only" || ref.Tier != domain.TierExternal || !ref.Usable || ref.UnusableReason != "" {
		t.Errorf("ref = %+v, want a usable external harness named by the handshake", ref)
	}
	if ref.SourcePath != dir || filepath.Dir(ref.ExecutablePath) != dir || !ref.RequiresOptIn {
		t.Errorf("ref = %+v, want source %q, the executable inside it and RequiresOptIn", ref, dir)
	}
	if ref.ExperimentalReason != "Only agents deploy." {
		t.Errorf("ExperimentalReason = %q, want the one of the handshake", ref.ExperimentalReason)
	}
}

func TestExternalDiscovery_ResolvedModuleMatchesTheListedEntry(t *testing.T) {
	root := makeRoot(t)
	addFakeModule(t, root, "some-folder", newTestFakeModule("fake-resolve", "Fake Resolve"))
	reg := discoverModules(t, root, true)

	m, err := reg.Resolve("fake-resolve")

	if err != nil {
		t.Fatalf("Resolve: %v", err)
	}
	ref, _ := findRef(reg.List(), "fake-resolve")
	if m.Ref() != ref {
		t.Errorf("Ref() = %+v, want the listed entry %+v", m.Ref(), ref)
	}
}

// Harness text is requested only by the callers that need it, through LoadHarnessText.
func TestExternalDiscovery_DiscoverAndResolve_SendNoInjectionsRequest(t *testing.T) {
	root := makeRoot(t)
	dir := addFakeModule(t, root, "some-folder", newTestFakeModule("fake-lazy", "Fake Lazy"))
	reg := discoverModules(t, root, true)

	_, err := reg.Resolve("fake-lazy")

	if err != nil {
		t.Fatalf("Resolve: %v", err)
	}
	if n := injectionsRequestCount(t, dir); n != 0 {
		t.Errorf("module received %d injections request(s), want none", n)
	}
}

func TestExternalDiscovery_OtherFilesInTheFolder_ChangeNothing(t *testing.T) {
	const otherYAML = "schema_version: \"1\"\nid: \"from-yaml\"\ndisplay_name: \"From YAML\"\n" +
		"experimental:\n  reason: \"From YAML.\"\n"
	cases := map[string]map[string]string{
		"invalid harness.yaml":       {"harness.yaml": "schema_version: [\n"},
		"harness.yaml with other id": {"harness.yaml": otherYAML},
		"injection files without version": {
			"HarnessInjections.md":             tierNoVersionDoc,
			"HarnessInjectionsOrchestrator.md": tierNoVersionDoc,
		},
		"versioned injection files": {"HarnessInjections.md": tierVersionedDoc("9.9.9")},
	}
	for name, files := range cases {
		t.Run(name, func(t *testing.T) {
			root := makeRoot(t)
			spec := newTestFakeModule("fake-files", "Fake Files")
			spec.Injections = json.RawMessage(`{"HarnessConstraints": {"content": "body", "version": "1.5.0"}}`)
			dir := addFakeModule(t, root, "with-files", spec)
			for file, content := range files {
				must(t, os.WriteFile(filepath.Join(dir, file), []byte(content), 0o644))
			}

			reg := discoverModules(t, root, true)

			refs := externalRefs(reg)
			if len(refs) != 1 || refs[0].ID != "fake-files" || refs[0].DisplayName != "Fake Files" ||
				!refs[0].Usable || refs[0].ExperimentalReason != "" {
				t.Fatalf("external entries = %+v, want only the handshake's harness, usable", refs)
			}
			m, ok := resolveTier(t, reg, "fake-files").(domain.ExternalHarnessModule)
			if !ok {
				t.Fatal("Resolve does not return a domain.ExternalHarnessModule")
			}
			must(t, m.LoadHarnessText())
			desc := m.Descriptor()
			if desc.InjectionsVersion != "1.5.0" || desc.OrchestratorInjectionsVersion != "" {
				t.Errorf("versions = %q/%q, want those of the module's answer only",
					desc.InjectionsVersion, desc.OrchestratorInjectionsVersion)
			}
			if containsRef(reg.List(), "from-yaml") {
				t.Errorf("harness.yaml of a module folder was read: %+v", reg.List())
			}
		})
	}
}

func TestExternalDiscovery_NotAllowed_NeverStartedAndListedUnderFolderName(t *testing.T) {
	root := makeRoot(t)
	dir := addFakeModule(t, root, "not-allowed", newTestFakeModule("fake-gated", "Fake Gated"))

	reg := discoverModules(t, root, false)

	ref := requireUnavailable(t, reg, "not-allowed")
	requireContains(t, ref.UnusableReason, notAllowedFlag)
	if containsRef(reg.List(), "fake-gated") {
		t.Errorf("the handshake id of a module that is not allowed must be unknown: %+v", reg.List())
	}
	if m, err := reg.Resolve("not-allowed"); err == nil || m != nil {
		t.Errorf("Resolve by folder name = (%v, %v), want no module and an error", m, err)
	}
	if n := startCount(t, dir); n != 0 {
		t.Errorf("module started %d time(s), want never", n)
	}
}

func TestExternalDiscovery_NotAllowed_HarnessYAMLIsNotRead(t *testing.T) {
	cases := map[string]string{
		"harness.yaml with other id": "schema_version: \"1\"\nid: \"from-yaml\"\n" +
			"display_name: \"From YAML\"\nexperimental:\n  reason: \"From YAML.\"\n",
		"invalid harness.yaml": "schema_version: [\n",
	}
	for name, content := range cases {
		t.Run(name, func(t *testing.T) {
			root := makeRoot(t)
			dir := addFakeModule(t, root, "not-allowed", newTestFakeModule("fake-gated", "Fake Gated"))
			must(t, os.WriteFile(filepath.Join(dir, "harness.yaml"), []byte(content), 0o644))

			reg := discoverModules(t, root, false)

			ref := requireUnavailable(t, reg, "not-allowed")
			requireContains(t, ref.UnusableReason, notAllowedFlag)
			if containsRef(reg.List(), "from-yaml") || len(externalRefs(reg)) != 1 {
				t.Errorf("harness.yaml of a module folder was read: %+v", reg.List())
			}
			if n := startCount(t, dir); n != 0 {
				t.Errorf("module started %d time(s), want never", n)
			}
		})
	}
}

func TestExternalDiscovery_FolderWithoutExecutable_HandledAsBefore(t *testing.T) {
	root := makeRoot(t)
	addDescriptorOnly(t, root, "plain-descriptor", "Plain")
	must(t, os.MkdirAll(harnessFolder(root, "empty-folder"), 0o755))

	reg := discoverModules(t, root, true)

	ref, ok := findRef(reg.List(), "plain-descriptor")
	if !ok || ref.Tier != domain.TierDescriptor || !ref.Usable {
		t.Errorf("descriptor-only entry = %+v (found=%v), want usable", ref, ok)
	}
	if len(externalRefs(reg)) != 0 || containsRef(reg.List(), "empty-folder") {
		t.Errorf("a folder without executable must not become a harness: %+v", reg.List())
	}
}

func TestExternalDiscovery_ConfigHooksDoNotApplyToModules(t *testing.T) {
	root := makeRoot(t)
	addFakeModule(t, root, "hooked", newTestFakeModule("fake-hooked", "Fake Hooked"))
	addDescriptorOnly(t, root, "hooked-descriptor", "Hooked Descriptor")
	var asked []string
	reg, err := registry.Discover(registry.Options{
		MosaicRoot: root, AllowExternal: true,
		ToolMappings: func(id string, _ []domain.ToolMapping) []domain.ToolMapping {
			asked = append(asked, id)
			return nil
		},
		ModelCatalog: func(id string, _ domain.ModelCatalog) domain.ModelCatalog {
			asked = append(asked, id)
			return domain.ModelCatalog{}
		},
	})
	if err != nil {
		t.Fatalf("Discover: %v", err)
	}
	closeModulesAtEnd(t, reg)

	if !containsRef(reg.List(), "fake-hooked") {
		t.Fatalf("module not listed: %+v", reg.List())
	}
	var sawDescriptor bool
	for _, id := range asked {
		sawDescriptor = sawDescriptor || id == "hooked-descriptor"
		if id == "fake-hooked" {
			t.Error("a configuration hook ran for an external module")
		}
	}
	if !sawDescriptor {
		t.Error("the hooks did not run for the descriptor-only harness")
	}
}
