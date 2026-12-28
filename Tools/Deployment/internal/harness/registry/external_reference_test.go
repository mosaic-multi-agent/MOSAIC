package registry_test

// The reference module (cmd/harness-opencode-module) discovered through the registry, and the
// helpers that put it, or a stand-in, into a harness folder.

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"

	"mosaic-deploy/internal/domain"
)

// referenceModuleID is the id the reference module reports in its handshake.
const referenceModuleID = "opencode-external"

// makeRootWithOpenCodeContent creates a temp MosaicRoot that contains the harnesses discovery
// directory and the OpenCode injection content, copied from the frozen fixture catalog.
func makeRootWithOpenCodeContent(t *testing.T) string {
	t.Helper()
	root := makeRoot(t)
	content := filepath.Join(root, "Catalog", "HarnessInjections", "OpenCode")
	must(t, os.MkdirAll(content, 0o755))
	copyFrozenInjections(t, content)
	return root
}

func copyFrozenInjections(t *testing.T, dir string) {
	t.Helper()
	source := filepath.Join(findGoModuleRoot_registry(t), "testdata", "frozen-catalog",
		"Catalog", "HarnessInjections", "OpenCode")
	for _, name := range []string{"HarnessInjections.md", "HarnessInjectionsOrchestrator.md"} {
		data, err := os.ReadFile(filepath.Join(source, name))
		if err != nil {
			t.Fatalf("read frozen %s: %v", name, err)
		}
		must(t, os.WriteFile(filepath.Join(dir, name), data, 0o644))
	}
}

// findGoModuleRoot_registry walks up from the test working directory to the directory that
// contains go.mod.
func findGoModuleRoot_registry(t *testing.T) string {
	t.Helper()
	dir, err := filepath.Abs(".")
	if err != nil {
		t.Fatalf("filepath.Abs(.): %v", err)
	}
	for {
		if _, statErr := os.Stat(filepath.Join(dir, "go.mod")); statErr == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatal("could not locate go.mod walking up from the registry test directory")
		}
		dir = parent
	}
}

// buildProtocolBinaryForRegistry builds the reference module into a temp directory.
func buildProtocolBinaryForRegistry(t *testing.T) string {
	t.Helper()
	outBin := filepath.Join(t.TempDir(), "harness-exec")
	if runtime.GOOS == "windows" {
		outBin += ".exe"
	}
	cmd := exec.Command("go", "build", "-o", outBin, "mosaic-deploy/cmd/harness-opencode-module")
	cmd.Dir = findGoModuleRoot_registry(t)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		t.Fatalf("build protocol binary: %v\nstderr: %s", err, stderr.String())
	}
	return outBin
}

// addProtocolBinary creates a harness folder holding the reference module and the injection
// files it reads from its own folder.
func addProtocolBinary(t *testing.T, root, folder, binPath string) {
	t.Helper()
	dir := harnessFolder(root, folder)
	must(t, os.MkdirAll(dir, 0o755))
	execName := "harness-exec"
	if runtime.GOOS == "windows" {
		execName = "harness-exec.exe"
	}
	data, err := os.ReadFile(binPath)
	if err != nil {
		t.Fatalf("read protocol binary %s: %v", binPath, err)
	}
	must(t, os.WriteFile(filepath.Join(dir, execName), data, 0o755))
	copyFrozenInjections(t, dir)
}

func TestDiscover_ReferenceModule_UsableFromItsExecutableAlone(t *testing.T) {
	root := makeRootWithOpenCodeContent(t)
	addProtocolBinary(t, root, "any-folder", buildProtocolBinaryForRegistry(t))

	reg := discoverModules(t, root, true)

	ref := moduleRef(t, reg, "any-folder")
	if ref.ID != referenceModuleID || !ref.Usable || ref.DisplayName != "OpenCode (external)" {
		t.Fatalf("ref = %+v, want the usable reference module", ref)
	}
	m := resolveTier(t, reg, referenceModuleID)
	if m.Ref().Tier != domain.TierExternal || m.Ref().ExecutablePath == "" || m.Descriptor() == nil {
		t.Errorf("Ref() = %+v, want an external module with executable and descriptor", m.Ref())
	}
}
