package claudecode_test

// Installation of the mod with the sandbox, the launch arguments that load it,
// the hooks that stay genuine beside it, and complete removal.

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"mosaic-agent-test/internal/domain"
	"mosaic-agent-test/internal/harness/claudecode"
)

// neutralSandbox is a sandbox whose paths and run ID contain no test words, so
// that the installed text can be searched for them.
func neutralSandbox(t *testing.T) domain.Sandbox {
	t.Helper()
	root, err := os.MkdirTemp("", "box-")
	if err != nil {
		t.Fatalf("MkdirTemp: %v", err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(root) })
	sb := domain.Sandbox{
		Key:        domain.RunKey{RunID: "r-1", TestName: "n-1", RunNumber: 1},
		Root:       root,
		SubjectDir: filepath.Join(root, "subject"),
		ControlDir: filepath.Join(root, "control"),
	}
	for _, d := range []string{sb.SubjectDir, sb.ControlDir} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatalf("MkdirAll: %v", err)
		}
	}
	return sb
}

func installMod(t *testing.T, sb domain.Sandbox, bundleDir string) (*claudecode.Adapter, domain.Provisioning) {
	t.Helper()
	adapter := claudecode.New(claudecode.Options{})
	prov, err := adapter.Provision(testContext(), domain.ProvisionRequest{
		Sandbox:         sb,
		Subject:         spawnTestSubject(),
		LoggerBundleDir: bundleDir,
		InterceptorPath: "interceptor",
		InterceptorArgs: []string{"intercept"},
	})
	if err != nil {
		t.Fatalf("Provision: %v", err)
	}
	return adapter, prov
}

func isWithin(dir, path string) bool {
	rel, err := filepath.Rel(dir, path)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

func TestProvision_InstallsTheModBelowTheControlDirectoryAndRecordsIt(t *testing.T) {
	sb := neutralSandbox(t)

	_, prov := installMod(t, sb, "")

	root := modRootOf(t, prov)
	if !isWithin(sb.ControlDir, root) {
		t.Errorf("mod root %s is not below the control directory %s", root, sb.ControlDir)
	}
	recorded := map[string]bool{}
	for _, f := range prov.Files {
		recorded[filepath.Clean(f)] = true
	}
	for _, rel := range []string{".claude-plugin/plugin.json", "hooks/hooks.json", "hooks/register.ts"} {
		path := filepath.Join(root, filepath.FromSlash(rel))
		if _, err := os.Stat(path); err != nil {
			t.Errorf("mod file %s: %v", rel, err)
		}
		if !recorded[path] {
			t.Errorf("mod file %s is not recorded in Provisioning.Files", rel)
		}
	}
}

func TestProvision_WritesNothingOfTheModIntoTheSubjectDirectory(t *testing.T) {
	sb := neutralSandbox(t)

	_, prov := installMod(t, sb, "")

	modRootOf(t, prov)
	_ = filepath.Walk(sb.SubjectDir, func(path string, info os.FileInfo, err error) error {
		if err == nil && (info.Name() == ".claude-plugin" || info.Name() == "register.ts" || info.Name() == "plugin.json") {
			t.Errorf("mod file in the subject directory: %s", path)
		}
		return nil
	})
}

func TestProvision_ModManifestsAreReadableAndNameTheModule(t *testing.T) {
	sb := neutralSandbox(t)
	_, prov := installMod(t, sb, "")
	root := modRootOf(t, prov)

	var manifest struct {
		Name string `json:"name"`
	}
	var hooks struct {
		Modules []string `json:"modules"`
	}
	for path, into := range map[string]any{
		filepath.Join(root, ".claude-plugin", "plugin.json"): &manifest,
		filepath.Join(root, "hooks", "hooks.json"):           &hooks,
	} {
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("reading %s: %v", path, err)
		}
		if err := json.Unmarshal(data, into); err != nil {
			t.Fatalf("%s is not JSON: %v", path, err)
		}
	}

	if manifest.Name == "" {
		t.Error("plugin.json has no name")
	}
	if len(hooks.Modules) != 1 || filepath.Base(hooks.Modules[0]) != "register.ts" {
		t.Errorf("hooks.json modules = %v, want the one module register.ts", hooks.Modules)
	}
}

func TestProvision_ModNamesAndTextsContainNoTestWords(t *testing.T) {
	sb := neutralSandbox(t)
	_, prov := installMod(t, sb, "")
	root := modRootOf(t, prov)
	// The sandbox path may be baked in; it is not text of the mod. Both the
	// plain and the escaped form are removed.
	escaped := strings.ReplaceAll(sb.Root, `\`, `\\`)

	err := filepath.Walk(root, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(root, path)
		if rel != "." && testVocabulary.MatchString(rel) {
			t.Errorf("test word in the name %q", rel)
		}
		if info.IsDir() {
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		text := strings.NewReplacer(escaped, "", sb.Root, "", filepath.ToSlash(sb.Root), "", ".test(", "(").Replace(string(data))
		if m := testVocabulary.FindString(text); m != "" {
			t.Errorf("%s contains the test word %q", rel, m)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("walking the mod: %v", err)
	}
}

func TestDeprovision_RemovesTheModCompletely(t *testing.T) {
	sb := neutralSandbox(t)
	adapter, prov := installMod(t, sb, "")
	root := modRootOf(t, prov)

	if err := adapter.Deprovision(testContext(), prov); err != nil {
		t.Fatalf("Deprovision: %v", err)
	}

	if _, err := os.Stat(root); !os.IsNotExist(err) {
		t.Errorf("stat of the mod root after Deprovision = %v, want not exist", err)
	}
}

func TestSpawnPlan_LoadsTheInstalledModFromItsDirectory(t *testing.T) {
	sb := neutralSandbox(t)
	writeDefaultDefinition(t, sb)
	adapter, prov := installMod(t, sb, "")

	plan, err := adapter.SpawnPlan(testContext(), spawnTestSubject(), prov)

	if err != nil {
		t.Fatalf("SpawnPlan: %v", err)
	}
	var dirs []string
	for i, a := range plan.Args {
		if a == "--plugin-dir" && i+1 < len(plan.Args) {
			dirs = append(dirs, filepath.Clean(plan.Args[i+1]))
		}
	}
	if want := modRootOf(t, prov); len(dirs) != 1 || dirs[0] != want {
		t.Errorf("--plugin-dir values = %v, want exactly %s", dirs, want)
	}
}

func readSettings(t *testing.T, sb domain.Sandbox) claudecode.Settings {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(sb.SubjectDir, claudecode.SettingsRelPath))
	if err != nil {
		t.Fatalf("reading settings: %v", err)
	}
	var s claudecode.Settings
	if err := json.Unmarshal(data, &s); err != nil {
		t.Fatalf("settings are not JSON: %v", err)
	}
	return s
}

// phasesFor lists the interceptor phases registered for event on tool matcher.
func phasesFor(s claudecode.Settings, event, matcher string) []string {
	var phases []string
	for _, m := range s.Hooks[event] {
		if m.Matcher != matcher {
			continue
		}
		for _, h := range m.Hooks {
			for i, a := range h.Args {
				if a == "--phase" && i+1 < len(h.Args) {
					phases = append(phases, h.Args[i+1])
				}
			}
		}
	}
	return phases
}

func TestProvision_RegistersTheFailedDispatchHook(t *testing.T) {
	sb := neutralSandbox(t)

	installMod(t, sb, "")

	got := phasesFor(readSettings(t, sb), "PostToolUseFailure", claudecode.InterceptedToolName)
	if len(got) != 1 || got[0] != string(domain.PhaseDispatchFailed) {
		t.Errorf("PostToolUseFailure phases = %v, want [%s]", got, domain.PhaseDispatchFailed)
	}
}

func TestProvision_GenuineHooksStayRegisteredBesideTheMod(t *testing.T) {
	sb := neutralSandbox(t)

	_, prov := installMod(t, sb, fixtureBundleDir(t, "fixture-bundle"))

	modRootOf(t, prov)
	s := readSettings(t, sb)
	pre := phasesFor(s, "PreToolUse", claudecode.InterceptedToolName)
	if len(pre) != 1 || pre[0] != string(domain.PhasePre) {
		t.Errorf("PreToolUse phases = %v, want [%s]", pre, domain.PhasePre)
	}
	bundleEntries := 0
	for _, matchers := range s.Hooks {
		for _, m := range matchers {
			for _, h := range m.Hooks {
				if strings.Contains(h.Command+" "+strings.Join(h.Args, " "), ".py") {
					bundleEntries++
				}
			}
		}
	}
	if bundleEntries == 0 {
		t.Error("the logger bundle's hooks are no longer registered")
	}
}
