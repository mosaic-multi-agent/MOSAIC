package app

// workflow_update.go implements the workflow-only update use case: replacing the workflow set
// embedded in an already-deployed orchestrator. Agents, skills, and hooks that are already
// deployed are never written or version-stamped, but every agent the selected workflows
// reference is accounted for: created by this run (no file, or a same-name file of unknown
// origin the user chose to overwrite or back up), kept (already deployed, logged as
// unchanged), or not deployed (logged as skipped or failed with a reason, listed under
// "Skipped files" in the deployment TODO, and giving the run the completed-with-skips
// outcome). Agents with no file are deployed in the same run, using the deploy-new question flow.

import (
	"context"

	"mosaic-deploy/internal/deploy"
	"mosaic-deploy/internal/domain"
	"mosaic-deploy/internal/logging"
	"mosaic-deploy/internal/plan"
	"mosaic-deploy/internal/todo"
)

// UpdateWorkflows runs the workflow-only update flow. See Service.UpdateWorkflows for the contract.
//
// The narrowed contract:
//   - Already-deployed artifacts (agent, skill, hook files that exist on disk) are never
//     written or version-stamped, regardless of staleness or local modification. Required
//     agents among them are recorded as unchanged; an unreadable agent file is recorded as
//     skipped with its reason.
//   - Agents required by the selected workflows that have no file in the workspace are
//     deployed using the deploy-new question flow: same questions, same order, including
//     tier-level model questions and custom tool mapping.
//   - Skills required by newly-deployed agents that have no file are deployed in the same run.
//   - Model questions are asked only when there is at least one newly-required agent; when
//     every workflow-required agent is already deployed, no model or tool question is asked.
func (s *service) UpdateWorkflows(ctx context.Context, req WorkflowUpdateRequest) (domain.RunSummary, error) {
	harnessID := req.HarnessID
	if harnessID == "" {
		id, err := s.askHarness(ctx)
		if err != nil {
			return domain.RunSummary{}, err
		}
		harnessID = id
	}
	module, err := s.deps.Registry.Resolve(harnessID)
	if err != nil {
		return domain.RunSummary{}, err
	}
	defer module.Close() //nolint:errcheck // best-effort resource release; a close failure must not fail a completed run

	harnessRef := module.Ref()

	workspace := req.WorkspacePath
	if workspace == "" {
		ws, werr := s.askWorkspace(ctx)
		if werr != nil {
			return domain.RunSummary{}, werr
		}
		workspace = ws
	}

	if err := requireExistingWorkspace(workspace); err != nil {
		return domain.RunSummary{}, err
	}

	if err := s.checkTargetPairs(harnessID, workspace); err != nil {
		return domain.RunSummary{}, err
	}

	scope := domain.ScopeProject

	// Load the protocol source once for the run. Failure aborts before any file is written.
	protocol, err := s.loadProtocol()
	if err != nil {
		return domain.RunSummary{}, err
	}

	// Load the deployed-sections bundle once for the run. Failure aborts before any file is written.
	bundle, err := s.loadBundle()
	if err != nil {
		return domain.RunSummary{}, err
	}

	// Build the deployed-agent id index once for this run, before any per-agent probing.
	// Non-nil only when the harness declares a supported agents directory.
	agentsDir := module.Descriptor().Paths.Agents.Project
	var deployedAgentIndex DeployedAgentIndex
	if module.Descriptor().Paths.Agents.Supported && agentsDir != "" {
		var indexNotices []string
		deployedAgentIndex, indexNotices = buildDeployedAgentIndex(workspace, agentsDir, module.Descriptor())
		for _, notice := range indexNotices {
			s.deps.Logger.Event(logging.Event{Level: logging.LevelWarn, Kind: "decode", Message: notice})
		}
	}

	reconciled := loadReconciledManifest(s.deps.Manifest, workspace)
	snap := reconciled.forHarness(module.Ref().ID) // the run sees only its own harness's entries

	// Probe the deployed orchestrator to discover its embedded model and existing workflow set.
	// The orchestrator model is taken from the deployed file.
	var orchState domain.DeployedArtifactState
	var orchTargetPath string
	orchestrator := s.deps.Catalog.Orchestrator()
	if orchPath, pathErr := module.TargetPath(domain.TargetPathRequest{
		Kind:     domain.ArtifactAgent,
		Key:      orchestrator.Key,
		FileName: plan.AgentFileName(module, orchestrator),
		Scope:    scope,
		GOOS:     s.deps.GOOS,
	}); pathErr == nil {
		orchTargetPath = orchPath
		orchState = probeAgentWithRecordedLegacy(workspace, module, snap, orchestrator.Key, orchTargetPath)
		if problem := unreadableAgentProblem(workspace, probedReadPath(workspace, module, snap, orchestrator.Key, orchTargetPath), orchState, module.Descriptor()); problem != "" {
			// An orchestrator file that cannot be read as an agent stays a conflict, as for the
			// other agents, instead of being rewritten as an ordinary update.
			orchState.ParseFailed, orchState.ParseProblem = true, problem
		}
	}

	// Probe the orchestrator-script early: its deployed workflows join the checklist.
	script := s.probeWorkflowScript(module, workspace, scope, snap)
	deployedCustom, err := readKeptWorkflows(workspace, module.Descriptor(), s.deps.Catalog, []deployedOrchestratorFile{
		// An unreadable orchestrator is a conflict (ParseFailed), so its workflows are not read.
		legacyAwareFile(workspace, module, snap, orchestrator.Key, orchTargetPath, orchState.Present && !orchState.ParseFailed),
		legacyAwareFile(workspace, module, snap, script.agent.Key, script.targetPath, script.state.Present),
	})
	if err != nil {
		return domain.RunSummary{}, err
	}

	// Replace semantics: use the user's selection directly. No union with the deployed set.
	// An unset (nil) WorkflowIDs causes the flow to ask through the Interaction port (CD-6).
	workflowIDs := req.WorkflowIDs
	if workflowIDs == nil {
		if req.SkipAll[domain.QWorkflows] {
			workflowIDs = []string{}
		} else {
			// Build the currently-deployed workflow set so the interaction port can mark
			// them for the user — a safety signal for the destructive replace semantics.
			deployedIDs := discoverExistingWorkflows(orchState)
			deployedSet := make(map[string]bool, len(deployedIDs))
			for _, id := range deployedIDs {
				deployedSet[id] = true
			}

			opts := make([]domain.Option, 0)
			for _, cat := range s.deps.Catalog.WorkflowCategories() {
				for _, wf := range cat.Workflows {
					hint := wf.Hint
					if deployedSet[wf.ID] {
						hint = "currently deployed"
					}
					opts = append(opts, domain.Option{
						ID: wf.ID, Label: wf.Name, Description: wf.Description, Hint: hint, Group: cat.Name,
					})
				}
			}
			q := domain.ChoiceQuestion{
				Question: domain.Question{ID: domain.QWorkflows, Title: "Select workflows", AllowSkip: true, AllowSkipAll: true},
				Options:  append(opts, customChecklistOptions(deployedCustom)...),
			}
			ans, err := s.deps.Interaction.SelectMany(ctx, q)
			if err != nil || ans.Status != domain.Answered {
				workflowIDs = []string{}
			} else {
				workflowIDs = ans.OptionIDs
			}
		}
	}

	// Resolve the artifact set from the selected workflow IDs to enumerate target paths for
	// the deployed-state probe. The plan will also resolve internally; this is the app layer's
	// probe-preparation step.
	// Only catalog-supplied ids reach the strict resolvers; selected deployed custom ids are kept.
	selectedIDs := workflowIDs
	workflowIDs, keptIDs, err := classifyExplicitWorkflowIDs(s.deps.Catalog, selectedIDs, deployedCustom.customIDSet())
	if err != nil {
		return domain.RunSummary{}, err
	}
	kept := selectedKeptWorkflows(deployedCustom, selectedIDs, keptIDs)
	s.recordRemovedWorkflows(removedCustomWorkflowIDs(deployedCustom, keptIDs))
	s.recordKeptWorkflowWarnings(kept.ids)

	set, err := plan.ResolveArtifactsFrom(s.deps.Catalog, plan.Selection{WorkflowIDs: workflowIDs, KeptWorkflowIDs: kept.ids})
	if err != nil {
		return domain.RunSummary{}, err
	}

	plannedPaths, err := plan.EnumerateTargetPaths(set, module, scope, s.deps.GOOS)
	if err != nil {
		return domain.RunSummary{}, err
	}

	// Seed the full probe with the orchestrator state already probed above so the orchestrator
	// file is read exactly once per run.
	var seed map[string]domain.DeployedArtifactState
	if orchTargetPath != "" || script.targetPath != "" {
		seed = make(map[string]domain.DeployedArtifactState)
		if orchTargetPath != "" {
			seed[orchTargetPath] = orchState
		}
		if script.targetPath != "" {
			seed[script.targetPath] = script.state
		}
	}

	// Build the agent-by-key map for id-based probe resolution.
	probeAgentByKey := make(map[string]domain.Agent, len(set.Agents))
	for _, a := range set.Agents {
		probeAgentByKey[a.Key] = a
	}

	idEvidence := newIDMatchEvidence(reconciled, module.Ref().ID)
	deployedState, err := probeDeployedStateWithIndex(workspace, plannedPaths, module.Descriptor().Frontmatter.ModelKey, seed, deployedAgentIndex, idEvidence, probeAgentByKey, nil, module.Descriptor())
	if err != nil {
		return domain.RunSummary{}, err
	}
	s.logProbeDecodeNotices(deployedState)
	legacyAgentPaths := applyRecordedLegacyAgents(workspace, module, snap, plannedPaths, deployedState)

	// Detect agents required by the selected workflows that have no file in the workspace.
	// These are the agents this run will deploy for the first time.
	newAgents := newlyRequiredAgents(set.Agents, plannedPaths, deployedState, orchestrator.Key)

	// Resolve models for new agents using the deploy-new question flow:
	// - tierSkipOverride=false: tier questions are asked (same as deploy-new, unlike Update
	//   which passes true to suppress them)
	// - agentSkipOverride=false: per-agent questions are asked when no tier mapping resolves
	// This whole step is gated on a non-empty new-agent set: when every workflow-required
	// agent is already deployed, neither resolveModels nor resolveCustomTools is called, so
	// no model or tool question of any kind is asked.
	var newAgentModelRes modelResolution
	var customTools domain.CustomToolAnswers
	var skippedTools map[string]bool
	if len(newAgents) > 0 {
		orderedNewAgents := s.orderedAgentsForModelResolution(workflowIDs, newAgents)
		var err error
		newAgentModelRes, err = s.resolveModels(
			ctx, nil, nil, req.SkipAll,
			harnessID, module, orderedNewAgents,
			nil, false, false,
			// tierSkipOverride=false, agentSkipOverride=false: deploy-new parity.
			// Update passes true for tierSkipOverride to suppress tier questions; this
			// flow deliberately does not, because the requirement is full deploy-new parity.
		)
		if err != nil {
			return domain.RunSummary{}, err
		}
		customTools, skippedTools = s.resolveCustomTools(ctx, harnessID, nil, req.SkipAll, module, newAgents)
	}

	// Orchestrator model comes from the deployed file. Merge with newly resolved models
	// for new agents (new-agent selections take precedence for their own keys).
	models := make(map[string]domain.ModelSelection)
	if orchState.ModelID != "" {
		models[orchestrator.Key] = domain.ModelSelection{ModelID: orchState.ModelID, Origin: domain.OriginDeployed}
	}
	if script.deployed() && script.state.ModelID != "" {
		models[script.agent.Key] = domain.ModelSelection{ModelID: script.state.ModelID, Origin: domain.OriginDeployed}
	}
	for k, v := range newAgentModelRes.models {
		models[k] = v
	}
	if len(models) == 0 {
		models = nil
	}

	toolMappingsVersion, err := s.toolSettingsStamp(module)
	if err != nil {
		return domain.RunSummary{}, err
	}

	planInput := plan.Input{
		Catalog: s.deps.Catalog, Module: module, Mode: domain.ModeUpdateWorkflows,
		WorkspacePath: workspace, Scope: scope, GOOS: s.deps.GOOS,
		Manifest: snap, WorkflowIDs: workflowIDs, KeptWorkflowIDs: kept.ids,
		DeployedState:       deployedState,
		LegacyAgentPaths:    legacyAgentPaths,
		Models:              models,
		ToolMappingsVersion: toolMappingsVersion,
		ProtocolVersion:     protocol.Version,
		BundleVersion:       bundle.Version,
		CustomToolNames:     customTools,
		SkippedTools:        skippedTools,

		OrchestratorRegionUndeliverable: orchestratorRegionUndeliverable(s.deps.Catalog, module, append([]domain.Agent{script.agent}, set.Agents...)),
	}
	p, err := s.deps.Planner.Build(ctx, planInput)
	if err != nil {
		return domain.RunSummary{}, err
	}

	// Compute the set of newly-required skill keys from the new agents and deployed state.
	// This must happen after Planner.Build because it uses the same deployedState.
	newSkillKeys := newlyRequiredSkillKeys(newAgents, set.Skills, plannedPaths, deployedState)

	// Build the new-agent key set for the admission predicate.
	newAgentKeys := make(map[string]bool, len(newAgents))
	for _, a := range newAgents {
		newAgentKeys[a.Key] = true
	}

	// Account for every item: the orchestrator and the creates of new agents and skills are
	// written, a same-name file of unknown origin goes to the conflict prompt, every other
	// required agent is kept or recorded as not deployed, and all other skills and hooks are
	// dropped. Registrations relate to hook artifacts and remain unconditionally cleared.
	account := accountWorkflowUpdateItems(p.Items, workflowUpdateAdmission{
		OrchestratorKey: orchestrator.Key, NewAgentKeys: newAgentKeys, NewSkillKeys: newSkillKeys,
		RequiredAgentKeys: requiredAgentKeys(set.Agents), DeployedState: deployedState,
		AdmitsExtra: script.admits,
	})
	p.Items = account.Items
	p.Gaps = script.dropAbsentGaps(p.Gaps)
	p.Registrations = nil
	migrateLegacyGhcpAgents(&p, snap)
	reconciled.attachTo(&p)

	// Forward plan gaps to the todo collector before conflict handling.
	for _, g := range p.Gaps {
		s.deps.Todo.AddGap(g)
	}

	// Conflict handling for the orchestrator file: same decision options and backup behaviour
	// as the existing update flow. A skip decision records a GapSkippedFile gap.
	conflicts := account.Decided
	var latchedDecision domain.ConflictDecision
	applyToAllLatch := false
	for _, item := range p.Items {
		if item.Action != domain.ActionConflict {
			continue
		}
		var decision domain.ConflictDecision
		if preset, ok := conflicts[item.TargetPath]; ok {
			decision = preset
		} else if req.ConflictDefault != "" {
			decision = req.ConflictDefault
		} else if applyToAllLatch {
			decision = latchedDecision
		} else {
			var setLatch bool
			decision, setLatch = s.askLocalModification(ctx, item)
			if setLatch {
				applyToAllLatch = true
				latchedDecision = decision
			}
		}
		conflicts[item.TargetPath] = decision
		if decision == domain.DecisionSkip {
			s.deps.Todo.AddGap(domain.Gap{
				Kind:    domain.GapSkippedFile,
				Subject: item.Ref.Key,
				Detail:  workflowSkipGapDetail(item),
			})
		}
	}
	noteWorkflowUpdateSkips(p.Items, conflicts)

	report := s.conflictReportFor(module.Ref().ID, workflowIDs, unionPreserveOrder(unionPreserveOrder(orchState.Workflows.IDs(), script.state.Workflows.IDs()), s.deployedWorkflowIDs(module, workspace, scope, false)), req.AutoConfirmPlan)
	// Review is always shown; AutoConfirmPlan only controls whether a decline/cancel aborts the run.
	p.ConflictReport = report
	p.ExperimentalHarnesses = domain.ExperimentalHarnessesOf(module.Ref())
	s.annotateToolsChanges(&p, module, customTools, skippedTools, scope, newDeployedBytes(workspace, nil).withMigratedAgents(p).canonicalReader(module.Descriptor()), set.Agents)
	ans, rerr := s.deps.Interaction.Review(ctx, p)
	if rerr != nil {
		return domain.RunSummary{}, rerr
	}
	if !req.AutoConfirmPlan && !req.DryRun && (ans.Status == domain.Cancelled || !ans.Confirm) {
		return domain.RunSummary{ConflictReport: report}, ErrPlanNotConfirmed
	}

	agentByKey := make(map[string]domain.Agent, len(set.Agents))
	for _, a := range set.Agents {
		agentByKey[a.Key] = a
	}

	workflowBlocks := s.buildWorkflowBlocks(workflowIDs)
	deployedRule := newDeployedBytes(workspace, nil).withMigratedAgents(p)
	// Custom tools resolved above for new agents; already-deployed agents are never in the
	// input to resolveCustomTools so no already-deployed agent can trigger a tool question.
	var ownedKeyDiffs []domain.OwnedKeyDifference
	contentFn := s.buildContent(module, agentByKey, models, customTools, skippedTools, workflowBlocks, nil, scope, deployedRule.funnelReader(module.Descriptor()), toolMappingsVersion, protocol, bundle, nil, &ownedKeyDiffs, withKeptWorkflows(kept.byPath))

	// Version stamps cover the orchestrator and all admitted new-agent and new-skill items.
	// set.Skills is passed so admitted skill items are stamped; set.Hooks is nil because hook
	// artifacts are entirely out of scope for this flow.
	versionStamps := s.withProvenance(buildVersionStamps(set.Agents, set.Skills, nil, p.Items, module.Descriptor(), toolMappingsVersion), p.Items)

	now := s.now()
	execReq := deploy.ExecRequest{
		Plan:              p,
		MosaicRoot:        s.deps.MosaicRoot,
		Content:           deployedRule.keepingUnchangedMigrations(p, contentFn),
		AgentOwnedContent: agentOwnedContentFor(module.Descriptor()),
		Conflicts:         conflicts,
		VersionStamps:     versionStamps,
		Hooks:             nil, // no hook artifacts written in this mode
		TodoItems:         s.deps.Todo.Items,
		RunEvents:         s.foreignIDRunEvents(plannedPaths, probeAgentByKey, deployedAgentIndex, idEvidence),
		TodoMeta: todo.Meta{
			Harness: harnessRef.DisplayName, WorkspacePath: workspace, DeploymentRoot: workspace,
			GeneratedAt: now, Mode: domain.ModeUpdateWorkflows,
		},
		DryRun: req.DryRun,
		// UpdateWorkflows opts into all-or-nothing execution so a failed run restores every
		// written file to its pre-run bytes and leaves the workspace, orchestrator, manifest,
		// and checklist exactly as they were before the run. Fallback runs are excluded from
		// reversal by the executor and keep non-atomic semantics.
		Atomic:           true,
		ListFailedAgents: true,
		ToolVersion:      s.deps.ToolVersion,
	}

	if err := s.supplyStack(&execReq); err != nil {
		return domain.RunSummary{}, err
	}

	result, err := s.deps.Executor.Execute(ctx, execReq)
	if err != nil {
		return domain.RunSummary{}, err
	}

	// A reverted run must not be summarised: buildSummary enumerates deployed artifacts, and
	// after a reversal none of them exist on disk. Return *RevertedRunError so the caller sees
	// why the run failed and which paths (if any) the reversal could not restore.
	if result.Reverted {
		unrestored := make([]string, 0, len(result.RevertFailures))
		for _, rf := range result.RevertFailures {
			unrestored = append(unrestored, rf.Path)
		}
		return domain.RunSummary{}, &RevertedRunError{
			Cause:           result.Partial,
			UnrestoredPaths: unrestored,
		}
	}

	// Persist tier models and custom model IDs collected during this run (from model
	// questions asked for newly-required agents), matching deploy-new's persistence step.
	if len(newAgents) > 0 {
		if err := s.persistTierModels(harnessID, newAgentModelRes.interactivelyResolvedTiers); err != nil {
			s.notifyPersistFailure(ctx, err)
		}
		customIDs := make([]string, 0, len(newAgentModelRes.accumulatedOptions))
		for _, opt := range newAgentModelRes.accumulatedOptions {
			customIDs = append(customIDs, opt.ID)
		}
		if err := s.persistCustomModelIDs(harnessID, customIDs); err != nil {
			s.notifyPersistFailure(ctx, err)
		}
	}

	summary := s.buildSummary(domain.ModeUpdateWorkflows, harnessRef, workspace, result)
	summary.OwnedKeyDifferences = ownedKeyDiffs
	return withDryRunPlan(withConflictReport(summary, report), req.DryRun, p), nil
}
