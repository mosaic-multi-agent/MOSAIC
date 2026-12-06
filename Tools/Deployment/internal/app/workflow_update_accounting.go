package app

// workflow_update_accounting.go holds the per-agent accounting of the workflow-only update:
// every non-orchestrator agent the selected workflows reference ends created, kept, or not
// deployed, and none leaves the run without a record.

import "mosaic-deploy/internal/domain"

const (
	workflowKeptReason = "already deployed; workflow update leaves it as it is"

	workflowForeignSkipReason = "not deployed: the file at the target path carries this agent's id but was not written by MOSAIC, and the user chose to skip it"

	workflowUnreadableSkipReason = "not deployed: the existing file at the target path could not be read/parsed"
)

// workflowUpdateAdmission carries what accountWorkflowUpdateItems needs to account for the
// plan items of a workflow update.
type workflowUpdateAdmission struct {
	OrchestratorKey   string
	NewAgentKeys      map[string]bool                         // keys of newlyRequiredAgents
	NewSkillKeys      map[string]bool                         // newlyRequiredSkillKeys
	RequiredAgentKeys map[string]bool                         // non-orchestrator-role agents of the resolved set
	DeployedState     map[string]domain.DeployedArtifactState // the probe result, keyed by planned path
	AdmitsExtra       func(domain.PlanItem) bool              // orchestrator-script admission; nil = none
}

// workflowUpdateAccount is the result of accountWorkflowUpdateItems.
type workflowUpdateAccount struct {
	Items   []domain.PlanItem                  // items for review, conflict handling and execution
	Decided map[string]domain.ConflictDecision // pre-set decisions keyed by TargetPath; never nil
}

// accountWorkflowUpdateItems accounts for every plan item of a workflow update. Item order is
// preserved. Pure.
//
// Admitted items (orchestrator, script, creates of new agents and skills) pass through. A
// required agent whose same-name file is of unknown origin goes to the conflict prompt; one
// whose file cannot be read is skipped without a question; any other required agent is kept as
// an unchanged item that is never written. Everything else is dropped.
func accountWorkflowUpdateItems(items []domain.PlanItem, in workflowUpdateAdmission) workflowUpdateAccount {
	out := workflowUpdateAccount{Decided: map[string]domain.ConflictDecision{}}
	for _, item := range items {
		required := item.Ref.Kind == domain.ArtifactAgent && in.RequiredAgentKeys[item.Ref.Key]
		state := in.DeployedState[item.TargetPath]
		conflict := item.Action == domain.ActionConflict
		switch {
		case required && conflict && state.Foreign:
			item.SkipReason = workflowForeignSkipReason
			out.Items = append(out.Items, item)
		case admittedAsIs(item, in):
			out.Items = append(out.Items, item)
		case required && conflict && state.ParseFailed:
			item.SkipReason = workflowUnreadableSkipReason
			if state.ParseProblem != "" {
				item.SkipReason += ": " + state.ParseProblem
			}
			out.Decided[item.TargetPath] = domain.DecisionSkip
			out.Items = append(out.Items, item)
		case required:
			out.Items = append(out.Items, keptItem(item))
		}
	}
	return out
}

// admittedAsIs reports whether the item reaches conflict handling and execution as planned.
func admittedAsIs(item domain.PlanItem, in workflowUpdateAdmission) bool {
	if admitWorkflowUpdateItem(item, in.OrchestratorKey, in.NewAgentKeys, in.NewSkillKeys) {
		return true
	}
	return in.AdmitsExtra != nil && in.AdmitsExtra(item)
}

// keptItem turns the planned item of an already-deployed agent into an unchanged item that
// names the file on disk, carries only the kept reason and instructs no write, backup, rename
// or version stamp.
func keptItem(item domain.PlanItem) domain.PlanItem {
	onDisk := item.ExistingPath
	if item.RenamedFrom != "" {
		onDisk = item.RenamedFrom
	}
	return domain.PlanItem{
		Ref:           item.Ref,
		SourcePath:    item.SourcePath,
		TargetPath:    item.TargetPath,
		Action:        domain.ActionUnchanged,
		Model:         item.Model,
		Reasons:       []string{workflowKeptReason},
		SourceVersion: item.SourceVersion,
		ExistingPath:  onDisk,
	}
}

// isKeptWorkflowItem reports whether the item is an agent kept as it is by a workflow update:
// it is never migrated, renamed or written.
func isKeptWorkflowItem(item domain.PlanItem) bool {
	return item.Action == domain.ActionUnchanged && len(item.Reasons) == 1 && item.Reasons[0] == workflowKeptReason
}

// noteWorkflowUpdateSkips adds the SkipReason of every item whose decision in conflicts is
// DecisionSkip to the item's Reasons. Mutates items in place; nothing else changes.
func noteWorkflowUpdateSkips(items []domain.PlanItem, conflicts map[string]domain.ConflictDecision) {
	for i := range items {
		item := &items[i]
		if item.SkipReason != "" && conflicts[item.TargetPath] == domain.DecisionSkip {
			item.AddReason(item.SkipReason)
		}
	}
}

// requiredAgentKeys returns the keys of the non-orchestrator agents of the resolved set.
func requiredAgentKeys(agents []domain.Agent) map[string]bool {
	keys := make(map[string]bool, len(agents))
	for _, a := range agents {
		if a.Role != domain.RoleOrchestrator {
			keys[a.Key] = true
		}
	}
	return keys
}

// workflowSkipGapDetail is the "Skipped files" detail of a skipped item: its SkipReason when
// it has one, else the local-modification text.
func workflowSkipGapDetail(item domain.PlanItem) string {
	if item.SkipReason != "" {
		return item.SkipReason
	}
	return "file was locally modified and the user chose to skip it"
}
