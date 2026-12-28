package conformance_test

// external_module_helpers_test.go sets up the end-to-end comparison of the installed reference
// module with the built-in OpenCode harness: the two binaries (built once per test run), a
// temporary MOSAIC root with the module installed in its own folder, and helpers that run
// mosaic-deploy and read a workspace. Nothing in this file is a test itself. Everything is
// built from testdata/ and literals; nothing reads the shipped catalog.

import (
	"bytes"
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"testing"
)

const (
	builtinHarnessID  = "opencode"
	externalHarnessID = "opencode-external"

	sharedInjectionFile = "HarnessInjections.md"
	orchInjectionFile   = "HarnessInjectionsOrchestrator.md"

	sharedInjectionText = "Fixture shared constraint."
	orchInjectionText   = "Fixture orchestrator constraint."

	fixtureModel = "anthropic/claude-sonnet-4-6"
)

var (
	e2eBinOnce   sync.Once
	e2eBinDir    string
	e2eDeployBin string
	e2eModuleBin string
	e2eBinErr    error
)

// TestMain removes the shared binary folder after the package's tests ran.
func TestMain(m *testing.M) {
	code := m.Run()
	if e2eBinDir != "" {
		_ = os.RemoveAll(e2eBinDir)
	}
	os.Exit(code)
}

func exeName(base string) string {
	if runtime.GOOS == "windows" {
		return base + ".exe"
	}
	return base
}

// e2eBinaries returns mosaic-deploy and the reference module, each built once per test run.
func e2eBinaries(t *testing.T) (deployBin, moduleBin string) {
	t.Helper()
	moduleRoot := findGoModuleRoot(t)
	e2eBinOnce.Do(func() {
		dir, err := os.MkdirTemp("", "mosaic-e2e-bin-")
		if err != nil {
			e2eBinErr = err
			return
		}
		e2eBinDir = dir
		e2eDeployBin = filepath.Join(dir, exeName("mosaic-deploy"))
		e2eModuleBin = filepath.Join(dir, exeName("harness-exec"))
		for out, pkg := range map[string]string{
			e2eDeployBin: "mosaic-deploy/cmd/mosaic-deploy",
			e2eModuleBin: "mosaic-deploy/cmd/harness-opencode-module",
		} {
			cmd := exec.Command("go", "build", "-o", out, pkg)
			cmd.Dir = moduleRoot
			if output, err := cmd.CombinedOutput(); err != nil {
				e2eBinErr = errors.New("go build " + pkg + ": " + err.Error() + "\n" + string(output))
				return
			}
		}
	})
	if e2eBinErr != nil {
		t.Fatalf("build end-to-end binaries: %v", e2eBinErr)
	}
	return e2eDeployBin, e2eModuleBin
}

func writeFixtureFile(t *testing.T, path string, content []byte) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("create parent of %s: %v", path, err)
	}
	if err := os.WriteFile(path, content, 0o755); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}

func readFixtureFile(t *testing.T, path string) []byte {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	return data
}

// injectionContent is an injection file with one managed block.
func injectionContent(harnessID, version, block, text string) []byte {
	return []byte("---\nversion: \"" + version + "\"\nharness: " + harnessID + "\n---\n\n# Injections\n\n" +
		"<" + block + " type=\"managed\">\n" + text + "\n</" + block + ">\n")
}

// moduleDir is the folder the reference module is installed in.
func moduleDir(root string) string {
	return filepath.Join(root, "MosaicDeploy", "harnesses", externalHarnessID)
}

func catalogInjectionDir(root string) string {
	return filepath.Join(root, "Catalog", "HarnessInjections", "OpenCode")
}

// setOpenCodeInjections writes the same OpenCode injection files to the given folder.
func setOpenCodeInjections(t *testing.T, dir, version, sharedText, orchText string) {
	t.Helper()
	writeFixtureFile(t, filepath.Join(dir, sharedInjectionFile),
		injectionContent(builtinHarnessID, version, "HarnessConstraints", sharedText))
	writeFixtureFile(t, filepath.Join(dir, orchInjectionFile),
		injectionContent(builtinHarnessID, version, "OrchestratorHarnessConstraints", orchText))
}

const e2eWorkerDoc = `---
id: %ID%
version: 1.2.0
name: %NAME%
description: Fixture agent for the harness comparison
role: subagent
model: {model-identifier}
tools: %TOOLS%
recommended_tier: MEDIUM
tier_rationale: fixture
required_skills:
  - lean-tdd
---

<Identity type="core">
# Fixture Agent

Fixture body.
</Identity>

<CommunicationProtocol type="managed">
</CommunicationProtocol>

<HarnessConstraints type="managed">
</HarnessConstraints>
`

const e2eOrchestratorDoc = `---
version: 1.0.0
name: orchestrator
description: Fixture orchestrator for the harness comparison
role: orchestrator
model: {model-identifier}
tools: {tool-permissions}
recommended_tier: ORCHESTRATOR
tier_rationale: fixture
required_skills: []
---

<Identity type="core">
# Orchestrator Agent

Fixture orchestrator body.
</Identity>

<CommunicationProtocol type="managed">
</CommunicationProtocol>

<HarnessConstraints type="managed">
</HarnessConstraints>
<OrchestratorHarnessConstraints type="managed">
</OrchestratorHarnessConstraints>

<AvailableWorkflows type="managed">
</AvailableWorkflows>
`

const e2eHookBundle = `schema_version: "1"
id: fixture-hook
version: 1.0.0
description: Fixture plugin.
placeholder: false
variants:
  opencode:
    supported: true
    files:
      - source: plugin.ts
        target: fixture-hook.ts
      - source: lib/helper.ts
        target: lib/helper.ts
    registration: []
  claude-code:
    supported: true
    files:
      - source: hook.py
        target: fixture-hook.py
    registration: []
`

const e2eBundleDoc = `---
bundle_version: "1.0.0"
blocks:
  - name: "ClosingProcedure:Subagent"
    target: ClosingProcedure
    applies_to: subagent
    specified_in: Development/Designs/AgentTemplateArchitecture.md
---

<ClosingProcedure type="core" name="Subagent">
Follow the closing procedure.
</ClosingProcedure>
`

func e2eWorker(id, name, tools string) []byte {
	return []byte(strings.NewReplacer("%ID%", id, "%NAME%", name, "%TOOLS%", tools).Replace(e2eWorkerDoc))
}

// copyTree copies every file under src to the same relative path under dst.
func copyTree(t *testing.T, src, dst string) {
	t.Helper()
	for rel, content := range snapshotDir(t, src) {
		writeFixtureFile(t, filepath.Join(dst, filepath.FromSlash(rel)), []byte(content))
	}
}

// newExternalModuleRoot returns a temporary MOSAIC root with a deployable catalog and the
// reference module installed with its executable and both injection files. The module's
// injection files and the catalog's OpenCode injection files have the same content.
func newExternalModuleRoot(t *testing.T) string {
	t.Helper()
	_, moduleBin := e2eBinaries(t)
	root := t.TempDir()
	testdata := filepath.Join(findGoModuleRoot(t), "testdata")
	copyTree(t, filepath.Join(testdata, "catalog", "mosaic-root"), root)

	catalog := filepath.Join(root, "Catalog")
	put := func(rel string, content []byte) {
		writeFixtureFile(t, filepath.Join(catalog, filepath.FromSlash(rel)), content)
	}
	put("catalog-identity.yaml", []byte("id: e2e-harness\nname: E2E Harness\nversion: \"1.0.0\"\n"))
	put("CommunicationProtocol.md", readFixtureFile(t,
		filepath.Join(testdata, "frozen-catalog", "Catalog", "CommunicationProtocol.md")))
	put("DeployedSections.md", []byte(e2eBundleDoc))
	for _, name := range []string{sharedInjectionFile, orchInjectionFile} {
		put("HarnessInjections/Claude Code/"+name, readFixtureFile(t,
			filepath.Join(testdata, "frozen-catalog", "Catalog", "HarnessInjections", "Claude Code", name)))
	}
	put("Orchestrator/orchestrator.md", []byte(e2eOrchestratorDoc))
	put("Orchestrator/orchestrator-script.md",
		[]byte(strings.Replace(e2eOrchestratorDoc, "name: orchestrator\n", "name: orchestrator-script\n", 1)))
	put("Subagents/Execution/test-runner.md", e2eWorker("2", "test-runner", "[file_read, terminal]"))
	put("UtilityAgents/fixture-helper.md", e2eWorker("30", "fixture-helper", "[file_read]"))
	put("Subagents/Execution/code-writer.md", e2eWorker("18", "code-writer", "{tool-permissions}"))
	put("Subagents/Planning/plan-designer.md",
		e2eWorker("21", "plan-designer", "[file_read, file_write, file_search]"))
	put("Hooks/fixture-hook/hook.yaml", []byte(e2eHookBundle))
	put("Hooks/fixture-hook/claude-code/hook.py", []byte("print('fixture')\n"))
	put("Hooks/fixture-hook/opencode/plugin.ts", []byte("export default { name: 'fixture' }\n"))
	put("Hooks/fixture-hook/opencode/lib/helper.ts", []byte("export const helper = 'fixture'\n"))

	setOpenCodeInjections(t, catalogInjectionDir(root), "1.0.0", sharedInjectionText, orchInjectionText)
	setOpenCodeInjections(t, moduleDir(root), "1.0.0", sharedInjectionText, orchInjectionText)
	writeFixtureFile(t, filepath.Join(moduleDir(root), exeName("harness-exec")), readFixtureFile(t, moduleBin))
	return root
}

type e2eRun struct {
	Output   string // stdout and stderr
	Stdout   string
	ExitCode int
}

// runDeployTool runs mosaic-deploy against root with external modules allowed.
func runDeployTool(t *testing.T, root string, args ...string) e2eRun {
	t.Helper()
	deployBin, _ := e2eBinaries(t)
	full := append(append([]string{}, args...), "--mosaic-root", root, "--allow-external")
	cmd := exec.Command(deployBin, full...)
	cmd.Dir = root
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err := cmd.Run()
	res := e2eRun{Stdout: stdout.String(), Output: stdout.String() + stderr.String()}
	var exitErr *exec.ExitError
	switch {
	case errors.As(err, &exitErr):
		res.ExitCode = exitErr.ExitCode()
	case err != nil:
		t.Fatalf("run mosaic-deploy %v: %v", args, err)
	}
	return res
}

// mustRunDeployTool fails the test unless the run exits with 0 (done) or 2 (done with notices).
func mustRunDeployTool(t *testing.T, root string, args ...string) e2eRun {
	t.Helper()
	run := runDeployTool(t, root, args...)
	if run.ExitCode != 0 && run.ExitCode != 2 {
		t.Fatalf("mosaic-deploy %v: exit %d\n%s", args, run.ExitCode, run.Output)
	}
	return run
}

// snapshotDir maps the slash-form relative path of every file under dir to its content.
func snapshotDir(t *testing.T, dir string) map[string]string {
	t.Helper()
	out := map[string]string{}
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		rel, err := filepath.Rel(dir, p)
		if err != nil {
			return err
		}
		data, err := os.ReadFile(p)
		out[filepath.ToSlash(rel)] = string(data)
		return err
	})
	if err != nil {
		t.Fatalf("snapshot %s: %v", dir, err)
	}
	return out
}

// withoutRunReports drops the TODO report each run writes under a time-stamped name.
func withoutRunReports(files map[string]string) map[string]string {
	for rel := range files {
		if strings.HasPrefix(rel, "MOSAIC-DEPLOYMENT-TODO-") {
			delete(files, rel)
		}
	}
	return files
}

// deployedFiles is the workspace snapshot without Deploy's own records, which name the
// harness and the time of the run.
func deployedFiles(t *testing.T, ws string) map[string]string {
	t.Helper()
	out := withoutRunReports(snapshotDir(t, ws))
	for rel := range out {
		if strings.HasPrefix(rel, ".mosaic/") {
			delete(out, rel)
		}
	}
	return out
}

func sortedPaths(files map[string]string) []string {
	paths := make([]string, 0, len(files))
	for p := range files {
		paths = append(paths, p)
	}
	sort.Strings(paths)
	return paths
}

// requireSameFiles fails unless both snapshots hold the same paths with identical bytes.
func requireSameFiles(t *testing.T, builtin, external map[string]string) {
	t.Helper()
	b, e := sortedPaths(builtin), sortedPaths(external)
	if strings.Join(b, "\n") != strings.Join(e, "\n") {
		t.Fatalf("different file sets\nbuilt-in:\n%s\nexternal:\n%s", strings.Join(b, "\n"), strings.Join(e, "\n"))
	}
	for _, p := range b {
		if builtin[p] != external[p] {
			t.Errorf("%s differs\n--- built-in ---\n%s\n--- external ---\n%s", p, builtin[p], external[p])
		}
	}
}

// requireContains fails unless the file is present and holds every given text.
func requireContains(t *testing.T, files map[string]string, path string, texts ...string) {
	t.Helper()
	content, ok := files[path]
	if !ok {
		t.Fatalf("%s is missing; files: %v", path, sortedPaths(files))
	}
	for _, text := range texts {
		if !strings.Contains(content, text) {
			t.Errorf("%s does not contain %q:\n%s", path, text, content)
		}
	}
}
