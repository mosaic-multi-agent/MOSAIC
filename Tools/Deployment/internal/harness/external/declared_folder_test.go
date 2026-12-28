package external_test

// declared_folder_test.go specifies that an external module refuses every path outside the
// folder its harness description declares for that artifact kind.

import (
	"encoding/json"
	"errors"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"mosaic-deploy/internal/domain"
	"mosaic-deploy/internal/harness/external"
)

// harnessWithPaths is defaultHarness with another paths object.
func harnessWithPaths(paths string) string {
	return `{"schema_version":"1","id":"script-harness","display_name":"Script Harness",` +
		`"tools":{"shape":"list"},"paths":` + paths + `}`
}

func targetPathReply(t *testing.T, path string) scriptReply {
	t.Helper()
	data, err := json.Marshal(map[string]string{"path": path})
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	return result(string(data))
}

func askTargetPath(m domain.HarnessModule, kind domain.ArtifactKind) (string, error) {
	return m.TargetPath(domain.TargetPathRequest{
		Kind: kind, Key: "the-key", FileName: "f.md", Scope: domain.ScopeProject,
	})
}

// assertRefused requires the run failure of a refused path: its kind, method and text.
func assertRefused(t *testing.T, m domain.ExternalHarnessModule, err error, method string, texts ...string) {
	t.Helper()
	if !errors.Is(err, external.ErrOutsideDeclaredFolder) {
		t.Fatalf("err = %v, want ErrOutsideDeclaredFolder", err)
	}
	var requestErr *external.RequestError
	if !errors.As(err, &requestErr) || requestErr.Method != method {
		t.Errorf("err = %v, want a *RequestError of %s", err, method)
	}
	for _, want := range texts {
		quoted := strings.Trim(strconv.Quote(want), `"`)
		if !strings.Contains(err.Error(), want) && !strings.Contains(err.Error(), quoted) {
			t.Errorf("error %q does not name %q", err, want)
		}
	}
	if !errors.Is(m.RunFailure(), external.ErrOutsideDeclaredFolder) {
		t.Errorf("RunFailure() = %v, want the refusal", m.RunFailure())
	}
}

func TestDeclaredFolder_TargetPathOutside_IsRefused(t *testing.T) {
	cases := map[string]string{
		"parent segment to a sibling":  ".script/agents/../other/a.md",
		"leading parent segment":       "../a.md",
		"parents above the workspace":  ".script/agents/../../../a.md",
		"absolute":                     "/etc/a.md",
		"leading slash":                "/.script/agents/a.md",
		"drive letter":                 "C:/x/.script/agents/a.md",
		"drive relative":               "c:.script/agents/a.md",
		"backslashes":                  `.script\agents\a.md`,
		"one backslash":                `.script/agents/sub\a.md`,
		"folder with the same prefix":  ".script/agents-extra/a.md",
		"other case":                   ".script/Agents/a.md",
		"the folder itself":            ".script/agents",
		"the folder after resolution":  ".script/agents/x/..",
		"folder of another kind":       ".script/skills/a.md",
		"outside every declared place": "a.md",
	}
	for name, path := range cases {
		t.Run(name, func(t *testing.T) {
			m := newTestScriptModule(t, map[string]scriptReply{"target_path": targetPathReply(t, path)}).start(t)

			got, err := askTargetPath(m, domain.ArtifactAgent)

			if got != "" {
				t.Errorf("path = %q, want none", got)
			}
			assertRefused(t, m, err, "target_path", "agent", "the-key", path, ".script/agents")
		})
	}
}

func TestDeclaredFolder_TargetPathInside_IsReturnedResolved(t *testing.T) {
	cases := []struct {
		name  string
		kind  domain.ArtifactKind
		given string
		want  string
	}{
		{"agent", domain.ArtifactAgent, ".script/agents/a.md", ".script/agents/a.md"},
		{"skill subfolders", domain.ArtifactSkill, ".script/skills/k/sub/deep/f.md", ".script/skills/k/sub/deep/f.md"},
		{"dot segment", domain.ArtifactAgent, "./.script/agents/./a.md", ".script/agents/a.md"},
		{"parent segment staying inside", domain.ArtifactAgent, ".script/agents/x/../a.md", ".script/agents/a.md"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			m := newTestScriptModule(t, map[string]scriptReply{"target_path": targetPathReply(t, tc.given)}).start(t)

			got, err := askTargetPath(m, tc.kind)

			if err != nil || got != tc.want {
				t.Errorf("TargetPath = %q, %v; want %q", got, err, tc.want)
			}
			if m.RunFailure() != nil {
				t.Errorf("RunFailure() = %v, want nil", m.RunFailure())
			}
		})
	}
}

func TestDeclaredFolder_DeclaredWithTrailingSlash_AcceptsPathsBelow(t *testing.T) {
	m := newTestScriptModule(t, map[string]scriptReply{
		"handshake":   handshakeReply(harnessWithPaths(`{"agents":{"supported":true,"project":".script/agents/"}}`)),
		"target_path": targetPathReply(t, ".script/agents/a.md"),
	}).start(t)

	got, err := askTargetPath(m, domain.ArtifactAgent)

	if err != nil || got != ".script/agents/a.md" {
		t.Errorf("TargetPath = %q, %v", got, err)
	}
}

func TestDeclaredFolder_KindWithoutDeclaredFolder_RefusesEveryPath(t *testing.T) {
	cases := map[string]string{
		"kind absent": `{"agents":{"supported":true,"project":".script/agents"}}`,
		"kind supported false": `{"agents":{"supported":true,"project":".script/agents"},` +
			`"skills":{"supported":false,"project":".script/skills"}}`,
	}
	for name, paths := range cases {
		t.Run(name, func(t *testing.T) {
			m := newTestScriptModule(t, map[string]scriptReply{
				"handshake":   handshakeReply(harnessWithPaths(paths)),
				"target_path": targetPathReply(t, ".script/skills/k/SKILL.md"),
			}).start(t)

			_, err := askTargetPath(m, domain.ArtifactSkill)

			assertRefused(t, m, err, "target_path", "skill", "the-key", ".script/skills/k/SKILL.md")
			assertSaysNoFolderDeclared(t, err)
		})
	}
}

// noFolderText matches a statement that no folder is declared, in any wording.
var noFolderText = regexp.MustCompile(`(?i)\b(no|none|not)\b.*\bdeclared\b|\bdeclared\b.*\b(no|none|not)\b`)

// assertSaysNoFolderDeclared ignores the sentinel's own text, which names a declared folder.
func assertSaysNoFolderDeclared(t *testing.T, err error) {
	t.Helper()
	text := strings.ReplaceAll(err.Error(), external.ErrOutsideDeclaredFolder.Error(), "")
	if !noFolderText.MatchString(text) {
		t.Errorf("error %q does not say that no folder is declared", err)
	}
}

// hookReply is a supported hook plan with one registration entry pointing elsewhere.
func hookReply(t *testing.T, dir string, names ...string) scriptReply {
	t.Helper()
	files := []map[string]string{}
	for _, name := range names {
		files = append(files, map[string]string{"source_path": "src", "target_name": name})
	}
	data, err := json.Marshal(map[string]any{
		"supported": true, "target_dir": dir, "files": files,
		"registration": []map[string]any{{"id": "r", "target_path": "../outside/settings.json",
			"fragment": "{}", "performable": false, "instruction": "add it"}},
	})
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	return result(string(data))
}

func askHookPlan(m domain.HarnessModule) (domain.HookPlan, error) {
	return m.HookPlan(domain.HookPlanRequest{Bundle: domain.HookBundle{Key: "the-hook"}, Scope: domain.ScopeProject})
}

func TestDeclaredFolder_HookFileOutside_IsRefused(t *testing.T) {
	cases := []struct {
		name, dir, file string
		// refused is the part of the joined path that is at fault.
		refused string
	}{
		{"target dir elsewhere", ".script/other", "x.sh", ".script/other"},
		{"target dir with the same prefix", ".script/plugins-extra", "x.sh", ".script/plugins-extra"},
		{"target dir above", ".script/plugins/..", "x.sh", ".script/plugins/.."},
		{"absolute target dir", "/.script/plugins", "x.sh", "/.script/plugins"},
		{"file name leaves the folder", ".script/plugins", "../x.sh", "../x.sh"},
		{"file name with backslash", ".script/plugins", `sub\x.sh`, `sub\x.sh`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			m := newTestScriptModule(t, map[string]scriptReply{
				"hook_plan": hookReply(t, tc.dir, "ok.sh", tc.file),
			}).start(t)
			// The first file is inside only when the target dir is.

			_, err := askHookPlan(m)

			assertRefused(t, m, err, "hook_plan", "hook", "the-hook", tc.refused, ".script/plugins")
		})
	}
}

func TestDeclaredFolder_HookFilesInside_AreAccepted(t *testing.T) {
	cases := []struct{ name, dir, file string }{
		{"in the folder", ".script/plugins", "x.sh"},
		{"in a subfolder", ".script/plugins/sub", "x.sh"},
		{"file name with folders", ".script/plugins", "lib/x.sh"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			m := newTestScriptModule(t, map[string]scriptReply{"hook_plan": hookReply(t, tc.dir, tc.file)}).start(t)

			got, err := askHookPlan(m)

			if err != nil {
				t.Fatalf("HookPlan: %v", err)
			}
			if len(got.Files) != 1 || len(got.Registration) != 1 {
				t.Errorf("plan = %+v, want its file and registration entry", got)
			}
		})
	}
}

func TestDeclaredFolder_HooksNotDeclared_RefusesEveryFile(t *testing.T) {
	m := newTestScriptModule(t, map[string]scriptReply{
		"handshake": handshakeReply(harnessWithPaths(`{"agents":{"supported":true,"project":".script/agents"}}`)),
		"hook_plan": hookReply(t, ".script/plugins", "x.sh"),
	}).start(t)

	_, err := askHookPlan(m)

	assertRefused(t, m, err, "hook_plan", "hook", "the-hook")
	assertSaysNoFolderDeclared(t, err)
}

func TestDeclaredFolder_HookPlanWithoutFiles_IsNotChecked(t *testing.T) {
	cases := map[string]scriptReply{
		"supported without files": hookReply(t, "/anywhere"),
		"unsupported":             result(`{"supported":false,"reason":"none"}`),
	}
	for name, reply := range cases {
		t.Run(name, func(t *testing.T) {
			m := newTestScriptModule(t, map[string]scriptReply{"hook_plan": reply}).start(t)

			_, err := askHookPlan(m)

			if err != nil || m.RunFailure() != nil {
				t.Errorf("err = %v, RunFailure() = %v; want none", err, m.RunFailure())
			}
		})
	}
}
