package app_test

// edit_detection_nested_scenarios_test.go specifies how Update reports a hand edit that lies
// inside a region nested in another Deploy-owned region of a deployed agent: the reason names
// the innermost region, the file is backed up before it is replaced, and a manifest record in
// the older shape (top-level regions only) still reports a real edit and no false one.

import (
	"testing"

	"mosaic-deploy/internal/domain"
)

// owRunScenarioFor is owRunScenario for the deployed agent key instead of the sample subagent.
func owRunScenarioFor(t *testing.T, h owHarness, key string, edit func(ws string) []byte) owScenario {
	t.Helper()
	ws := owDeploy(t, h)
	edited := edit(ws)
	spy := &owSpy{}
	sum, err := owFlowNamed(t, "Update").run(t, owService(t, spy), h, ws, owFlowOpts{})
	if err != nil {
		t.Fatalf("Update after the hand edit: %v", err)
	}
	return owScenario{
		item:    owPlanItem(t, spy.lastPlan(t), key),
		sum:     sum,
		backups: gamBackups(t, ws, h.rel(key)),
		edited:  edited,
	}
}

// owNestedManagedEdit edits the text of the authority region nested in the identity region.
func owNestedManagedEdit(t *testing.T) func(string) string {
	return func(s string) string {
		return owReplaceOnce(t, s, "Four sources issue you instructions", "Four sources issue you edited instructions")
	}
}

func TestEditDetection_NestedManagedRegionEdit_NamesTheInnermostRegionAndIsBackedUp(t *testing.T) {
	for _, h := range owHarnesses {
		t.Run(h.name, func(t *testing.T) {
			res := owRunScenario(t, h, func(ws string) []byte {
				return owEditBody(t, h, ws, owRunner, owNestedManagedEdit(t))
			})

			res.requireEdit(t, owEditReason+" (regions: AuthorityHierarchy)")
		})
	}
}

func TestEditDetection_WorkflowRegionEdit_NamesTheWorkflowAndIsBackedUp(t *testing.T) {
	h := owHarnesses[0]
	res := owRunScenarioFor(t, h, "orchestrator", func(ws string) []byte {
		return owEditBody(t, h, ws, "orchestrator", func(s string) string {
			return owReplaceOnce(t, s, "## Parity Flow Workflow", "## Parity Flow Workflow, edited here")
		})
	})

	res.requireEdit(t, owEditReason+" (regions: Workflow:parity-flow)")
}

func TestEditDetection_NestedEditUnderOldShapeManifestRecord_NamesTheTopLevelRegion(t *testing.T) {
	for _, h := range owHarnesses {
		t.Run(h.name, func(t *testing.T) {
			ws := owDeploy(t, h)
			m := gamManifest(t, ws)
			for i, e := range m.Entries {
				if e.Ref.Kind == domain.ArtifactAgent && e.Owned != nil {
					m.Entries[i].Owned = &domain.OwnedContent{Hash: e.Owned.Hash, Regions: e.Owned.Regions}
				}
			}
			gamSaveManifest(t, ws, m)
			edited := owEditBody(t, h, ws, owRunner, owNestedManagedEdit(t))
			spy := &owSpy{}
			sum, err := owFlowNamed(t, "Update").run(t, owService(t, spy), h, ws, owFlowOpts{})
			if err != nil {
				t.Fatalf("Update: %v", err)
			}

			res := owScenario{
				item:    owPlanItem(t, spy.lastPlan(t), owRunner),
				sum:     sum,
				backups: gamBackups(t, ws, h.rel(owRunner)),
				edited:  edited,
			}
			res.requireEdit(t, owEditReason+" (regions: Identity)")
		})
	}
}

func TestEditDetection_OldShapeManifestRecord_UneditedFileIsNotReportedAsEdited(t *testing.T) {
	for _, h := range owHarnesses {
		t.Run(h.name, func(t *testing.T) {
			ws := owDeploy(t, h)
			m := gamManifest(t, ws)
			for i, e := range m.Entries {
				if e.Ref.Kind == domain.ArtifactAgent && e.Owned != nil {
					m.Entries[i].Owned = &domain.OwnedContent{Hash: e.Owned.Hash, Regions: e.Owned.Regions}
				}
			}
			gamSaveManifest(t, ws, m)

			spy, _ := owUpdate(t, h, ws, true)

			for _, it := range spy.lastPlan(t).Items {
				if it.BackupBeforeWrite || hasEditReason(it) {
					t.Errorf("%s: reasons %q, backup %v; an unedited file must not be reported as edited", it.Ref.Key, it.Reasons, it.BackupBeforeWrite)
				}
			}
		})
	}
}

// hasEditReason reports whether the item carries an edit-of-Deploy-owned-content reason.
func hasEditReason(it domain.PlanItem) bool {
	for _, r := range it.Reasons {
		if len(r) >= len(owEditReason) && r[:len(owEditReason)] == owEditReason {
			return true
		}
	}
	return false
}

func TestEditDetection_SecondUpdateAfterWrite_IsCleanForNestedRegions(t *testing.T) {
	for _, h := range owHarnesses {
		t.Run(h.name, func(t *testing.T) {
			ws := owDeploy(t, h)
			owEditBody(t, h, ws, owRunner, owNestedManagedEdit(t))
			owUpdate(t, h, ws, false)

			spy, _ := owUpdate(t, h, ws, true)

			for _, it := range spy.lastPlan(t).Items {
				if it.BackupBeforeWrite || hasEditReason(it) {
					t.Errorf("%s: reasons %q, backup %v; the update restored the file, so the next update is clean", it.Ref.Key, it.Reasons, it.BackupBeforeWrite)
				}
			}
		})
	}
}
