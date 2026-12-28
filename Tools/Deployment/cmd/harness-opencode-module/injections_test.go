package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"mosaic-deploy/internal/harness/injectionfile"
)

// frozenShared returns the region text of the frozen shared file as a result object.
func frozenShared(t *testing.T) map[string]any {
	t.Helper()
	data, err := os.ReadFile(frozenInjections(sharedFile))
	if err != nil {
		t.Fatalf("read frozen file: %v", err)
	}
	regions, version, err := injectionfile.ParseDeployedRegionsWithVersion(data)
	if err != nil || regions["HarnessConstraints"] == "" {
		t.Fatalf("parse frozen file: %v", err)
	}
	return map[string]any{"content": regions["HarnessConstraints"], "version": version}
}

func injectionFile(version, region, content string) []byte {
	head := "---\n"
	if version != "" {
		head += "version: \"" + version + "\"\n"
	}
	head += "harness: opencode\n---\n\n# Injections\n\n"
	if region == "" {
		return []byte(head)
	}
	if content != "" {
		content += "\n"
	}
	return []byte(head + "<" + region + " type=\"managed\">\n" + content + "</" + region + ">\n")
}

// regions returns the injections object of a successful answer.
func regions(t *testing.T, resp map[string]any) map[string]any {
	t.Helper()
	result, _ := resp["result"].(map[string]any)
	out, ok := result["injections"].(map[string]any)
	if !ok || len(result) != 1 {
		t.Fatalf("response = %v, want a result holding only injections", resp)
	}
	return out
}

func requireRegion(t *testing.T, all map[string]any, name, contentPart, version string) {
	t.Helper()
	region, ok := all[name].(map[string]any)
	if !ok {
		t.Fatalf("region %s missing: %v", name, all)
	}
	content, _ := region["content"].(string)
	if len(region) != 2 || region["version"] != version || !strings.Contains(content, contentPart) {
		t.Errorf("region %s = %v, want content with %q and version %q only", name, region, contentPart, version)
	}
}

func TestInjections_AnswersFromTheExecutableFolder(t *testing.T) {
	want := frozenShared(t)
	s := startModule(t, moduleFolder(t))

	got := regions(t, s.send(t, "injections", ""))

	if len(got) != 1 {
		t.Errorf("regions = %v, want HarnessConstraints only (the orchestrator file fills none)", got)
	}
	requireRegion(t, got, "HarnessConstraints", want["content"].(string), want["version"].(string))
}

func TestInjections_EachRegionCarriesItsOwnFileVersionAndIsReadPerRequest(t *testing.T) {
	folder := moduleFolder(t)
	s := startModule(t, folder)
	s.send(t, "handshake", "")
	writeFile(t, filepath.Join(folder, sharedFile), injectionFile("7.0.0", "HarnessConstraints", "- new shared"))
	writeFile(t, filepath.Join(folder, orchestratorFile),
		injectionFile("8.0.0", "OrchestratorHarnessConstraints", "- new orchestrator"))

	got := regions(t, s.send(t, "injections", ""))

	requireRegion(t, got, "HarnessConstraints", "- new shared", "7.0.0")
	requireRegion(t, got, "OrchestratorHarnessConstraints", "- new orchestrator", "8.0.0")
}

func TestInjections_FilesWithoutRegionsFillNothing(t *testing.T) {
	folder := moduleFolder(t)
	writeFile(t, filepath.Join(folder, sharedFile), injectionFile("1.0.0", "", ""))
	s := startModule(t, folder)

	requireResult(t, s.send(t, "injections", ""), `{"injections":{}}`)
}

func TestInjections_EmptyRegionsAreLeftOut(t *testing.T) {
	t.Run("both empty", func(t *testing.T) {
		s := startModule(t, folderWithEmptySharedRegion(t, ""))

		resp := s.send(t, "injections", "")

		requireResult(t, resp, `{"injections":{}}`)
	})
	t.Run("only the filled region is answered", func(t *testing.T) {
		s := startModule(t, folderWithEmptySharedRegion(t, "- rule"))

		all := regions(t, s.send(t, "injections", ""))

		if len(all) != 1 {
			t.Errorf("regions = %v, want the orchestrator region only", all)
		}
		requireRegion(t, all, "OrchestratorHarnessConstraints", "- rule", "2.0.0")
	})
}

// folderWithEmptySharedRegion returns a module folder whose shared file declares its region
// without content, next to an orchestrator file holding the given region content.
func folderWithEmptySharedRegion(t *testing.T, orchestrator string) string {
	t.Helper()
	folder := moduleFolder(t)
	writeFile(t, filepath.Join(folder, sharedFile), injectionFile("1.0.0", "HarnessConstraints", ""))
	writeFile(t, filepath.Join(folder, orchestratorFile),
		injectionFile("2.0.0", "OrchestratorHarnessConstraints", orchestrator))
	return folder
}

func TestInjections_UnusableFileFailsOnlyThatRequest(t *testing.T) {
	cases := []struct {
		name, file string
		damage     func(path string) error
	}{
		{"shared missing", sharedFile, os.Remove},
		{"orchestrator missing", orchestratorFile, os.Remove},
		{"shared without version", sharedFile, func(path string) error {
			return os.WriteFile(path, injectionFile("", "HarnessConstraints", "- x"), 0o644)
		}},
		{"orchestrator without version", orchestratorFile, func(path string) error {
			return os.WriteFile(path, injectionFile("", "OrchestratorHarnessConstraints", "- x"), 0o644)
		}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			folder := moduleFolder(t)
			if err := c.damage(filepath.Join(folder, c.file)); err != nil {
				t.Fatalf("damage: %v", err)
			}
			s := startModule(t, folder)

			handshake := s.send(t, "handshake", "")
			message := requireError(t, s.send(t, "injections", ""), "internal")
			later := s.send(t, "target_path", `{"kind":"agent","key":"a","file_name":""}`)

			if _, failed := handshake["error"]; failed {
				t.Errorf("handshake failed: %v", handshake["error"])
			}
			if !strings.Contains(message, c.file) {
				t.Errorf("message %q does not name %s", message, c.file)
			}
			requireResult(t, later, `{"path":".opencode/agents/a.md"}`)
		})
	}
}

func TestInjections_MosaicRootIsNotRead(t *testing.T) {
	root := t.TempDir()
	content := filepath.Join(root, "Catalog", "HarnessInjections", "OpenCode")
	if err := os.MkdirAll(content, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	writeFile(t, filepath.Join(content, sharedFile), injectionFile("9.9.9", "HarnessConstraints", "- from root"))
	writeFile(t, filepath.Join(content, orchestratorFile), injectionFile("9.9.9", "", ""))
	s := startModule(t, moduleFolder(t), "MOSAIC_ROOT="+root)

	got := regions(t, s.send(t, "injections", ""))

	requireRegion(t, got, "HarnessConstraints", "Parallel Tool Calls", "1.4.0")
}
