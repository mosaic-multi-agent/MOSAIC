package app_test

// skip_reason_problem_flows_test.go specifies, through the deploy, deploy agents, update and
// workflow update flows, that the reason of a skipped conflict file states what is wrong with
// the file.
//
// Verified behaviours:
//   - A same-name file of unknown origin (the agent's id, no deploy stamp, no manifest record)
//     is described as not written by MOSAIC and never as locally modified.
//   - A MOSAIC-stamped file that was edited and has no manifest record is described as locally
//     modified and never as not written by MOSAIC.
//   - A file that cannot be read as an agent document, without a manifest record, is described
//     as unreadable and never as locally modified.
//   - A hand-made Markdown file at the agent's file name (frontmatter without any id, without a
//     MOSAIC version stamp, without a manifest record) cannot be read as an agent document: it
//     is described as unreadable with its problem (no id), never as locally modified or as not
//     written by MOSAIC. The neutral problem of a cleanly readable unstamped file is specified
//     on Codex in skip_reason_codex_test.go.
//   - Workflow update: an unreadable required agent is skipped by Deploy itself without asking,
//     even when --conflict overwrite is given; its reason says the file could not be read and
//     that Deploy decided, and claims no user choice. One "Skipped files" entry, real and dry.

import (
	"testing"

	"mosaic-deploy/internal/domain"
)

// srMakeModifiedUnrecorded edits the deployed, stamped subagent file and drops its manifest
// record, so no record vouches for the file.
func srMakeModifiedUnrecorded(t *testing.T, ws string) {
	t.Helper()
	waMakeModified(t, ws, hClaude)
	gamDropEntry(t, ws, waAgent, waAgentRel(t, hClaude))
}

// srMakeUnreadableUnrecorded replaces the subagent file with a file that is no agent document
// and drops its manifest record.
func srMakeUnreadableUnrecorded(t *testing.T, ws string) {
	t.Helper()
	waMakeUnreadable(t, ws, hClaude)
	gamDropEntry(t, ws, waAgent, waAgentRel(t, hClaude))
}

// srHandMadeBody is an agent-like Markdown document written by hand: frontmatter without any id
// and without any MOSAIC version stamp, so it cannot be read as an agent document.
const srHandMadeBody = "---\nname: my-own-runner\ndescription: Written by hand.\n---\nHand-made instructions.\n"

// srProblemNoId names the read problem of a frontmatter without an id.
const srProblemNoId = "no id"

// srMakeHandMadeUnrecorded replaces the subagent file with a hand-made, unstamped file that
// carries no id, and drops its manifest record.
func srMakeHandMadeUnrecorded(t *testing.T, ws string) {
	t.Helper()
	rel := waAgentRel(t, hClaude)
	gamWrite(t, ws, rel, srHandMadeBody)
	gamDropEntry(t, ws, waAgent, rel)
}

func TestSkipReason_HandMadeFileWithoutId_IsDescribedAsUnreadable(t *testing.T) {
	flows := srFlowsNamed("deploy", "deploy-agents", "update")
	forEachSkipReasonFlow(t, flows, []bool{false, true}, func(t *testing.T, f srFlow, dry bool) {
		ws := waWorkspace(t, hClaude)
		srMakeHandMadeUnrecorded(t, ws)

		r := srRun(t, f, ws, srUnanswered(), srOpts{dry: dry, conflict: domain.DecisionSkip})

		srAssertReason(t, r, []string{srProblemUnreadable, srProblemNoId, srCauseOption},
			[]string{srProblemModified, srProblemForeign, srProblemNoRecord, srOldText})
	})
}

func TestSkipReason_ForeignSameNameFile_IsDescribedAsNotWrittenByMosaic(t *testing.T) {
	forEachSkipReasonFlow(t, srFlows(), []bool{false, true}, func(t *testing.T, f srFlow, dry bool) {
		ws := srForeignWorkspace(t)

		r := srRun(t, f, ws, srUnanswered(), srOpts{dry: dry, conflict: domain.DecisionSkip})

		srAssertReason(t, r, []string{srProblemForeign, srCauseOption}, []string{srProblemModified, srOldText})
	})
}

func TestSkipReason_StampedFileEditedWithoutRecord_IsDescribedAsLocallyModified(t *testing.T) {
	flows := srFlowsNamed("deploy", "deploy-agents", "update")
	forEachSkipReasonFlow(t, flows, []bool{false, true}, func(t *testing.T, f srFlow, dry bool) {
		ws := waWorkspace(t, hClaude)
		srMakeModifiedUnrecorded(t, ws)

		r := srRun(t, f, ws, srUnanswered(), srOpts{dry: dry, conflict: domain.DecisionSkip})

		srAssertReason(t, r, []string{srProblemModified, srCauseOption}, []string{srProblemForeign, srOldText})
	})
}

func TestSkipReason_UnreadableFileWithoutRecord_IsDescribedAsUnreadable(t *testing.T) {
	flows := srFlowsNamed("deploy", "deploy-agents", "update")
	forEachSkipReasonFlow(t, flows, []bool{false, true}, func(t *testing.T, f srFlow, dry bool) {
		ws := waWorkspace(t, hClaude)
		srMakeUnreadableUnrecorded(t, ws)

		r := srRun(t, f, ws, srUnanswered(), srOpts{dry: dry, conflict: domain.DecisionSkip})

		srAssertReason(t, r, []string{srProblemUnreadable, srCauseOption}, []string{srProblemModified, srOldText})
	})
}

func TestSkipReason_WorkflowUpdateUnreadableRequiredAgent_DeployDecidesWithoutAsking(t *testing.T) {
	flows := srFlowsNamed("workflow-update")
	forEachSkipReasonFlow(t, flows, []bool{false, true}, func(t *testing.T, f srFlow, dry bool) {
		ws := waWorkspace(t, hClaude)
		waMakeUnreadable(t, ws, hClaude)
		stub := srUnanswered()

		r := srRun(t, f, ws, stub, srOpts{dry: dry, conflict: domain.DecisionOverwrite})

		if srPrompted(t, stub) {
			t.Errorf("the conflict prompt was raised for the unreadable %s; Deploy decides this skip itself", waAgent)
		}
		srAssertReason(t, r, []string{srProblemUnreadable, srCauseDeploy},
			[]string{srChoiceClaim, srCauseOption, srCauseCouldNotAsk, srProblemModified, srOldText})
	})
}
