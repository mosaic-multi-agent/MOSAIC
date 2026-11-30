package plan_test

// edit_detection_nested_test.go specifies how the agent classifier names the region of an
// edit when the Deploy-owned content records carry per-region nodes: the reason names the
// innermost changed region. A stored record without nodes (written by an older Deploy) is
// compared on its top-level regions: no false edit when nothing changed, and a real edit is
// still reported.

import (
	"testing"

	"mosaic-deploy/internal/domain"
)

// nodeRecord returns a record with the given whole hash, top-level region hashes (name, hash
// pairs) and nodes (key, name, hash triples).
func nodeRecord(hash string, regionPairs []string, nodeTriples ...string) *domain.OwnedContent {
	rec := ownedRecord(hash, regionPairs...)
	for i := 0; i+2 < len(nodeTriples); i += 3 {
		rec.Nodes = append(rec.Nodes, domain.RegionNode{Key: nodeTriples[i], Name: nodeTriples[i+1], Hash: nodeTriples[i+2]})
	}
	return rec
}

const (
	nodeIdentityKey = "Identity"
	nodeWorkflowKey = "Identity/AvailableWorkflows/Workflow:alpha"
)

func TestClassifyAgent_EditInsideNestedRegion_ReasonNamesTheInnermostRegion(t *testing.T) {
	recorded := nodeRecord("sha256:recorded", []string{"Identity", "i1"},
		nodeIdentityKey, "Identity", "n1", nodeWorkflowKey, "Workflow:alpha", "w1")
	current := nodeRecord("sha256:edited", []string{"Identity", "i2"},
		nodeIdentityKey, "Identity", "n1", nodeWorkflowKey, "Workflow:alpha", "w2")

	item := buildEditAgentItem(t, agentEntry(recorded), editDeployed(current), "1.0")

	want := editReason + " (regions: Workflow:alpha)"
	if !hasExactReason(item, want) {
		t.Errorf("Reasons = %q; want %q", item.Reasons, want)
	}
	if item.Action != domain.ActionUpdate || !item.BackupBeforeWrite {
		t.Errorf("Action = %v, backup = %v; want an update with a backup", item.Action, item.BackupBeforeWrite)
	}
}

func TestClassifyAgent_NestedRegionAddedOrRemoved_ReasonNamesParentAndChild(t *testing.T) {
	recorded := nodeRecord("sha256:recorded", []string{"Identity", "i1"},
		nodeIdentityKey, "Identity", "n1", "Identity/AvailableWorkflows", "AvailableWorkflows", "a1")
	current := nodeRecord("sha256:edited", []string{"Identity", "i2"},
		nodeIdentityKey, "Identity", "n1", "Identity/AvailableWorkflows", "AvailableWorkflows", "a2", nodeWorkflowKey, "Workflow:alpha", "w1")

	item := buildEditAgentItem(t, agentEntry(recorded), editDeployed(current), "1.0")

	want := editReason + " (regions: AvailableWorkflows, Workflow:alpha)"
	if !hasExactReason(item, want) {
		t.Errorf("Reasons = %q; want %q", item.Reasons, want)
	}
}

func TestClassifyAgent_NestedEditAndStaleVersion_BothReasonsAndBackup(t *testing.T) {
	recorded := nodeRecord("sha256:recorded", []string{"Identity", "i1"}, nodeWorkflowKey, "Workflow:alpha", "w1")
	current := nodeRecord("sha256:edited", []string{"Identity", "i2"}, nodeWorkflowKey, "Workflow:alpha", "w2")

	item := buildEditAgentItem(t, agentEntry(recorded), editDeployed(current), "2.0")

	if !hasExactReason(item, editReason+" (regions: Workflow:alpha)") {
		t.Errorf("Reasons = %q; missing the nested edit reason", item.Reasons)
	}
	if !item.BackupBeforeWrite {
		t.Error("BackupBeforeWrite = false; the edit still needs its backup")
	}
}

func TestClassifyAgent_EqualRecordsWithNodes_Unchanged(t *testing.T) {
	recorded := nodeRecord("sha256:same", []string{"Identity", "i1"}, nodeWorkflowKey, "Workflow:alpha", "w1")
	current := nodeRecord("sha256:same", []string{"Identity", "i1"}, nodeWorkflowKey, "Workflow:alpha", "w1")

	item := buildEditAgentItem(t, agentEntry(recorded), editDeployed(current), "1.0")

	if item.Action != domain.ActionUnchanged || item.BackupBeforeWrite {
		t.Errorf("Action = %v, backup = %v, Reasons %q; want unchanged without backup", item.Action, item.BackupBeforeWrite, item.Reasons)
	}
}

func TestClassifyAgent_StoredRecordWithoutNodes_UnchangedFileIsNotAnEdit(t *testing.T) {
	recorded := ownedRecord("sha256:same", "Identity", "i1")
	current := nodeRecord("sha256:same", []string{"Identity", "i1"}, nodeWorkflowKey, "Workflow:alpha", "w1")

	item := buildEditAgentItem(t, agentEntry(recorded), editDeployed(current), "1.0")

	if item.Action != domain.ActionUnchanged || item.BackupBeforeWrite || hasExactReason(item, editReason) {
		t.Errorf("Action = %v, backup = %v, Reasons %q; an unedited file with an old-shape record is not an edit",
			item.Action, item.BackupBeforeWrite, item.Reasons)
	}
}

func TestClassifyAgent_StoredRecordWithoutNodes_EditIsStillReportedNamingTheTopLevelRegion(t *testing.T) {
	recorded := ownedRecord("sha256:recorded", "Identity", "i1", "Constraints", "c1")
	current := nodeRecord("sha256:edited", []string{"Identity", "i2", "Constraints", "c1"}, nodeWorkflowKey, "Workflow:alpha", "w2")

	item := buildEditAgentItem(t, agentEntry(recorded), editDeployed(current), "1.0")

	want := editReason + " (regions: Identity)"
	if !hasExactReason(item, want) {
		t.Errorf("Reasons = %q; want %q", item.Reasons, want)
	}
	if item.Action != domain.ActionUpdate || !item.BackupBeforeWrite {
		t.Errorf("Action = %v, backup = %v; want an update with a backup", item.Action, item.BackupBeforeWrite)
	}
}
