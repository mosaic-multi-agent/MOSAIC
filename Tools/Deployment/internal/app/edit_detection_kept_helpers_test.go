package app_test

// edit_detection_kept_helpers_test.go holds the builders shared by the tests that check how a
// hand edit inside a kept workflow (one the catalog stack does not supply) is reported. The
// workspace comes from a real deploy of the tool-local parity catalog; a custom workflow block is
// then planted into the orchestrator-role files and the manifest is re-recorded the way a deploy
// that wrote those files would have: content hash and Deploy-owned content record of the file
// as it is on disk. A later hand edit of the planted block therefore differs from the record
// only inside the kept workflow.

import (
	"strings"
	"testing"

	"mosaic-deploy/internal/domain"
	"mosaic-deploy/internal/manifest"
)

const (
	kdID      = "custom-x"
	kdOrch    = "orchestrator"
	kdScript  = "orchestrator-script"
	kdOldCell = "| ONE | ghost-agent |"
	kdNewCell = "| ONE | edited-agent |"
	kdOwnedWF = "Workflow:parity-flow"
)

// kdBlock is the kept workflow as deployed, with a routing table.
const kdBlock = "<Workflow type=\"managed\" name=\"custom-x\" version=\"1.0\">\n## Custom X\n\n" +
	"| Phase | Subagent |\n|-------|----------|\n" + kdOldCell + "\n\nKD-BODY\n</Workflow>\n"

// kdHarness is the Markdown harness of the record tests.
func kdHarness() owHarness { return owHarnesses[0] }

// kdPlant inserts the kept workflow block at the end of the workflow region of the agent file
// and re-records the file's content hash and Deploy-owned content record.
func kdPlant(t *testing.T, h owHarness, ws, key string) {
	t.Helper()
	rel := h.rel(key)
	doc := string(gamRead(t, ws, rel))
	at := strings.Index(doc, wpsRegionClose)
	if at < 1 || doc[at-1] != '\n' {
		t.Fatalf("%s: workflow region close tag is not at the start of a line", key)
	}
	doc = doc[:at] + kdBlock + doc[at:]
	gamWrite(t, ws, rel, doc)
	m := gamManifest(t, ws)
	for i, e := range m.Entries {
		if e.Ref.Kind == domain.ArtifactAgent && e.Ref.Key == key {
			m.Entries[i].ContentHash = manifest.Hash([]byte(doc))
			m.Entries[i].Owned = owCanonicalRecord(t, h, []byte(doc))
		}
	}
	gamSaveManifest(t, ws, m)
}

// kdDeploy deploys the parity catalog and plants the kept workflow into the given files.
func kdDeploy(t *testing.T, h owHarness, keys ...string) string {
	t.Helper()
	ws := owDeploy(t, h)
	for _, key := range keys {
		kdPlant(t, h, ws, key)
	}
	return ws
}

// kdEditKept edits the routing table of the kept workflow in the agent file and returns the
// bytes of the edited file.
func kdEditKept(t *testing.T, h owHarness, ws, key string) []byte {
	t.Helper()
	return owEditBody(t, h, ws, key, func(s string) string { return owReplaceOnce(t, s, kdOldCell, kdNewCell) })
}

// kdRunScenario runs a real Update over ws and returns the outcome for the agent key; edited
// are the bytes the file held before the run.
func kdRunScenario(t *testing.T, h owHarness, ws, key string, edited []byte) owScenario {
	t.Helper()
	spy, sum := owUpdate(t, h, ws, false)
	return kdScenarioOf(t, h, ws, key, edited, spy, sum)
}

// kdScenarioOf describes what the run held in spy did for the agent key.
func kdScenarioOf(t *testing.T, h owHarness, ws, key string, edited []byte, spy *owSpy, sum domain.RunSummary) owScenario {
	t.Helper()
	return owScenario{
		item:    owPlanItem(t, spy.lastPlan(t), key),
		sum:     sum,
		backups: gamBackups(t, ws, h.rel(key)),
		edited:  edited,
	}
}

// kdRequireKeptWarning fails unless the run summary warns that the workflow is kept as deployed.
func kdRequireKeptWarning(t *testing.T, sum domain.RunSummary, id string) {
	t.Helper()
	for _, item := range keptWarningsIn(sum) {
		if item.Detail == keptWarningText(id) {
			return
		}
	}
	t.Errorf("run summary holds no kept-workflow warning for %q; items: %+v", id, sum.Todos)
}

// kdRequireCleanPlan fails when any item of the plan reports an edit or asks for a backup.
func kdRequireCleanPlan(t *testing.T, spy *owSpy, why string) {
	t.Helper()
	for _, it := range spy.lastPlan(t).Items {
		if it.BackupBeforeWrite || hasEditReason(it) {
			t.Errorf("%s: reasons %q, backup %v; %s", it.Ref.Key, it.Reasons, it.BackupBeforeWrite, why)
		}
	}
}

// kdRequireFileHolds fails unless the agent file still contains text.
func kdRequireFileHolds(t *testing.T, h owHarness, ws, key, text string) {
	t.Helper()
	if !strings.Contains(string(gamRead(t, ws, h.rel(key))), text) {
		t.Errorf("%s no longer contains %q; the kept workflow must stay as deployed", key, text)
	}
}
