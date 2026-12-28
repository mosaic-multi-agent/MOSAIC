package conformance_test

// external_module_transform_test.go compares render and transform of the installed reference
// module with those of the built-in OpenCode harness. The other harness of every transform is
// claude-code, and no workspace holds an OpenCode configuration file. The MCP tools used are
// a whole server and a tool without further underscores, whose OpenCode names split in one
// way only.

import (
	"path/filepath"
	"strings"
	"testing"
)

const otherHarnessID = "claude-code"

func TestExternalModuleRender_GivesTheSameContentAsBuiltin(t *testing.T) {
	root := newExternalModuleRoot(t)
	cases := []struct {
		agent, rel string
		texts      []string
	}{
		{"code-writer", workerRel, []string{sharedInjectionText}},
		{"orchestrator", orchestratorRel, []string{sharedInjectionText, orchInjectionText, "feature-build"}},
	}
	render := func(t *testing.T, harnessID, agent, destFlag, dest string) {
		args := []string{"render", "--harness", harnessID, "--source-agent", agent, destFlag, dest,
			"--model", fixtureModel, "--output", "json"}
		if agent == "orchestrator" {
			args = append(args, "--workflows", "feature-build")
		}
		mustRunDeployTool(t, root, args...)
	}
	for _, tc := range cases {
		t.Run(tc.agent+" into a workspace", func(t *testing.T) {
			builtinWS, externalWS := t.TempDir(), t.TempDir()

			render(t, builtinHarnessID, tc.agent, "--workspace", builtinWS)
			render(t, externalHarnessID, tc.agent, "--workspace", externalWS)

			external := deployedFiles(t, externalWS)
			requireSameFiles(t, deployedFiles(t, builtinWS), external)
			requireContains(t, external, tc.rel, tc.texts...)
		})
		t.Run(tc.agent+" to a destination file", func(t *testing.T) {
			builtinDir, externalDir := t.TempDir(), t.TempDir()

			render(t, builtinHarnessID, tc.agent, "--dest", filepath.Join(builtinDir, "out.md"))
			render(t, externalHarnessID, tc.agent, "--dest", filepath.Join(externalDir, "out.md"))

			external := snapshotDir(t, externalDir)
			requireSameFiles(t, snapshotDir(t, builtinDir), external)
			requireContains(t, external, "out.md", tc.texts...)
		})
	}
}

// editDeployedFile replaces the first occurrence of old in a deployed file.
func editDeployedFile(t *testing.T, ws, rel, old, replacement string) {
	t.Helper()
	path := filepath.Join(ws, filepath.FromSlash(rel))
	content := string(readFixtureFile(t, path))
	if !strings.Contains(content, old) {
		t.Fatalf("%s does not contain %q:\n%s", rel, old, content)
	}
	writeFixtureFile(t, path, []byte(strings.Replace(content, old, replacement, 1)))
}

func transformWorkspace(t *testing.T, root, ws, source, target string) {
	t.Helper()
	mustRunDeployTool(t, root, "transform", "--harness", source, "--target-harness", target,
		"--workspace", ws, "--target-model", fixtureModel, "--yes", "--output", "json")
}

func TestExternalModuleTransform_AsTargetGivesTheSameFilesAsBuiltin(t *testing.T) {
	const sourceWorker = ".claude/agents/code-writer.md"
	root := newExternalModuleRoot(t)
	transformTo := func(t *testing.T, target string) map[string]string {
		ws := deployWorkspace(t, root, otherHarnessID)
		editDeployedFile(t, ws, sourceWorker, "tools: Read,", "tools: mcp__kb__*, mcp__docs__search, Read,")
		transformWorkspace(t, root, ws, otherHarnessID, target)
		return deployedFiles(t, ws)
	}

	builtin := transformTo(t, builtinHarnessID)
	external := transformTo(t, externalHarnessID)

	requireSameFiles(t, builtin, external)
	requireContains(t, external, workerRel, sharedInjectionText, "kb_*", "docs_search")
	requireContains(t, external, orchestratorRel, orchInjectionText)
	requireContains(t, external, skillRel)
	requireContains(t, external, pluginRel)
}

func TestExternalModuleTransform_AsSourceGivesTheSameFilesAsBuiltin(t *testing.T) {
	root := newExternalModuleRoot(t)
	transformFrom := func(t *testing.T, source string) map[string]string {
		ws := deployWorkspace(t, root, source)
		editDeployedFile(t, ws, workerRel, "permission:\n",
			"permission:\n  kb_*: allow\n  docs_search: allow\n")
		transformWorkspace(t, root, ws, source, otherHarnessID)
		return deployedFiles(t, ws)
	}

	builtin := transformFrom(t, builtinHarnessID)
	external := transformFrom(t, externalHarnessID)

	requireSameFiles(t, builtin, external)
	requireContains(t, external, ".claude/agents/code-writer.md", "mcp__kb__*", "mcp__docs__search")
	requireContains(t, external, ".claude/agents/orchestrator.md")
	requireContains(t, external, ".claude/skills/lean-tdd/SKILL.md")
	requireContains(t, external, ".claude/hooks/fixture-hook.py")
}
