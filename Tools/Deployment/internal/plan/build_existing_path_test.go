package plan_test

// build_existing_path_test.go verifies that the planner names the file actually on disk for an
// agent whose deployed state was read from a file under another name, and that a state of a
// same-name file of unknown origin is classified as a conflict.
//
// Verified behaviours:
//   - A present state with an on-disk path different from the planned path gives an item that
//     carries that path and whose first reason names it; the item still targets the planned path.
//   - The action and the other reasons stay as before (a parse-failed state still conflicts).
//   - A state without an on-disk path gives an item without one and no found-by-id reason.
//   - A present state flagged foreign (same-name file, unknown origin) is a conflict and the item
//     carries no on-disk path.

import (
	"context"
	"strings"
	"testing"

	"mosaic-deploy/internal/domain"
	"mosaic-deploy/internal/plan"
)

const (
	existingPathTarget = "agents/corrupted-agent.md"
	existingPathOnDisk = "agents/renamed-by-user.md"
)

// buildExistingPathItem runs the real planner for the one agent of buildParseFailedInput whose
// deployed state at the planned path is the given state, and returns the agent's plan item.
func buildExistingPathItem(t *testing.T, state domain.DeployedArtifactState) domain.PlanItem {
	t.Helper()
	input := buildParseFailedInput(absentSnapshot(), map[string]domain.DeployedArtifactState{
		existingPathTarget: state,
	})
	result, err := plan.New().Build(context.Background(), input)
	if err != nil {
		t.Fatalf("Build returned unexpected error: %v", err)
	}
	item, found := findItem(result.Items, "corrupted-agent")
	if !found {
		t.Fatal("plan item for corrupted-agent not found")
	}
	return item
}

func TestClassifyAgentItem_StateReadFromOtherPath_ItemCarriesOnDiskPath(t *testing.T) {
	state := domain.DeployedArtifactState{
		Present: true, ContentHash: "sha256:onDisk", Version: "1.0", ExistingPath: existingPathOnDisk,
	}

	item := buildExistingPathItem(t, state)

	if item.ExistingPath != existingPathOnDisk {
		t.Errorf("ExistingPath = %q, want %q", item.ExistingPath, existingPathOnDisk)
	}
	if item.TargetPath != existingPathTarget {
		t.Errorf("TargetPath = %q, want the planned path %q: the write target does not change", item.TargetPath, existingPathTarget)
	}
}

func TestClassifyAgentItem_StateReadFromOtherPath_FirstReasonNamesFileOnDisk(t *testing.T) {
	state := domain.DeployedArtifactState{
		Present: true, ContentHash: "sha256:onDisk", Version: "1.0", ExistingPath: existingPathOnDisk,
	}

	item := buildExistingPathItem(t, state)

	want := "deployed file found by id at " + existingPathOnDisk
	if len(item.Reasons) == 0 || item.Reasons[0] != want {
		t.Errorf("Reasons = %q, want the first reason %q", item.Reasons, want)
	}
}

func TestClassifyAgentItem_ParseFailedStateReadFromOtherPath_StaysConflictWithItsReasonNamingFileOnDisk(t *testing.T) {
	state := parseFailedDeployedState("sha256:currentbytes")
	state.ExistingPath = existingPathOnDisk

	item := buildExistingPathItem(t, state)

	if item.Action != domain.ActionConflict {
		t.Errorf("Action = %v, want conflict as before", item.Action)
	}
	if len(item.Reasons) < 2 || !strings.Contains(item.Reasons[0], existingPathOnDisk) {
		t.Fatalf("Reasons = %q, want the first to name %q", item.Reasons, existingPathOnDisk)
	}
	if item.Reasons[1] != "deployed file could not be read/parsed" {
		t.Errorf("second reason = %q, want the unchanged parse-failure reason", item.Reasons[1])
	}
	for _, r := range item.Reasons {
		if strings.Contains(r, existingPathTarget) {
			t.Errorf("reason %q names the planned path %q where no file exists", r, existingPathTarget)
		}
	}
}

func TestClassifyAgentItem_StateReadAtPlannedPath_HasNoOnDiskPathAndNoFoundByIDReason(t *testing.T) {
	state := domain.DeployedArtifactState{Present: true, ContentHash: "sha256:onDisk", Version: "1.0"}

	item := buildExistingPathItem(t, state)

	if item.ExistingPath != "" {
		t.Errorf("ExistingPath = %q, want empty for a file at the planned path", item.ExistingPath)
	}
	for _, r := range item.Reasons {
		if strings.Contains(r, "found by id") {
			t.Errorf("reason %q says found by id for a file at the planned path", r)
		}
	}
}

func TestClassifyAgentItem_ForeignSameNameFile_IsConflictWithoutOnDiskPath(t *testing.T) {
	state := domain.DeployedArtifactState{Present: true, Foreign: true, ContentHash: "sha256:unknownOrigin"}

	item := buildExistingPathItem(t, state)

	if item.Action != domain.ActionConflict {
		t.Errorf("Action = %v, want conflict: a file of unknown origin at the target path is never replaced silently", item.Action)
	}
	if item.ExistingPath != "" {
		t.Errorf("ExistingPath = %q, want empty: the file sits at the target path", item.ExistingPath)
	}
}
