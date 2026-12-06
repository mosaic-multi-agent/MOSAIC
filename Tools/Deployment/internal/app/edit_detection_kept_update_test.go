package app_test

// edit_detection_kept_update_test.go specifies how Update reports a hand edit of a workflow that
// the catalog stack does not supply and that Deploy therefore keeps as deployed: the edit is not
// an edit of Deploy-owned content, so there is no edit reason and no backup, while the warning
// that the workflow is kept stays. Edits of everything else Deploy owns in the same file are
// still reported, and the updates after the first are clean.

import (
	"testing"

	"mosaic-deploy/internal/domain"
)

func TestUpdateKept_RoutingTableEditedInBothOrchestratorFiles_IsNotAnOwnedEdit(t *testing.T) {
	h := kdHarness()
	ws := kdDeploy(t, h, kdOrch, kdScript)
	editedOrch := kdEditKept(t, h, ws, kdOrch)
	editedScript := kdEditKept(t, h, ws, kdScript)

	spy, sum := owUpdate(t, h, ws, false)

	kdScenarioOf(t, h, ws, kdOrch, editedOrch, spy, sum).requireNoEdit(t)
	kdScenarioOf(t, h, ws, kdScript, editedScript, spy, sum).requireNoEdit(t)
	kdRequireKeptWarning(t, sum, kdID)
	kdRequireFileHolds(t, h, ws, kdOrch, kdNewCell)
	kdRequireFileHolds(t, h, ws, kdScript, kdNewCell)
}

func TestUpdateKept_UneditedKeptWorkflow_IsNotAnOwnedEdit(t *testing.T) {
	h := kdHarness()
	ws := kdDeploy(t, h, kdOrch, kdScript)

	spy, sum := owUpdate(t, h, ws, true)

	kdRequireCleanPlan(t, spy, "nothing was edited")
	kdRequireKeptWarning(t, sum, kdID)
}

func TestUpdateKept_KeptEditBesideCatalogWorkflowEdit_ReportsOnlyTheCatalogWorkflow(t *testing.T) {
	h := kdHarness()
	ws := kdDeploy(t, h, kdOrch, kdScript)
	kdEditKept(t, h, ws, kdOrch)
	edited := owEditBody(t, h, ws, kdOrch, func(s string) string {
		return owReplaceOnce(t, s, "## Parity Flow Workflow", "## Parity Flow Workflow, edited here")
	})
	editedScript := kdEditKept(t, h, ws, kdScript)

	spy, sum := owUpdate(t, h, ws, false)

	kdScenarioOf(t, h, ws, kdOrch, edited, spy, sum).requireEdit(t, owEditReason+" (regions: "+kdOwnedWF+")")
	kdScenarioOf(t, h, ws, kdScript, editedScript, spy, sum).requireNoEdit(t)
}

func TestUpdateKept_KeptEditBesideOutsideRegionEdit_ReportsOnlyTheOutsideText(t *testing.T) {
	h := kdHarness()
	ws := kdDeploy(t, h, kdOrch, kdScript)
	kdEditKept(t, h, ws, kdOrch)
	edited := owEditBody(t, h, ws, kdOrch, owOutsideEdit(t))

	spy, sum := owUpdate(t, h, ws, false)

	kdScenarioOf(t, h, ws, kdOrch, edited, spy, sum).requireEdit(t, owEditReason+" (regions: "+domain.OutsideRegionsName+")")
}

func TestUpdateKept_KeptIdHeldByOneFileOnly_NeitherFileReportsAnEdit(t *testing.T) {
	h := kdHarness()
	ws := kdDeploy(t, h, kdScript)
	editedScript := kdEditKept(t, h, ws, kdScript)

	spy, sum := owUpdate(t, h, ws, false)

	kdScenarioOf(t, h, ws, kdScript, editedScript, spy, sum).requireNoEdit(t)
	kdScenarioOf(t, h, ws, kdOrch, nil, spy, sum).requireNoEdit(t)
	kdRequireKeptWarning(t, sum, kdID)
}

func TestUpdateKept_KeptEditWithOwnedEditInTheOtherFile_ReportsOnlyTheOwnedEdit(t *testing.T) {
	h := kdHarness()
	ws := kdDeploy(t, h, kdOrch)
	editedOrch := kdEditKept(t, h, ws, kdOrch)
	editedScript := owEditBody(t, h, ws, kdScript, owOutsideEdit(t))

	spy, sum := owUpdate(t, h, ws, false)

	kdScenarioOf(t, h, ws, kdOrch, editedOrch, spy, sum).requireNoEdit(t)
	kdScenarioOf(t, h, ws, kdScript, editedScript, spy, sum).requireEdit(t, owEditReason+" (regions: "+domain.OutsideRegionsName+")")
}

func TestUpdateKept_SecondAndThirdUpdateAfterKeptEdit_AreClean(t *testing.T) {
	h := kdHarness()
	ws := kdDeploy(t, h, kdOrch, kdScript)
	kdEditKept(t, h, ws, kdOrch)
	kdEditKept(t, h, ws, kdScript)
	owUpdate(t, h, ws, false)

	second, _ := owUpdate(t, h, ws, false)
	third, sum := owUpdate(t, h, ws, true)

	kdRequireCleanPlan(t, second, "the first update left the kept edit alone, so the next update is clean")
	kdRequireCleanPlan(t, third, "later updates stay clean")
	kdRequireKeptWarning(t, sum, kdID)
	kdRequireFileHolds(t, h, ws, kdOrch, kdNewCell)
}

func TestUpdateKept_SecondUpdateAfterKeptEditAndOwnedEdit_IsClean(t *testing.T) {
	h := kdHarness()
	ws := kdDeploy(t, h, kdOrch, kdScript)
	kdEditKept(t, h, ws, kdOrch)
	owEditBody(t, h, ws, kdOrch, owOutsideEdit(t))
	owUpdate(t, h, ws, false)

	spy, _ := owUpdate(t, h, ws, true)

	kdRequireCleanPlan(t, spy, "the owned edit was replaced by the first update, so the next update is clean")
	kdRequireFileHolds(t, h, ws, kdOrch, kdNewCell)
}
