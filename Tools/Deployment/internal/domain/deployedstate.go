package domain

// DeployedArtifactState describes what is actually present on disk at one target path.
// It is produced by the app layer (which owns all I/O) and consumed by the planner, which
// uses it as the sole source of truth for version comparison and on-disk presence.
//
// The zero value represents a valid "absent" state, so map lookups for unknown paths behave
// correctly without a separate absence sentinel.
type DeployedArtifactState struct {
	Present                       bool
	ParseFailed                   bool              // true when the file exists on disk and is identifiable as MOSAIC-managed
	                                                // but its frontmatter could not be parsed. When true, Present is also true.
	                                                // ContentHash is still set (computed from raw bytes), but all version fields are empty.
	ContentHash                   string            // "sha256:<hex>"; empty when !Present
	Version                       string            // frontmatter `version` scalar, verbatim; "" when absent or unparseable
	HarnessVersion                string            // frontmatter `mosaic_harness_version` scalar (or legacy `mosaic_transform_version` fallback), verbatim
	InjectionsVersion             string            // injection version from InjectionHarness-class region tag attribute (or legacy frontmatter fallback)
	OrchestratorInjectionsVersion string            // version tag of the OrchestratorHarnessConstraints region; "" when the region is absent or untagged
	ToolMappingsVersion           string            // frontmatter `tool_mappings_version` scalar, verbatim; "" when absent
	ModelID                       string            // frontmatter model scalar under the harness's ModelKey, verbatim; "" when absent, unparseable, or the harness emits no model
	Workflows                     DeployedWorkflows // non-nil only when the file carries workflow section markers
	ProtocolVersion               string            // version from the `version` attribute on the deployed <CommunicationProtocol type="managed"> region's opening tag; "" when absent, region missing, or file unparseable
	BundleVersion                 string            // frontmatter `bundle_version` scalar, verbatim; "" when absent, unparseable, or the file received no bundle region

	// InfrastructureDeclarations lists the infrastructure agent declarations found in the file;
	// non-nil only when the file declares at least one.
	InfrastructureDeclarations DeployedInfrastructureDeclarations

	// HasInjectionRegion reports whether the deployed file's body contains at least one region
	// whose class is mosaic.InjectionHarness. When false, AgentStaleness skips the
	// InjectionsVersion comparison to prevent false-positive staleness reports for agents
	// with no injected content.
	//
	// Populated by the probe layer (app/deployedstate.go) during extraction.
	// The zero value (false) means "no injection region found or file absent."
	HasInjectionRegion bool

	// DecodeNotices carries non-fatal decode observations from the funnel's decode report,
	// rendered as human-readable strings by decodeReportNotices in deployed_read.go.
	// Non-nil only for successfully decoded files that produced at least one report entry
	// (e.g. a Codex agent with no developer_instructions raises EntryMissingInstructions).
	// Nil for Markdown harnesses (identity decode produces no entries) and for absent or
	// unreadable files. Callers in deploy.go / update.go / workflow_update.go emit these
	// through s.deps.Logger.Event so they reach the run log.
	DecodeNotices []string

	// HasOrchestratorInjectionRegion reports whether the deployed file's body contains an
	// OrchestratorHarnessConstraints managed region. It gates the orchestrator injection
	// version comparison in AgentStaleness.
	HasOrchestratorInjectionRegion bool

	// ParseProblem describes why a present file at the planned target path could not be
	// used: the parse error text (for docformat format errors: "frontmatter: line N: ...: \"excerpt\""),
	// "no frontmatter", or "frontmatter has no id". Non-empty only when ParseFailed is true;
	// "" for every other state.
	ParseProblem string

	// Owned is the Deploy-owned content record recomputed from the file on disk; nil when the
	// file is absent or the record could not be computed (ParseFailed agents).
	Owned *OwnedContent

	// Tools is the deployed agent's frontmatter value under the harness's tools key; nil when
	// the file is absent, its frontmatter cannot be parsed, the key is absent, or the artifact
	// is not an agent. Read by the plan-time tools reasons.
	Tools *FieldValue

	// ExistingPath is the deployment-root-relative path of the file this state was read from
	// when it is not the planned target path (an agent file found by id under another name).
	// "" when the state was read at the planned path, for recorded-legacy states, and when absent.
	ExistingPath string

	// Foreign is true when the file at the planned path carries this agent's numeric id but is
	// not corroborated (idMatchEvidence.corroborated), also when a corroborated copy exists under
	// another name. Present is true, ParseFailed is false and ExistingPath is "" when Foreign is true.
	Foreign bool
}

// HasVersionInfo reports whether the deployed file carries at least one readable version stamp.
// A present file with no version info cannot be proven current and is treated as stale.
func (s DeployedArtifactState) HasVersionInfo() bool {
	return s.Version != "" || s.HarnessVersion != "" || s.InjectionsVersion != "" || s.OrchestratorInjectionsVersion != ""
}

// DeployedWorkflow is one workflow block found in a deployed orchestrator, paired with the
// version found in that block's `version` attribute on its opening tag.
type DeployedWorkflow struct {
	ID      string // from <Workflow type="core" name="<id>">
	Version string // from the `version` attribute on the section's opening tag; empty when absent
}

// DeployedWorkflows is the ordered, deduplicated list of workflow blocks in a deployed file,
// in first-occurrence order.
type DeployedWorkflows []DeployedWorkflow

// IDs returns the workflow IDs in order.
func (w DeployedWorkflows) IDs() []string {
	if len(w) == 0 {
		return nil
	}
	ids := make([]string, len(w))
	for i, wf := range w {
		ids[i] = wf.ID
	}
	return ids
}

// Version returns the deployed version for id; the second result is false when id is not
// present in the deployed file.
func (w DeployedWorkflows) Version(id string) (string, bool) {
	for _, wf := range w {
		if wf.ID == id {
			return wf.Version, true
		}
	}
	return "", false
}
