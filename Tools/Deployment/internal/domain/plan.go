package domain

// RunMode distinguishes the available top-level flows.
type RunMode string

const (
	// ModeDeployWorkspace deploys agents, skills, and hooks to a workspace for the first time.
	ModeDeployWorkspace RunMode = "deploy-workspace"
	// ModeUpdateWorkspace updates an existing workspace deployment to the latest source versions.
	ModeUpdateWorkspace RunMode = "update-workspace"
	// ModeUpdateWorkflows replaces the workflow set in an already-deployed orchestrator.
	ModeUpdateWorkflows RunMode = "update-workflows"
	// ModePromoteToGeneric generates a generic agent source file from a harness-only agent.
	// It is never triggered by an Update run; it is always an explicit, opt-in command.
	ModePromoteToGeneric RunMode = "promote-to-generic"
	// ModeTransformHarness moves the whole deployment of a workspace root (agents, skills and
	// hook bundles) from one harness to another. Never triggered by an Update run.
	ModeTransformHarness RunMode = "transform-harness"

	// ModeDeployAgents deploys a user-chosen mix of subagents, utility agents, and
	// standalone agents plus the skills they require. It asks no workflow or hook
	// question and never rewrites the deployed orchestrator.
	ModeDeployAgents RunMode = "deploy-agents"

	// ModeDeployHooks deploys hook bundles alone. It asks no agent, model, or workflow
	// question and never rewrites the deployed orchestrator.
	ModeDeployHooks RunMode = "deploy-hooks"
)

// PlanAction is the intended deployment action for one artifact.
type PlanAction string

const (
	ActionCreate    PlanAction = "create"
	ActionUpdate    PlanAction = "update"    // stale on at least one version field
	ActionUnchanged PlanAction = "unchanged"
	ActionConflict  PlanAction = "locally-modified"
)

// VersionDelta records one independent staleness comparison.
// Field is one of: "version", "harness_version", "injections_version".
type VersionDelta struct {
	Field    string
	Deployed string
	Source   string
}

// LocalModification records the hash comparison that triggered an ActionConflict classification.
type LocalModification struct {
	RecordedHash    string // from the manifest; empty when ManifestMissing
	CurrentHash     string
	ManifestMissing bool // true => conservative classification when no manifest is present
}

// ConflictDecision is the user's answer for one locally-modified file. The zero value is the
// empty string, which is never a valid decision: an ActionConflict item with no decision is a
// programming error (deploy.ErrUndecidedConflict).
type ConflictDecision string

const (
	DecisionOverwrite           ConflictDecision = "overwrite"
	DecisionSkip                ConflictDecision = "skip"
	DecisionBackupThenOverwrite ConflictDecision = "backup-then-overwrite"
)

// PlanItem is one artifact's planned deployment action, fully renderable before any write.
type PlanItem struct {
	Ref        ArtifactRef
	SourcePath string
	// TargetPath is relative to the deployment root, which the executor resolves (CD-12).
	TargetPath string
	Action     PlanAction
	Stale      []VersionDelta     // non-empty only for ActionUpdate; names every field that drove it
	Model      ModelSelection     // agents only
	Conflict   *LocalModification // non-nil only for ActionConflict
	// Reasons are the causes of this item's action, in the order they were added. Nothing
	// replaces an earlier reason.
	Reasons []string
	// Warnings are advisory notes that do not change the action.
	Warnings []string
	// BackupBeforeWrite: the executor backs up the existing file to .mosaic/backups before
	// overwriting it. Set for updates caused by an edit of Deploy-owned content.
	BackupBeforeWrite bool

	// SourceVersion is the source agent's declared version (frontmatter `version`).
	// Non-empty only for agent artifacts whose source file declares a version.
	// The executor copies this into ActionRecord.SourceVersion so the version is
	// visible in the deploy --output json wire contract.
	SourceVersion string

	// RenamedFrom is the workspace-relative path of the manifest-recorded legacy file this
	// item replaces (GHCP X.md -> X.agent.md) when the target path is absent and the agent's
	// deployed state was read from that file. Empty for every other item.
	RenamedFrom string

	// ExistingPath is the deployment-root-relative path of the existing file this item's deployed
	// state was read from when it differs from TargetPath (same root as TargetPath); ""
	// otherwise. The executor still writes to TargetPath and decisions stay keyed by
	// TargetPath; it is used for display.
	ExistingPath string

	// SkipReason is the reason recorded when this item ends skipped: copied to
	// ActionRecord.Reason and used as the Detail of its "Skipped files" gap. Set by the app's
	// conflict-decision step for every conflict item decided skip, and before it for skips Deploy
	// decides itself (unreadable required agent in workflow update).
	SkipReason string
}

// PathOnDisk returns ExistingPath when non-empty, else TargetPath.
func (it PlanItem) PathOnDisk() string {
	if it.ExistingPath != "" {
		return it.ExistingPath
	}
	return it.TargetPath
}

// ExistingFileSuffix is the display suffix naming the existing file of an item whose file sits
// under another name than its target path; "" otherwise.
func ExistingFileSuffix(it PlanItem) string {
	if it.ExistingPath == "" {
		return ""
	}
	return " (existing file: " + it.ExistingPath + ")"
}

// BackupThenReplaceText states, in plan and preview texts, that the current file is backed up
// and then overwritten.
const BackupThenReplaceText = "backs up the current file to .mosaic/backups, then replaces it"

// BackupThenRemoveText states, in plan and preview texts, that the current file is backed up
// and then deleted.
const BackupThenRemoveText = "backs up the current file to .mosaic/backups, then removes it"

// AddReason appends text to Reasons when it is non-empty and not already present.
func (it *PlanItem) AddReason(text string) {
	it.Reasons = appendDistinct(it.Reasons, text)
}

// AddWarning appends text to Warnings when it is non-empty and not already present.
func (it *PlanItem) AddWarning(text string) {
	it.Warnings = appendDistinct(it.Warnings, text)
}

// appendDistinct appends text to list unless it is empty or already in list.
func appendDistinct(list []string, text string) []string {
	if text == "" {
		return list
	}
	for _, existing := range list {
		if existing == text {
			return list
		}
	}
	return append(list, text)
}

// Plan is the complete, pre-computed description of what a deployment run will do.
// It is fully renderable before any write and carries no mutable state.
type Plan struct {
	Mode          RunMode
	Harness       HarnessRef
	WorkspacePath string
	Scope         Scope
	Items         []PlanItem       // deterministic order: kind, then key
	Gaps          []Gap
	Registrations []RegistrationStep
	Workflows     []string // selected workflow ids, in selection order
	// ConflictReport is the catalog-stack conflict report shown on plan review. The app write
	// paths set it, from the run's report, after the plan is built and before Review; plan
	// building never fills it. Empty when nothing is shadowed.
	ConflictReport ConflictReport
	// Removals are files the run deletes, after backup. Used by the GHCP agent-name migration
	// (deploy flows, transform to a GHCP target) and the GHCP-pair transform.
	Removals []Removal
	// Replacements are existing files the run backs up and overwrites. Used by the GHCP
	// agent-name migration and the GHCP-pair transform.
	Replacements []Replacement
	// DroppedEntries are manifest entries removed before planning, shown on review and in the
	// preview. Nil when none.
	DroppedEntries []DroppedEntry
	// ExperimentalHarnesses are the experimental harnesses the operation involves (target;
	// for transform also the source, source first), shown as warnings on plan review. The
	// app write paths set it before Review; plan building never fills it. Nil when none.
	ExperimentalHarnesses []ExperimentalHarness
	// UnsupportedArtifacts are the artifacts left out of Items because the harness does not
	// support them. Nil when none.
	UnsupportedArtifacts []UnsupportedArtifact
}

// Counts returns the number of items for each PlanAction.
func (p Plan) Counts() map[PlanAction]int {
	result := make(map[PlanAction]int)
	for _, item := range p.Items {
		result[item.Action]++
	}
	return result
}

// Empty reports whether the plan contains no item with an action other than ActionUnchanged.
func (p Plan) Empty() bool {
	for _, item := range p.Items {
		if item.Action != ActionUnchanged {
			return false
		}
	}
	return true
}
