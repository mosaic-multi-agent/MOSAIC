package app_test

// deployed_duplicate_id_bom_test.go verifies the duplicate-id handling when one of the colliding
// deployed files is BOM-prefixed (and so was previously skipped by the deployed-agent index).
//
// Verified behaviours, for deploy, deploy agents, update and workflow update, real and dry:
//   - A BOM'd copy declaring the same id as the agent's stamped file does not fail the run.
//   - The agent's plan item reaches the executor as a conflict whose skip reason names the id,
//     the agent and both file paths: Deploy skips the agent instead of guessing.
//   - Both files are left byte-identical.

import (
	"os"
	"path/filepath"
	"testing"

	"mosaic-common/agentfields"
	"mosaic-deploy/internal/domain"
)

// snapshotDir returns the relative path -> content of every file under root.
func snapshotDir(t *testing.T, root string) map[string]string {
	t.Helper()
	out := map[string]string{}
	err := filepath.Walk(root, func(p string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if info.IsDir() {
			return nil
		}
		data, rerr := os.ReadFile(p)
		if rerr != nil {
			return rerr
		}
		rel, _ := filepath.Rel(root, p)
		out[rel] = string(data)
		return nil
	})
	if err != nil {
		t.Fatalf("snapshotDir(%q): %v", root, err)
	}
	return out
}

// assertUnchanged fails when the file set or any content differs from before.
func assertUnchanged(t *testing.T, before, after map[string]string) {
	t.Helper()
	if len(before) != len(after) {
		t.Errorf("workspace file count changed: before %d, after %d", len(before), len(after))
	}
	for name, content := range before {
		if got, ok := after[name]; !ok || got != content {
			t.Errorf("workspace file %q was removed or modified", name)
		}
	}
}

func TestFlows_BOMCopyDeclaringSameIDAsStampedFile_AgentIsSkippedNamingBothFiles(t *testing.T) {
	forEachFlow(t, func(t *testing.T, f flowRun, dry bool) {
		defer aiFailOnPanic(t)
		stamped := flowIDContent(agentfields.VersionStampKeys()[0])
		bom := string(classificationBOM) + stamped

		p, ws, err := runFlow(t, f, dry, flowSetup{files: func(t *testing.T, dir string) {
			flowIDFile(t, dir, flowAgentKey+".md", agentfields.VersionStampKeys()[0])
			writeTempFileMkdir(t, dir, flowAgentKey+"-copy.md", []byte(bom))
		}})

		if err != nil {
			t.Fatalf("flow failed: %v; a duplicate id must skip the agent, not fail the run", err)
		}
		if p == nil {
			t.Fatal("executor was not reached; the run must go on and skip only the agent")
		}
		item, ok := findPlanItem(p.Items, flowAgentKey)
		if !ok {
			t.Fatalf("plan has no item for %s; the skipped agent must be planned as a skip", flowAgentKey)
		}
		if item.Action != domain.ActionConflict {
			t.Errorf("action = %s, want %s decided skip by Deploy", item.Action, domain.ActionConflict)
		}
		srAssertText(t, "skip reason", item.SkipReason, []string{
			`"` + flowAgentID + `"`, flowAgentKey, aiDecider, aiFix,
			flowAgentsSubdir + "/" + flowAgentKey + ".md", flowAgentsSubdir + "/" + flowAgentKey + "-copy.md",
		}, aiForbidden)
		dir := filepath.Join(ws, flowAgentsSubdir)
		if got := mustReadFlowFile(t, filepath.Join(dir, flowAgentKey+".md")); got != stamped {
			t.Errorf("stamped file changed: %q", got)
		}
		if got := mustReadFlowFile(t, filepath.Join(dir, flowAgentKey+"-copy.md")); got != bom {
			t.Errorf("BOM copy changed: %q", got)
		}
	})
}
