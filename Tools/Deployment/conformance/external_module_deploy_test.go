package conformance_test

// external_module_deploy_test.go compares deploy and update of the installed reference module
// with those of the built-in OpenCode harness, through the mosaic-deploy executable.

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

const (
	agentsRel       = ".opencode/agents/"
	orchestratorRel = agentsRel + "orchestrator.md"
	workerRel       = agentsRel + "code-writer.md"
	skillRel        = ".opencode/skills/lean-tdd/SKILL.md"
	pluginRel       = ".opencode/plugins/fixture-hook.ts"
)

const e2eSelections = `workflows:
  - feature-build
  - quick-fix
utility_agents:
  - fixture-helper
hooks:
  - fixture-hook
tier_models:
  ORCHESTRATOR: ` + fixtureModel + `
  HIGH: ` + fixtureModel + `
  MEDIUM: ` + fixtureModel + `
  LOW: ` + fixtureModel + `
`

// deployArgs returns the arguments that deploy the full fixture selection into ws.
func deployArgs(t *testing.T, harnessID, ws string) []string {
	t.Helper()
	selections := filepath.Join(t.TempDir(), "selections.yaml")
	writeFixtureFile(t, selections, []byte(e2eSelections))
	return []string{"deploy", "--harness", harnessID, "--workspace", ws, "--selections", selections,
		"--infrastructure", "", "--auto-confirm", "--output", "json"}
}

// deployWorkspace deploys the fixture selection into a new workspace.
func deployWorkspace(t *testing.T, root, harnessID string) string {
	t.Helper()
	ws := t.TempDir()
	mustRunDeployTool(t, root, deployArgs(t, harnessID, ws)...)
	return ws
}

func updateWorkspace(t *testing.T, root, harnessID, ws string) e2eRun {
	t.Helper()
	return mustRunDeployTool(t, root, "update", "--harness", harnessID, "--workspace", ws,
		"--auto-confirm", "--output", "json")
}

// changingActions returns the agents, skills and hooks an update run reports as acted on.
func changingActions(t *testing.T, run e2eRun) []string {
	t.Helper()
	var summary struct {
		Actions []struct {
			Ref struct {
				Kind string
				Key  string
			}
			Taken string
		}
	}
	if err := json.Unmarshal([]byte(run.Stdout), &summary); err != nil {
		t.Fatalf("stdout is not one JSON document: %v\n%s", err, run.Output)
	}
	if len(summary.Actions) == 0 {
		t.Fatalf("the run reports no actions at all:\n%s", run.Output)
	}
	var out []string
	for _, a := range summary.Actions {
		if a.Taken != "unchanged" {
			out = append(out, a.Ref.Kind+"/"+a.Ref.Key+" "+a.Taken)
		}
	}
	return out
}

func TestExternalModuleDeploy_WritesTheSameFilesAsBuiltin(t *testing.T) {
	root := newExternalModuleRoot(t)

	builtin := deployedFiles(t, deployWorkspace(t, root, builtinHarnessID))
	external := deployedFiles(t, deployWorkspace(t, root, externalHarnessID))

	requireSameFiles(t, builtin, external)
	requireContains(t, external, orchestratorRel, sharedInjectionText, orchInjectionText, "feature-build")
	requireContains(t, external, workerRel, sharedInjectionText)
	requireContains(t, external, agentsRel+"plan-designer.md", sharedInjectionText)
	requireContains(t, external, agentsRel+"fixture-helper.md")
	requireContains(t, external, skillRel)
	requireContains(t, external, pluginRel)
	requireContains(t, external, ".opencode/plugins/lib/helper.ts")
}

func TestExternalModuleUpdate_SecondUpdateChangesNothing(t *testing.T) {
	root := newExternalModuleRoot(t)
	ws := deployWorkspace(t, root, externalHarnessID)
	updateWorkspace(t, root, externalHarnessID, ws)
	before := withoutRunReports(snapshotDir(t, ws))

	run := updateWorkspace(t, root, externalHarnessID, ws)

	requireSameFiles(t, before, withoutRunReports(snapshotDir(t, ws)))
	if acted := changingActions(t, run); len(acted) != 0 {
		t.Errorf("second update reports changes: %v\n%s", acted, run.Output)
	}
}

func TestExternalModuleUpdate_ChangedInjectionFilesRefreshAgents(t *testing.T) {
	const newShared, newOrch = "Changed shared constraint.", "Changed orchestrator constraint."
	root := newExternalModuleRoot(t)
	builtinWS := deployWorkspace(t, root, builtinHarnessID)
	externalWS := deployWorkspace(t, root, externalHarnessID)
	before := deployedFiles(t, externalWS)

	// Change only the module's own files first: the new text can then only come from the module.
	setOpenCodeInjections(t, moduleDir(root), "2.0.0", newShared, newOrch)
	updateWorkspace(t, root, externalHarnessID, externalWS)

	external := deployedFiles(t, externalWS)
	requireContains(t, external, orchestratorRel, newShared, newOrch, "2.0.0")
	requireContains(t, external, workerRel, newShared, "2.0.0")
	if external[workerRel] == before[workerRel] {
		t.Errorf("%s was not refreshed", workerRel)
	}

	setOpenCodeInjections(t, catalogInjectionDir(root), "2.0.0", newShared, newOrch)
	updateWorkspace(t, root, builtinHarnessID, builtinWS)
	requireSameFiles(t, deployedFiles(t, builtinWS), external)
}

func TestExternalModuleDeploy_MissingInjectionFileFailsAndWritesNothing(t *testing.T) {
	for _, name := range []string{sharedInjectionFile, orchInjectionFile} {
		t.Run(name, func(t *testing.T) {
			root := newExternalModuleRoot(t)
			if err := os.Remove(filepath.Join(moduleDir(root), name)); err != nil {
				t.Fatalf("remove %s: %v", name, err)
			}
			ws := t.TempDir()

			run := runDeployTool(t, root, deployArgs(t, externalHarnessID, ws)...)

			if run.ExitCode == 0 {
				t.Fatalf("deploy succeeded without %s\n%s", name, run.Output)
			}
			// The module's message names the missing file.
			requireContains(t, map[string]string{"output": run.Output}, "output", name, `request "injections"`)
			entries, err := os.ReadDir(ws)
			if err != nil {
				t.Fatalf("read workspace: %v", err)
			}
			if len(entries) != 0 {
				t.Errorf("workspace is not empty after the failed deploy: %v", entries)
			}
		})
	}
}
