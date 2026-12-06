package app_test

// edit_detection_kept_workflows_test.go specifies how Update workflows reports a hand edit of a
// selected custom workflow, one the catalog stack does not supply and the run therefore keeps as
// deployed: the edit is not an edit of Deploy-owned content, so the reviewed plan carries no
// edit reason and no backup, while an edit of other Deploy-owned content in the same file is
// still reported, and a run after the first is clean. An unselected custom workflow is removed
// rather than kept and is not covered here.

import (
	"strings"
	"testing"

	"mosaic-deploy/internal/domain"
)

const (
	wkOldCell = "| 1 | 2 | 3 | 4 |"
	wkNewCell = "| 1 | 2 | 3 | 5 |"
)

// wkRecordOwned re-records the Deploy-owned content record of an orchestrator-role file as the
// record of the file on disk, the way the deploy that wrote the planted blocks would have.
func wkRecordOwned(t *testing.T, ws, key string) {
	t.Helper()
	h := kdHarness()
	rec := owCanonicalRecord(t, h, gamRead(t, ws, wpsRel(t, hClaude, key)))
	m := gamManifest(t, ws)
	for i, e := range m.Entries {
		if e.Ref.Kind == domain.ArtifactAgent && e.Ref.Key == key {
			m.Entries[i].Owned = rec
		}
	}
	gamSaveManifest(t, ws, m)
}

// wkWorkspace plants the custom blocks and records the files as the deploy that wrote them.
func wkWorkspace(t *testing.T, inOrch, inScript []string) string {
	t.Helper()
	ws := wukWorkspace(t, inOrch, inScript)
	for _, key := range wpsPairKeys {
		wkRecordOwned(t, ws, key)
	}
	return ws
}

// wkEdit replaces old by repl in the deployed file of the key and fails when old is absent.
func wkEdit(t *testing.T, ws, key, old, repl string) {
	t.Helper()
	rel := wpsRel(t, hClaude, key)
	gamWrite(t, ws, rel, owReplaceOnce(t, string(gamRead(t, ws, rel)), old, repl))
}

// wkItem returns the item of the agent key in the plan the run reviewed; ok is false when the
// run reviewed no plan or the plan holds no item of the key.
func wkItem(c *wukChecklist, key string) (domain.PlanItem, bool) {
	if len(c.plans) == 0 {
		return domain.PlanItem{}, false
	}
	for _, it := range c.plans[0].Items {
		if it.Ref.Kind == domain.ArtifactAgent && it.Ref.Key == key {
			return it, true
		}
	}
	return domain.PlanItem{}, false
}

// wkRequireNoEdit fails when the reviewed plan reports an edit of the key's file or backs it up,
// or when the run took a backup of it.
func wkRequireNoEdit(t *testing.T, ws string, c *wukChecklist, key string) {
	t.Helper()
	wkRequireCleanReview(t, c, key)
	if got := len(gamBackups(t, ws, wpsRel(t, hClaude, key))); got != 0 {
		t.Errorf("%s: %d backups taken, want none", key, got)
	}
}

// wkRequireCleanReview fails when the reviewed plan reports an edit of the key's file or backs
// it up. A run that reviewed no plan reports nothing.
func wkRequireCleanReview(t *testing.T, c *wukChecklist, key string) {
	t.Helper()
	if it, ok := wkItem(c, key); ok && (hasEditReason(it) || it.BackupBeforeWrite) {
		t.Errorf("%s: reasons %q, backup %v; the file is clean or holds only an edit inside a kept workflow",
			key, it.Reasons, it.BackupBeforeWrite)
	}
}

// wkRequireKeptBlock fails unless the file of the key holds the kept block with the edit.
func wkRequireKeptBlock(t *testing.T, ws, key, wantBlock string) {
	t.Helper()
	blocks := keptBlocksIn(t, key, gamRead(t, ws, wpsRel(t, hClaude, key)))
	requireVerbatim(t, key, blocks, wukIDX, wantBlock)
}

func TestWorkflowUpdateKept_SelectedEditedWorkflow_IsNotAnOwnedEdit(t *testing.T) {
	ws := wkWorkspace(t, []string{wukBlockX}, nil)
	wkEdit(t, ws, wpsOrch, wkOldCell, wkNewCell)
	c := newWukChecklist(wpsFlowParity, wukIDX)

	wukRun(t, ws, c)

	wkRequireNoEdit(t, ws, c, wpsOrch)
	wkRequireNoEdit(t, ws, c, wpsScript)
	wkRequireKeptBlock(t, ws, wpsOrch, strings.Replace(wukBlockX, wkOldCell, wkNewCell, 1))
}

func TestWorkflowUpdateKept_EditedWorkflowInBothFiles_IsNotAnOwnedEditInEither(t *testing.T) {
	ws := wkWorkspace(t, []string{wukBlockWOrch}, []string{wukBlockWScript})
	wkEdit(t, ws, wpsOrch, "WUK-W-ORCH-BODY", "WUK-W-ORCH-BODY, edited")
	wkEdit(t, ws, wpsScript, "WUK-W-SCRIPT-BODY", "WUK-W-SCRIPT-BODY, edited")
	c := newWukChecklist(wpsFlowParity, wukIDW)

	wukRun(t, ws, c)

	wkRequireNoEdit(t, ws, c, wpsOrch)
	wkRequireNoEdit(t, ws, c, wpsScript)
}

func TestWorkflowUpdateKept_WorkflowHeldByOneFileOnly_NeitherFileReportsAnEdit(t *testing.T) {
	ws := wkWorkspace(t, nil, []string{wukBlockZ})
	wkEdit(t, ws, wpsScript, "| 1 |\n", "| 2 |\n")
	c := newWukChecklist(wpsFlowParity, wukIDZ)

	wukRun(t, ws, c)

	wkRequireNoEdit(t, ws, c, wpsOrch)
	wkRequireNoEdit(t, ws, c, wpsScript)
}

func TestWorkflowUpdateKept_KeptEditBesideOwnedEdit_ReportsOnlyTheOwnedEdit(t *testing.T) {
	ws := wkWorkspace(t, []string{wukBlockX}, nil)
	wkEdit(t, ws, wpsOrch, wkOldCell, wkNewCell)
	rel := wpsRel(t, hClaude, wpsOrch)
	gamWrite(t, ws, rel, string(gamRead(t, ws, rel))+"\nOutside edit.\n")
	c := newWukChecklist(wpsFlowParity, wukIDX)

	wukRun(t, ws, c)

	item, ok := wkItem(c, wpsOrch)
	want := owEditReason + " (regions: " + domain.OutsideRegionsName + ")"
	if !ok || !hasExactReasonApp(item, want) || !item.BackupBeforeWrite {
		t.Errorf("reviewed item %+v (found %v); want the reason %q with a backup", item, ok, want)
	}
	wkRequireNoEdit(t, ws, c, wpsScript)
}

func TestWorkflowUpdateKept_SecondRunAfterKeptEdit_IsClean(t *testing.T) {
	ws := wkWorkspace(t, []string{wukBlockX}, nil)
	wkEdit(t, ws, wpsOrch, wkOldCell, wkNewCell)
	wukRun(t, ws, newWukChecklist(wpsFlowParity, wukIDX))
	second := newWukChecklist(wpsFlowParity, wukIDX)

	wukRun(t, ws, second)

	wkRequireCleanReview(t, second, wpsOrch)
	wkRequireCleanReview(t, second, wpsScript)
	wkRequireKeptBlock(t, ws, wpsOrch, strings.Replace(wukBlockX, wkOldCell, wkNewCell, 1))
}

func TestWorkflowUpdateKept_SecondRunAfterKeptEditAndOwnedEdit_IsClean(t *testing.T) {
	ws := wkWorkspace(t, []string{wukBlockX}, nil)
	wkEdit(t, ws, wpsOrch, wkOldCell, wkNewCell)
	rel := wpsRel(t, hClaude, wpsOrch)
	gamWrite(t, ws, rel, string(gamRead(t, ws, rel))+"\nOutside edit.\n")
	wukRun(t, ws, newWukChecklist(wpsFlowParity, wukIDX))
	second := newWukChecklist(wpsFlowParity, wukIDX)

	wukRun(t, ws, second)

	wkRequireCleanReview(t, second, wpsOrch)
	wkRequireCleanReview(t, second, wpsScript)
}

// hasExactReasonApp reports whether the item carries the reason text as one of its reasons.
func hasExactReasonApp(item domain.PlanItem, text string) bool {
	for _, r := range item.Reasons {
		if r == text {
			return true
		}
	}
	return false
}
