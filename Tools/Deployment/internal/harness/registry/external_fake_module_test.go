package registry_test

// A scripted module written from the protocol document. The test binary acts as the module when
// fakeModuleDirEnv is set: it answers from module.json in that folder and records each start,
// each injections request and each orderly stop.

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"mosaic-deploy/internal/domain"
	"mosaic-deploy/internal/harness/registry"
)

const fakeModuleDirEnv = "MOSAIC_TEST_REGISTRY_MODULE_DIR"

const injectionsLog = "injections.log"

// fakeModule describes the answers of one scripted module.
type fakeModule struct {
	Harness         json.RawMessage `json:"harness,omitempty"`
	HandshakeError  string          `json:"handshake_error,omitempty"`
	ResponseVersion string          `json:"response_version,omitempty"`
	Injections      json.RawMessage `json:"injections,omitempty"`
}

// init turns the test binary into the scripted module before the tests run.
func init() {
	if dir := os.Getenv(fakeModuleDirEnv); dir != "" {
		runFakeModule(dir)
		os.Exit(0)
	}
}

func runFakeModule(dir string) {
	var spec fakeModule
	data, err := os.ReadFile(filepath.Join(dir, "module.json"))
	if err != nil || json.Unmarshal(data, &spec) != nil {
		os.Exit(99)
	}
	time.AfterFunc(90*time.Second, func() { os.Exit(98) })
	recordEvent(dir, "starts.log")

	in := bufio.NewScanner(os.Stdin)
	in.Buffer(make([]byte, 1<<20), 1<<20)
	for in.Scan() {
		var req map[string]any
		if json.Unmarshal(in.Bytes(), &req) != nil {
			continue
		}
		_ = json.NewEncoder(os.Stdout).Encode(spec.answer(req))
	}
	recordEvent(dir, "stops.log")
}

func (spec fakeModule) answer(req map[string]any) map[string]any {
	out := map[string]any{"protocol": "3.0", "id": req["id"]}
	if spec.ResponseVersion != "" {
		out["protocol"] = spec.ResponseVersion
	}
	switch {
	case req["method"] == "handshake" && spec.HandshakeError != "":
		out["error"] = map[string]string{"code": "internal", "message": spec.HandshakeError}
	case req["method"] == "handshake":
		out["result"] = map[string]any{"harness": spec.Harness}
	case req["method"] == "injections":
		recordEvent(os.Getenv(fakeModuleDirEnv), injectionsLog)
		injections := spec.Injections
		if injections == nil {
			injections = json.RawMessage(`{}`)
		}
		out["result"] = map[string]any{"injections": injections}
	default:
		out["error"] = map[string]string{"code": "unsupported_method", "message": "unknown method"}
	}
	return out
}

func recordEvent(dir, name string) {
	f, err := os.OpenFile(filepath.Join(dir, name), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		os.Exit(97)
	}
	defer f.Close()
	fmt.Fprintln(f, "x")
}

// newTestFakeHarness is a valid handshake description. extra, when not empty, is a further JSON
// member such as `"experimental": {...}`.
func newTestFakeHarness(id, displayName, extra string) json.RawMessage {
	if extra != "" {
		extra = ", " + extra
	}
	return json.RawMessage(fmt.Sprintf(`{"schema_version": "1", "id": %q, "display_name": %q,
		"tools": {"shape": "list"},
		"paths": {
			"agents": {"supported": true, "project": ".fake/agents"},
			"skills": {"supported": true, "project": ".fake/skills"},
			"hooks": {"supported": true, "project": ".fake/plugins"}
		}%s}`, id, displayName, extra))
}

// newTestFakeModule is a working module reporting id and displayName.
func newTestFakeModule(id, displayName string) fakeModule {
	return fakeModule{Harness: newTestFakeHarness(id, displayName, "")}
}

func harnessFolder(root, folder string) string {
	return filepath.Join(root, "MosaicDeploy", "harnesses", folder)
}

// writeModuleExecutable writes the module executable of a harness folder and returns its path.
func writeModuleExecutable(t *testing.T, dir, windowsScript, unixScript string) string {
	t.Helper()
	must(t, os.MkdirAll(dir, 0o755))
	name, script := "harness-exec", unixScript
	if runtime.GOOS == "windows" {
		name, script = "harness-exec.bat", windowsScript
	}
	path := filepath.Join(dir, name)
	must(t, os.WriteFile(path, []byte(script), 0o755))
	return path
}

// addFakeModule creates a harness folder holding a scripted module and returns the folder.
func addFakeModule(t *testing.T, root, folder string, spec fakeModule) string {
	t.Helper()
	exe, err := os.Executable()
	must(t, err)
	dir := harnessFolder(root, folder)
	writeModuleExecutable(t, dir,
		fmt.Sprintf("@echo off\r\nset \"%s=%s\"\r\n\"%s\"\r\n", fakeModuleDirEnv, dir, exe),
		fmt.Sprintf("#!/bin/sh\nexport %s=%q\nexec %q\n", fakeModuleDirEnv, dir, exe))
	data, err := json.Marshal(spec)
	must(t, err)
	must(t, os.WriteFile(filepath.Join(dir, "module.json"), data, 0o644))
	return dir
}

// addBrokenModule creates a module folder whose executable exits without speaking the protocol.
func addBrokenModule(t *testing.T, root, folder string) string {
	t.Helper()
	dir := harnessFolder(root, folder)
	writeModuleExecutable(t, dir, "@echo off\r\nexit /b 1\r\n", "#!/bin/sh\nexit 1\n")
	return dir
}

func eventCount(t *testing.T, dir, name string) int {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(dir, name))
	if os.IsNotExist(err) {
		return 0
	}
	must(t, err)
	return len(strings.Fields(string(data)))
}

func startCount(t *testing.T, dir string) int { return eventCount(t, dir, "starts.log") }
func stopCount(t *testing.T, dir string) int  { return eventCount(t, dir, "stops.log") }

func injectionsRequestCount(t *testing.T, dir string) int { return eventCount(t, dir, injectionsLog) }

// closeModulesAtEnd closes every usable external module of reg when the test ends.
func closeModulesAtEnd(t *testing.T, reg registry.Registry) {
	t.Helper()
	t.Cleanup(func() {
		for _, ref := range reg.List() {
			if ref.Tier != domain.TierExternal || !ref.Usable {
				continue
			}
			if m, err := reg.Resolve(ref.ID); err == nil {
				_ = m.Close()
			}
		}
	})
}

func discoverModules(t *testing.T, root string, allowExternal bool) registry.Registry {
	t.Helper()
	reg, err := registry.Discover(registry.Options{MosaicRoot: root, AllowExternal: allowExternal})
	if err != nil {
		t.Fatalf("Discover: %v", err)
	}
	closeModulesAtEnd(t, reg)
	return reg
}

// externalRefs returns the external entries of reg in List order.
func externalRefs(reg registry.Registry) []domain.HarnessRef {
	var out []domain.HarnessRef
	for _, ref := range reg.List() {
		if ref.Tier == domain.TierExternal {
			out = append(out, ref)
		}
	}
	return out
}

// moduleRef returns the external entry of the module in folder.
func moduleRef(t *testing.T, reg registry.Registry, folder string) domain.HarnessRef {
	t.Helper()
	for _, ref := range externalRefs(reg) {
		if filepath.Base(ref.SourcePath) == folder {
			return ref
		}
	}
	t.Fatalf("no external entry for module folder %q in %+v", folder, reg.List())
	return domain.HarnessRef{}
}

// requireUnavailable checks the shape of the entry of a module that cannot be used.
func requireUnavailable(t *testing.T, reg registry.Registry, folder string) domain.HarnessRef {
	t.Helper()
	ref := moduleRef(t, reg, folder)
	if ref.Usable || ref.ID != "" || ref.DisplayName != folder || !ref.RequiresOptIn {
		t.Errorf("entry of %q = %+v, want unusable, no id, the folder name as display name", folder, ref)
	}
	if ref.UnusableReason == "" || ref.ExecutablePath == "" || ref.ExperimentalReason != "" {
		t.Errorf("entry of %q = %+v, want a reason, the executable and no experimental reason", folder, ref)
	}
	return ref
}
