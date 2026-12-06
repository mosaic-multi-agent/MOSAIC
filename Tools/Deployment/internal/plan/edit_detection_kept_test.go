package plan_test

// edit_detection_kept_test.go specifies how the orchestrator classifier treats an edit inside a
// workflow region that Deploy keeps as deployed (a kept id): the content of that region is not
// Deploy-owned, so it is neither an edit reason nor a reason to back up. Edits to everything
// else in the file are reported as before.

import (
	"testing"
	"time"

	"mosaic-deploy/internal/domain"
	"mosaic-deploy/internal/manifest"
	"mosaic-deploy/internal/manifest/manifesttest"
)

const (
	keptEditIdentityKey = "Identity"
	keptEditConstrKey   = "Constraints"
	keptEditListKey     = "Identity/AvailableWorkflows"
	keptEditCustomKey   = "Identity/AvailableWorkflows/Workflow:my-custom"
	keptEditCatalogKey  = "Identity/AvailableWorkflows/Workflow:quick-fix"
)

// keptNodes returns the nodes of an orchestrator record: the body, Identity holding the workflow
// list with the kept workflow and the catalog workflow, and Constraints. Each argument is the
// node hash of the named region, so a test changes one region by passing a different value.
func keptNodes(identity, custom, catalog, constraints string) []domain.RegionNode {
	return []domain.RegionNode{
		{Key: "(outside regions)", Name: "(outside regions)", Hash: "b1"},
		{Key: keptEditIdentityKey, Name: "Identity", Hash: identity},
		{Key: keptEditListKey, Name: "AvailableWorkflows", Hash: "l1"},
		{Key: keptEditCustomKey, Name: "Workflow:my-custom", Hash: custom},
		{Key: keptEditCatalogKey, Name: "Workflow:quick-fix", Hash: catalog},
		{Key: keptEditConstrKey, Name: "Constraints", Hash: constraints},
	}
}

// keptRecord wraps nodes in a record with the given whole-file hash.
func keptRecord(hash string, nodes []domain.RegionNode) *domain.OwnedContent {
	return &domain.OwnedContent{Hash: hash, Nodes: nodes}
}

// buildKeptEditItem plans an up-to-date orchestrator whose stored record is recorded and whose
// deployed file recomputes to current, with the given kept ids.
func buildKeptEditItem(t *testing.T, recorded, current *domain.OwnedContent, keptIDs []string) domain.PlanItem {
	t.Helper()
	in := keptBuildInput(makeDeployedWorkflows("quick-fix", "1.0", "my-custom", "3.0"), []string{"quick-fix"}, keptIDs)

	entry := makeManifestEntry(agentRef("orchestrator"), keptOrchPath, "1.0", keptOrchHash)
	entry.HarnessVersion = "1.0"
	entry.InjectionsVersion = "1.0"
	entry.Owned = recorded
	in.Manifest = presentSnapshot(domain.Manifest{
		SchemaVersion: manifest.SchemaVersion,
		Harnesses:     []domain.HarnessSection{{HarnessID: "test-harness", UpdatedAt: time.Now()}},
		Entries:       manifesttest.WithHarness("test-harness", []domain.ManifestEntry{entry}),
	})
	deployed := in.DeployedState[keptOrchPath]
	deployed.Owned = current
	in.DeployedState[keptOrchPath] = deployed

	return buildOrchestratorItem(t, in)
}

func requireNoEditOutcome(t *testing.T, item domain.PlanItem) {
	t.Helper()
	if hasExactReason(item, editReason) || item.BackupBeforeWrite || item.Action != domain.ActionUnchanged {
		t.Errorf("Action = %v, backup = %v, Reasons %q; want an unchanged item with no edit reason and no backup",
			item.Action, item.BackupBeforeWrite, item.Reasons)
	}
}

func TestBuild_EditInsideKeptWorkflowOnly_NoEditReasonNoBackup(t *testing.T) {
	recorded := keptRecord("sha256:recorded", keptNodes("i1", "k1", "q1", "c1"))
	current := keptRecord("sha256:edited", keptNodes("i1", "k2", "q1", "c1"))

	item := buildKeptEditItem(t, recorded, current, []string{"my-custom"})

	requireNoEditOutcome(t, item)
}

func TestBuild_EditInsideKeptWorkflowWithoutKeptIds_IsReportedAsEdit(t *testing.T) {
	recorded := keptRecord("sha256:recorded", keptNodes("i1", "k1", "q1", "c1"))
	current := keptRecord("sha256:edited", keptNodes("i1", "k2", "q1", "c1"))

	item := buildKeptEditItem(t, recorded, current, nil)

	if !hasExactReason(item, editReason+" (regions: Workflow:my-custom)") || !item.BackupBeforeWrite {
		t.Errorf("Reasons = %q, backup = %v; a workflow that is not kept is Deploy-owned and its edit is reported",
			item.Reasons, item.BackupBeforeWrite)
	}
}

func TestBuild_KeptEditBesideCatalogWorkflowEdit_ReportsOnlyTheCatalogWorkflow(t *testing.T) {
	recorded := keptRecord("sha256:recorded", keptNodes("i1", "k1", "q1", "c1"))
	current := keptRecord("sha256:edited", keptNodes("i1", "k2", "q2", "c1"))

	item := buildKeptEditItem(t, recorded, current, []string{"my-custom"})

	want := editReason + " (regions: Workflow:quick-fix)"
	if !hasExactReason(item, want) {
		t.Errorf("Reasons = %q; want %q", item.Reasons, want)
	}
	if item.Action != domain.ActionUpdate || !item.BackupBeforeWrite {
		t.Errorf("Action = %v, backup = %v; want an update with a backup", item.Action, item.BackupBeforeWrite)
	}
}

func TestBuild_KeptEditBesideOtherOwnedRegionEdit_ReportsOnlyTheOwnedRegion(t *testing.T) {
	recorded := keptRecord("sha256:recorded", keptNodes("i1", "k1", "q1", "c1"))
	current := keptRecord("sha256:edited", keptNodes("i1", "k2", "q1", "c2"))

	item := buildKeptEditItem(t, recorded, current, []string{"my-custom"})

	want := editReason + " (regions: Constraints)"
	if !hasExactReason(item, want) {
		t.Errorf("Reasons = %q; want %q", item.Reasons, want)
	}
	if !item.BackupBeforeWrite {
		t.Error("BackupBeforeWrite = false; the owned edit still needs its backup")
	}
}

func TestBuild_KeptEditBesideOutsideRegionTextEdit_ReportsOutsideRegions(t *testing.T) {
	recorded := keptRecord("sha256:recorded", keptNodes("i1", "k1", "q1", "c1"))
	editedNodes := keptNodes("i1", "k2", "q1", "c1")
	editedNodes[0].Hash = "b2"
	current := keptRecord("sha256:edited", editedNodes)

	item := buildKeptEditItem(t, recorded, current, []string{"my-custom"})

	want := editReason + " (regions: (outside regions))"
	if !hasExactReason(item, want) {
		t.Errorf("Reasons = %q; want %q", item.Reasons, want)
	}
}

func TestBuild_KeptIdWithoutRegionInThisFile_OwnedEditStillReported(t *testing.T) {
	withoutKept := func(identity string) []domain.RegionNode {
		var out []domain.RegionNode
		for _, n := range keptNodes(identity, "k1", "q1", "c1") {
			if n.Key != keptEditCustomKey {
				out = append(out, n)
			}
		}
		return out
	}
	recorded := keptRecord("sha256:recorded", withoutKept("i1"))
	current := keptRecord("sha256:edited", withoutKept("i2"))

	item := buildKeptEditItem(t, recorded, current, []string{"my-custom"})

	want := editReason + " (regions: Identity)"
	if !hasExactReason(item, want) || !item.BackupBeforeWrite {
		t.Errorf("Reasons = %q, backup = %v; want %q with a backup", item.Reasons, item.BackupBeforeWrite, want)
	}
}

func TestBuild_KeptIdWithoutRegionInThisFile_UneditedFileIsUnchanged(t *testing.T) {
	nodes := func() []domain.RegionNode { return keptNodes("i1", "k1", "q1", "c1")[:3] }
	recorded := keptRecord("sha256:same", nodes())
	current := keptRecord("sha256:same", nodes())

	item := buildKeptEditItem(t, recorded, current, []string{"my-custom", "never-deployed"})

	requireNoEditOutcome(t, item)
}

func TestBuild_KeptEditWithStaleCatalogWorkflow_UpdatesWithoutEditReasonOrBackup(t *testing.T) {
	recorded := keptRecord("sha256:recorded", keptNodes("i1", "k1", "q1", "c1"))
	current := keptRecord("sha256:edited", keptNodes("i1", "k2", "q1", "c1"))
	in := keptBuildInput(makeDeployedWorkflows("quick-fix", "0.9", "my-custom", "3.0"), []string{"quick-fix"}, []string{"my-custom"})
	entry := makeManifestEntry(agentRef("orchestrator"), keptOrchPath, "1.0", keptOrchHash)
	entry.HarnessVersion = "1.0"
	entry.InjectionsVersion = "1.0"
	entry.Owned = recorded
	in.Manifest = makeManifestWithEntry(entry)
	deployed := in.DeployedState[keptOrchPath]
	deployed.Owned = current
	in.DeployedState[keptOrchPath] = deployed

	item := buildOrchestratorItem(t, in)

	if item.Action != domain.ActionUpdate || !hasWorkflowDelta(item, "quick-fix") {
		t.Fatalf("Action = %v, Stale = %v; the drifted catalog workflow must still update the file", item.Action, item.Stale)
	}
	if hasExactReason(item, editReason) || item.BackupBeforeWrite {
		t.Errorf("Reasons = %q, backup = %v; the kept edit alone must not add an edit reason or a backup", item.Reasons, item.BackupBeforeWrite)
	}
}
