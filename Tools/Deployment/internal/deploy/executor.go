package deploy

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"mosaic-deploy/internal/domain"
	"mosaic-deploy/internal/logging"
	"mosaic-deploy/internal/manifest"
	"mosaic-deploy/internal/todo"
)

// ErrUndecidedConflict is returned when a plan item classified as ActionConflict has no
// corresponding entry in ExecRequest.Conflicts. This is a programming error in the caller:
// the app layer must collect all conflict decisions before calling Execute.
var ErrUndecidedConflict = errors.New("locally-modified item has no decision")

// ErrNoWritableLocation is returned when all three fallback tiers (workspace, MOSAIC-root,
// OS temp) are unwritable and no deployment location can be established.
var ErrNoWritableLocation = errors.New("no writable deployment location found")

// Executor applies a domain.Plan to disk. It resolves the deployment root once before any
// content write (CD-12, AC17.2), manages backups for locally-modified files, performs hook
// registration steps, writes the manifest after every action, and delegates every gap and
// declined action to the todo.Collector.
type Executor interface {
	Execute(ctx context.Context, req ExecRequest) (ExecResult, error)
}

// ExecRequest is the input to Executor.Execute.
type ExecRequest struct {
	Plan domain.Plan
	// MosaicRoot is the absolute path of the MOSAIC repository. It supplies both the second
	// fallback tier (<MosaicRoot>/MosaicDeploy/fallback/) and the log path.
	MosaicRoot string
	// Content produces the bytes for one plan item. Backed by transform.Apply via the app
	// layer; the executor never calls the transform engine directly (testability boundary).
	Content func(domain.PlanItem) ([]byte, error)
	// ModuleFailure reports a failed harness module request. When non-nil, Execute obtains the
	// content of every non-hook item it will write before it changes anything.
	ModuleFailure func() error
	// Conflicts holds the user's per-file decision, keyed by PlanItem.TargetPath. A missing
	// key for any ActionConflict item is a programming error: Execute returns ErrUndecidedConflict.
	Conflicts map[string]domain.ConflictDecision
	// VersionStamps carries the source version fields for each plan item, keyed by
	// PlanItem.TargetPath. These are written into ManifestEntry so the planner can detect
	// staleness on subsequent runs. For ActionUpdate items, stale field values are also
	// derived from PlanItem.Stale; VersionStamps fills in non-stale fields and ActionCreate
	// items. A nil map is valid: version fields will be empty for items not in the map.
	VersionStamps map[string]domain.VersionStamp
	// Hooks carries the resolved hook plans from the app layer (one per active hook bundle).
	Hooks []domain.HookPlan
	// TodoItems provides the set of pre-collected gaps (from the transform and plan phases) to
	// write into the checklist file. The executor calls it once, at checklist-write time, after
	// every per-item Content callback has run — so gaps forwarded into the collector *during*
	// Execute are included. The executor appends its own gaps to the returned items before
	// rendering.
	//
	// The provider must be read-only with respect to the caller's collector: it returns items,
	// it does not expose mutation. Callers pass their collector's items accessor directly
	// (for example todo.Collector.Items).
	//
	// A nil TodoItems is valid and means "no pre-collected items"; only executor-generated gaps
	// are then rendered.
	TodoItems func() []domain.TodoItem
	// TodoMeta holds the run-level metadata embedded in the MOSAIC-DEPLOYMENT-TODO.md header.
	TodoMeta todo.Meta
	// DryRun disables all filesystem writes when true; the result still reports what would
	// have happened.
	DryRun bool
	// PruneEmptyDirs opts this run into removing the subfolders its removals left empty. Off by
	// default: other runs leave an emptied folder in place.
	PruneEmptyDirs bool
	// Atomic opts this run into all-or-nothing execution. When false (the default and the
	// behaviour of every pre-existing caller), a mid-plan failure is non-fatal: files already
	// written stay on disk, ExecResult.Partial carries the first error, and the manifest is
	// saved so it reflects real on-disk state.
	//
	// When true, every filesystem write the executor performs is journaled before it happens.
	// On any failure the run reverses itself: files this run created are deleted, files this
	// run overwrote are restored to their pre-run bytes, and the manifest and the deployment
	// checklist file are left exactly as they were before the run started.
	//
	// Atomic has no effect when DryRun is true (no writes occur) or when a fallback tier is
	// used (the workspace was unwritable, which is not a mid-plan stop).
	Atomic bool
	// ToolVersion is the semver string identifying the mosaic-deploy binary (e.g. "1.0.0").
	// The executor threads it into the manifest written by buildManifest. An empty string
	// means "not recorded" and results in no tool_version key in the YAML.
	ToolVersion string
	// RetireHarness names a harness whose entries and section the run drops from the manifest it
	// writes; empty keeps every harness. Files are not touched, only the records.
	RetireHarness string
	// ManifestMeta carries the manifest-level data this run supplies; see ManifestMeta.
	ManifestMeta ManifestMeta
	// RunEvents are events the app collected before Execute. The executor writes each through
	// Logger.Event immediately after StartRun, in order, before any action line, in real runs,
	// dry runs and runs that are later reverted. An event with a zero Time is written with the
	// run's start time. Nil: nothing extra is logged.
	RunEvents []logging.Event
	// ListFailedAgents also lists an agent whose write failed under "Skipped files" in the
	// TODO, with the error as its reason: the agent is not deployed.
	ListFailedAgents bool
	// AgentOwnedContent computes the Deploy-owned content record of the bytes the executor
	// writes (or, in a dry run, would write) for an agent item.
	//
	// Field set: it is called only for items of kind ArtifactAgent with non-empty content,
	// exactly once per manifest entry built, with the same bytes whose ContentHash is
	// recorded. The executor stores the returned value verbatim in ManifestEntry.Owned: a nil
	// return leaves ManifestEntry.Owned nil (no record).
	//
	// Field nil: the executor computes the agent record from the whole written bytes.
	//
	// Skill and hook records are always computed by the executor from the whole file and
	// never through this field.
	AgentOwnedContent func(item domain.PlanItem, written []byte) *domain.OwnedContent

	// probeBackups maps a target path to the backup already taken of it before the workspace
	// probe overwrote it; set by Execute. See backupBeforeProbe.
	probeBackups map[string]string
}

// RevertFailure names one journal entry the reversal could not apply.
type RevertFailure struct {
	// Path is the absolute filesystem path that could not be restored or deleted.
	Path string
	// Err is the underlying filesystem error.
	Err error
	// Restore is true when the entry described a file that existed before the run and could
	// not be rewritten; false when it described a file the run created and could not be
	// deleted. The distinction matters to the user: a failed restore means lost content, a
	// failed delete means a stray file.
	Restore bool
}

// ExecResult is the outcome of Executor.Execute.
type ExecResult struct {
	// DeploymentRoot is the absolute path of the directory used for all content writes.
	// It is set even when Partial is non-nil.
	DeploymentRoot string
	// Fallback records which tier of the fallback chain was ultimately used.
	Fallback domain.FallbackTier
	// Actions is the ordered record of every deployment action taken or declined.
	Actions []domain.ActionRecord
	// Manifest is the state written to <workspace>/.mosaic/manifest.yaml after the run.
	// It reflects actual on-disk state, including any partial failure (AC17.4).
	Manifest domain.Manifest
	// TodoFilePath is the absolute path of the written MOSAIC-DEPLOYMENT-TODO.md file.
	TodoFilePath string
	// Partial is non-nil when the run stopped mid-plan due to a write failure. The manifest
	// and Actions still reflect what is actually on disk.
	Partial error
	// Reverted is true when this run was executed in Atomic mode, hit a failure, and reversed
	// its writes. Partial is always non-nil when Reverted is true and carries the original
	// triggering error, so pre-existing consumers that only read Partial still see a failure.
	// Reverted is the field that distinguishes "failed and rolled back" from "failed partway
	// and disk reflects that".
	//
	// CALLER INVARIANT: a result with Reverted true must never be passed to buildSummary. A
	// summary enumerates deployed artifacts, and after a reversal none of them exist, so the
	// summary would describe files that are not on disk. Callers must branch on Reverted
	// before summarising.
	Reverted bool
	// RevertFailures lists the journal entries the reversal itself could not apply. It is
	// empty on a clean reversal. A non-empty slice means the workspace is in an intermediate
	// state and the listed paths need manual recovery; the reversal always attempts every
	// entry rather than aborting at the first error.
	RevertFailures []RevertFailure
	// Removals reports every Plan.Removals entry in request order.
	Removals []domain.RemovalRecord
	// Replacements reports every Plan.Replacements entry in request order.
	Replacements []domain.ReplacementRecord
}

// NewExecutor constructs the production Executor.
func NewExecutor(store manifest.Store, log logging.Logger, todos todo.Collector) Executor {
	return &executor{store: store, log: log, todos: todos}
}

type executor struct {
	store manifest.Store
	log   logging.Logger
	todos todo.Collector
}

// Execute applies req.Plan to disk according to the deployment contracts.
//
// Fallback semantics: when a fallback tier is used, items are physically written to the
// fallback deployment root so the plan is complete in one location (AC17.2). However,
// each per-item action record reflects the workspace write outcome (TakenFailed) because
// the workspace — the user's intended target — was not writable. No manifest entries are
// produced for fallback writes; the manifest tracks only what reached the workspace.
func (e *executor) Execute(ctx context.Context, req ExecRequest) (ExecResult, error) {
	if err := validateMoves(req.Plan); err != nil {
		return ExecResult{}, err
	}
	// Validate that every ActionConflict item has a decision. A missing decision is a
	// programming error in the caller that must be surfaced immediately.
	for _, item := range req.Plan.Items {
		if item.Action == domain.ActionConflict {
			if _, ok := req.Conflicts[item.TargetPath]; !ok {
				return ExecResult{}, ErrUndecidedConflict
			}
		}
	}

	// With a module failure check this obtains all content, so that a failed module ends the
	// run here, before the first change.
	content, err := stableContent(req)
	if err != nil {
		return ExecResult{}, err
	}

	// Load the existing manifest so prior entries can be preserved for unchanged and
	// skipped items (AC17.4). An I/O error (e.g. permission denied) is logged as a warning
	// and the run continues as if no manifest exists — the Snapshot.State field distinguishes
	// the specific condition.
	snap, loadErr := e.store.Load(req.Plan.WorkspacePath)
	if loadErr != nil {
		e.log.Event(logging.Event{
			Time:    time.Now(),
			Level:   logging.LevelWarn,
			Kind:    "manifest",
			Subject: req.Plan.WorkspacePath,
			Message: fmt.Sprintf("could not load manifest (treating workspace as new): %s", loadErr),
		})
	}
	// The prior state is reconciled with the disk so entries of files that are gone are never
	// written back. The reconciliation is in memory; a dry run leaves the manifest file alone.
	prior := manifest.Reconcile(snap.Manifest, manifest.FileExists(req.Plan.WorkspacePath)).Manifest
	runHarness := runHarnessID(req.Plan, prior)
	// A run sees only the entries of its own harness; other harnesses' entries are carried
	// unchanged through the entry map.
	scoped := prior.ForHarness(runHarness)

	// Initialise the write journal for atomic mode. The probe item's path is pre-recorded
	// after resolveDeploymentRoot returns (using the item that was actually written), because
	// the multi-item probe iteration may use a different item than the first eligible one when
	// the first item's content rendering fails.
	//
	// Atomic has no effect during DryRun (no writes occur) or when a fallback tier is selected
	// (the workspace was unwritable — a fallback run is not a mid-plan stop). The journal is
	// discarded after resolveDeploymentRoot if a fallback is chosen.
	var journal *writeJournal
	if req.Atomic && !req.DryRun {
		journal = &writeJournal{}
	}

	// Back up files that requested replacements overwrite before anything is written; the
	// workspace probe below may overwrite a plan item's target.
	moves := newMoveRun(req)
	moves.backupReplacements(req.DryRun)

	// Resolve the deployment root once before any content write (CD-12, AC17.2).
	// The journal is passed through so resolveDeploymentRoot can record the probe path
	// before writing it, ensuring atomic reversal correctly sees the probe file as newly
	// created (existed=false) and deletes it on rollback rather than restoring it.
	// probeErr is non-nil when the workspace probe failed and a fallback was triggered;
	// it is carried as the first partial error and the per-item Err in fallback mode.
	// contentErrors lists items whose Content callback failed during probe iteration.
	req.probeBackups = map[string]string{}
	req.Content = content
	deployRoot, fallback, probeErr, contentErrors, probeItem, probeFormat, err := resolveDeploymentRoot(req, journal)
	if err != nil {
		return ExecResult{}, err
	}

	// Atomic mode is active only when writing to the workspace (FallbackNone). A fallback
	// run writes to an alternate location because the workspace was unwritable; that is not a
	// mid-plan stop and keeps today's non-atomic semantics. DryRun performs no writes.
	atomicMode := req.Atomic && !req.DryRun && fallback == domain.FallbackNone
	if !atomicMode {
		journal = nil // only workspace writes are covered by atomic reversal
	}

	// Log the run start after the deployment root is known.
	runStarted := time.Now()
	e.log.StartRun(logging.RunContext{
		StartedAt:      runStarted,
		Mode:           req.Plan.Mode,
		Harness:        req.Plan.Harness,
		WorkspacePath:  req.Plan.WorkspacePath,
		DeploymentRoot: deployRoot,
		Fallback:       fallback,
	})
	writeRunEvents(e.log, req.RunEvents, runStarted)

	// Accumulate executor-generated gaps for the TODO file and the injected collector.
	var execGaps []domain.Gap
	addGap := func(g domain.Gap) {
		e.todos.AddGap(g)
		execGaps = append(execGaps, g)
	}

	// Emit a fallback-location gap when deployment did not land in the workspace.
	if fallback != domain.FallbackNone {
		addGap(domain.Gap{
			Kind:    domain.GapFallbackLocation,
			Subject: deployRoot,
			Detail:  fmt.Sprintf("files deployed to fallback location %q (workspace was not writable)", deployRoot),
		})
	}

	// Process every plan item, recording the outcome of each action.
	// partialErr is non-nil when a content-write (not the workspace probe) fails mid-plan.
	// The probe error is tracked separately in probeErr and does not set Partial — a complete
	// fallback deployment is not a mid-plan stop.
	var actions []domain.ActionRecord
	base := withoutHarness(prior, req.RetireHarness)
	entryMap := buildEntryMap(base) // carries prior entries; updated for successful workspace writes
	var partialErr error

	// Remove requested files (after backup) and drop their manifest entries; a failure is
	// the run's first error. Items whose replacement backup failed are not written.
	moves.removeFiles(req, fallback, journal, entryMap, runHarness)
	partialErr = moves.err
	req.Plan.Items = moves.unblockedItems(req.Plan.Items, &actions, deployRoot)

	// Surface content-render failures from the probe phase as TakenFailed action records.
	// Build a set of their TargetPaths to exclude them from the main execution loop so they
	// are not double-processed.
	contentErrorPaths := make(map[string]bool, len(contentErrors))
	for _, ce := range contentErrors {
		contentErrorPaths[ce.Item.TargetPath] = true
		ar := domain.ActionRecord{
			Ref:        ce.Item.Ref,
			TargetPath: filepath.Join(deployRoot, ce.Item.TargetPath),
			Taken:      domain.TakenFailed,
			Err:        fmt.Sprintf("content render failed during probe: %s", ce.Err),
		}
		if ce.Item.Ref.Kind == domain.ArtifactAgent {
			ar.SourceVersion = ce.Item.SourceVersion
		}
		e.log.Action(ar)
		actions = append(actions, ar)
	}

	for _, item := range req.Plan.Items {
		if atomicMode && partialErr != nil {
			break
		}
		// Skip items that already have a TakenFailed record from the probe phase; executing
		// them again would produce a duplicate action record for the same TargetPath.
		if contentErrorPaths[item.TargetPath] {
			continue
		}
		var ar domain.ActionRecord
		var entry *domain.ManifestEntry

		if req.DryRun {
			ar = simulateAction(item, req)
			entry = simulatedEntry(item, req)
		} else if fallback != domain.FallbackNone {
			// Fallback mode: write to the fallback tier for physical completeness, but
			// record TakenFailed because the workspace (intended target) was unwritable.
			ar, entry = e.executeFallbackItem(item, req, deployRoot, probeErr)
		} else {
			// Normal mode: write to the workspace deployment root.
			if skipped, gap, ok := e.skipUnreadableHookSource(item, req, deployRoot, moves.active()); ok {
				// An unreadable hook source is a gap, not a failure of the run.
				ar = skipped
				addGap(gap)
			} else {
				ar, entry = e.executeItem(item, req, deployRoot, scoped, journal)
				ar.FormatChange = withProbeFormat(ar, item, probeItem, probeFormat)
				if ar.Err != "" && partialErr == nil {
					partialErr = fmt.Errorf("%s", ar.Err)
				}
			}
		}

		// A skipped conflict file is reported to the TODO collector.
		completeRecord(&ar, item, deployRoot, req.DryRun)
		if entry == nil {
			if kept, ok := keptEntry(ar, item, snap.Manifest.ForHarness(runHarness)); ok {
				entry = &kept
			}
		}
		if ar.Taken == domain.TakenSkipped {
			addGap(domain.Gap{
				Kind:    domain.GapSkippedFile,
				Subject: item.Ref.Key,
				Detail:  skipGapDetail(item),
			})
		}
		if gap, ok := failedAgentGap(req, ar, item); ok {
			addGap(gap)
		}

		e.log.Action(ar)
		actions = append(actions, ar)

		if entry != nil {
			if entry.Harness == "" {
				entry.Harness = runHarness
			}
			entryMap[keyOf(entry.Harness, item.Ref, item.TargetPath)] = *entry
			if item.Ref.Kind == domain.ArtifactHook && !entry.IsBundleLevelHook() {
				dropBundleLevelEntries(entryMap, entry.Harness, item.Ref)
			}
		}

		// In atomic mode, stop at the first failure. Continuing to write more items only
		// enlarges the journal and widens the window for a reversal failure; the action records
		// gathered so far are kept for diagnostics and are documented as describing writes that
		// no longer exist on disk after the reversal.
		if atomicMode && partialErr != nil {
			break
		}
	}

	// In atomic mode, reverse all journaled writes on any failure. Hook deployment, manifest
	// save, and checklist write are all skipped when reverting — the run is all-or-nothing.
	if atomicMode && partialErr != nil {
		revertFailures := journal.revert()
		outcome := computeOutcome(actions, partialErr, fallback)
		e.log.EndRun(outcome)
		return ExecResult{
			DeploymentRoot: deployRoot,
			Fallback:       fallback,
			Actions:        actions,
			Manifest:       prior, // return the prior manifest; nothing was saved to disk
			TodoFilePath:   "",    // no checklist was written on a reverted run
			Partial:        partialErr,
			Reverted:       true,
			RevertFailures: revertFailures,
			Removals:       moves.removals,
			Replacements:   moves.replacements,
		}, nil
	}

	// Apply the registration steps of the hook bundles that had a file written. The journal is
	// passed through so that registration writes are covered by atomic reversal: if the manifest
	// save below then fails, they are reversed along with the plan item files.
	hookGaps, hookErr := e.deployHooks(req.Plan.WorkspacePath, req.Hooks, writtenHookFiles(actions, deployRoot), req.DryRun, journal, moves.hookOpts())
	if hookErr != nil {
		if partialErr == nil {
			partialErr = hookErr
		}
		if atomicMode {
			return e.revertedResult(journal, deployRoot, fallback, actions, prior, partialErr, moves), nil
		}
	}
	for _, g := range hookGaps {
		addGap(g)
	}

	// Build the manifest from what is actually on disk (entryMap reflects reality).
	finalManifest := buildManifest(base, entryMap, req.Plan, req.ToolVersion, req.ManifestMeta)

	// Persist the manifest and the TODO file (skipped for DryRun).
	todoFilePath := ""
	if !req.DryRun {
		// In atomic mode, record the manifest path in the journal before saving it. The
		// manifest store uses os.WriteFile (O_WRONLY|O_CREATE|O_TRUNC), which truncates the
		// file before writing. A write failure after truncation begins leaves the manifest
		// empty or corrupt on disk. Recording the path here ensures journal.revert() can
		// restore the pre-run bytes from the snapshot taken now, returning the manifest to
		// exactly the state it was in before this run started.
		if atomicMode {
			manifestPath := filepath.Join(req.Plan.WorkspacePath, manifest.Dir, manifest.FileName)
			if recErr := journal.record(manifestPath); recErr != nil {
				partialErr = fmt.Errorf("atomic journal record for manifest failed: %s", recErr)
				revertFailures := journal.revert()
				outcome := computeOutcome(actions, partialErr, fallback)
				e.log.EndRun(outcome)
				return ExecResult{
					DeploymentRoot: deployRoot,
					Fallback:       fallback,
					Actions:        actions,
					Manifest:       prior,
					TodoFilePath:   "",
					Partial:        partialErr,
					Reverted:       true,
					RevertFailures: revertFailures,
				}, nil
			}
		}

		if saveErr := e.store.Save(req.Plan.WorkspacePath, finalManifest); saveErr != nil {
			e.log.Event(logging.Event{
				Time:    time.Now(),
				Level:   logging.LevelError,
				Kind:    "manifest",
				Subject: req.Plan.WorkspacePath,
				Message: fmt.Sprintf("failed to save manifest: %s", saveErr),
			})
			if partialErr == nil {
				partialErr = saveErr
			}
		}

		// In atomic mode, a manifest save failure is a triggering failure. All writes made so
		// far — plan item files and hook files — are reversed. The TODO checklist is never
		// written on a reverted run (we return here before reaching the write below). The
		// manifest is left as it was before the run: the save failed, so nothing was durably
		// changed on disk (or the write was incomplete and the file is stale, which is why the
		// prior manifest is returned rather than the draft finalManifest).
		if atomicMode && partialErr != nil {
			revertFailures := journal.revert()
			outcome := computeOutcome(actions, partialErr, fallback)
			e.log.EndRun(outcome)
			return ExecResult{
				DeploymentRoot: deployRoot,
				Fallback:       fallback,
				Actions:        actions,
				Manifest:       prior,
				TodoFilePath:   "",
				Partial:        partialErr,
				Reverted:       true,
				RevertFailures: revertFailures,
				Removals:       moves.removals,
				Replacements:   moves.replacements,
			}, nil
		}

		var todoErr error
		todoFilePath, todoErr = e.writeTodoFile(req, execGaps)
		if todoErr != nil {
			e.log.Event(logging.Event{
				Time:    time.Now(),
				Level:   logging.LevelWarn,
				Kind:    "todo",
				Subject: req.Plan.WorkspacePath,
				Message: fmt.Sprintf("failed to write TODO file: %s", todoErr),
			})
		}
	}

	if req.PruneEmptyDirs && !req.DryRun && fallback == domain.FallbackNone && partialErr == nil {
		moves.pruneEmptyDirs()
	}

	outcome := computeOutcome(actions, partialErr, fallback)
	e.log.EndRun(outcome)

	return ExecResult{
		DeploymentRoot: deployRoot,
		Fallback:       fallback,
		Actions:        actions,
		Manifest:       finalManifest,
		TodoFilePath:   todoFilePath,
		Partial:        partialErr,
		Removals:       moves.removals,
		Replacements:   moves.replacements,
	}, nil
}

// executeItem carries out one plan item in normal (workspace) mode and returns its action
// record and optional manifest entry. A nil manifest entry means "do not alter the entry
// for this item" — the caller leaves the prior entry intact in entryMap.
//
// journal is non-nil in atomic mode. When non-nil, the path of every write is recorded in
// the journal immediately before the write so the executor can reverse the run on failure.
func (e *executor) executeItem(
	item domain.PlanItem,
	req ExecRequest,
	deployRoot string,
	prior domain.Manifest,
	journal *writeJournal,
) (domain.ActionRecord, *domain.ManifestEntry) {
	ar := domain.ActionRecord{
		Ref:        item.Ref,
		TargetPath: filepath.Join(deployRoot, item.TargetPath),
		Stale:      item.Stale,
	}
	if item.Ref.Kind == domain.ArtifactAgent {
		ar.SourceVersion = item.SourceVersion
	}

	switch item.Action {
	case domain.ActionUnchanged:
		ar.Taken = domain.TakenUnchanged
		// Prior entry is preserved via entryMap; return nil to signal no update.
		return ar, nil

	case domain.ActionCreate, domain.ActionUpdate:
		content, err := itemContent(item, req)
		if err != nil {
			ar.Taken = domain.TakenFailed
			ar.Err = err.Error()
			return ar, nil
		}
		destPath := filepath.Join(deployRoot, item.TargetPath)
		if journal != nil {
			if recErr := journal.record(destPath); recErr != nil {
				ar.Taken = domain.TakenFailed
				ar.Err = fmt.Sprintf("atomic journal record failed: %s", recErr)
				return ar, nil
			}
		}
		backedUp, backupFailed := backupBeforeUpdate(item, &ar, req, deployRoot)
		if backupFailed {
			return ar, nil
		}
		journalHookBackup(item, ar, journal)
		formatChange := formatChangeOnOverwrite(destPath, content)
		if writeErr := mkdirAndWrite(destPath, content); writeErr != nil {
			ar.Taken = domain.TakenFailed
			ar.Err = writeErr.Error()
			return ar, nil
		}
		ar.FormatChange = formatChange
		switch {
		case backedUp:
			ar.Taken = domain.TakenBackedUp
		case item.Action == domain.ActionCreate:
			ar.Taken = domain.TakenCreated
		default:
			ar.Taken = domain.TakenUpdated
		}
		stamp := resolveVersionStamp(item, req.VersionStamps)
		entry := newManifestEntry(item, content, stamp, req.AgentOwnedContent)
		return ar, &entry

	case domain.ActionConflict:
		decision := req.Conflicts[item.TargetPath]
		return e.executeConflict(item, ar, decision, req, deployRoot, prior, journal)
	}

	ar.Taken = domain.TakenFailed
	ar.Err = fmt.Sprintf("unrecognised plan action %q", item.Action)
	return ar, nil
}

// executeFallbackItem handles one plan item when a fallback tier is in use. Items are
// physically written to deployRoot so the deployment is complete in one location (AC17.2),
// but action records show TakenFailed because the workspace was not writable. No manifest
// entries are produced for fallback writes.
func (e *executor) executeFallbackItem(
	item domain.PlanItem,
	req ExecRequest,
	deployRoot string,
	probeErr error,
) (domain.ActionRecord, *domain.ManifestEntry) {
	ar := domain.ActionRecord{
		Ref:        item.Ref,
		TargetPath: filepath.Join(deployRoot, item.TargetPath),
		Stale:      item.Stale,
	}
	if item.Ref.Kind == domain.ArtifactAgent {
		ar.SourceVersion = item.SourceVersion
	}

	switch item.Action {
	case domain.ActionUnchanged:
		ar.Taken = domain.TakenUnchanged
		return ar, nil

	case domain.ActionCreate, domain.ActionUpdate:
		if content, err := itemContent(item, req); err == nil {
			// Write to the fallback tier so the plan is physically complete there.
			_ = mkdirAndWrite(filepath.Join(deployRoot, item.TargetPath), content)
		}
		ar.Taken = domain.TakenFailed
		if probeErr != nil {
			ar.Err = probeErr.Error()
		} else {
			ar.Err = "workspace deployment path was not writable"
		}
		return ar, nil

	case domain.ActionConflict:
		ar.Taken = domain.TakenFailed
		if probeErr != nil {
			ar.Err = probeErr.Error()
		} else {
			ar.Err = "workspace deployment path was not writable"
		}
		return ar, nil
	}

	ar.Taken = domain.TakenFailed
	ar.Err = fmt.Sprintf("unrecognised plan action %q in fallback mode", item.Action)
	return ar, nil
}

// executeConflict handles the three conflict decisions for a locally-modified file.
//
// journal is non-nil in atomic mode. When non-nil, the target path is recorded before any
// overwrite so the executor can restore the original content on reversal. The backup copy
// written by DecisionBackupThenOverwrite is deliberately not journaled: backup files under
// .mosaic/backups/ survive reversal by design (deleting a user's backup is the more
// dangerous choice).
func (e *executor) executeConflict(
	item domain.PlanItem,
	ar domain.ActionRecord,
	decision domain.ConflictDecision,
	req ExecRequest,
	deployRoot string,
	prior domain.Manifest,
	journal *writeJournal,
) (domain.ActionRecord, *domain.ManifestEntry) {
	switch decision {
	case domain.DecisionSkip:
		ar.Taken = domain.TakenSkipped
		// Return the prior entry recorded at this item's own target path, unchanged, so
		// entryMap preserves it. An entry for the same ref at another path is not this file's.
		if entry, ok := prior.LookupAt(item.Ref, item.TargetPath); ok {
			return ar, &entry
		}
		return ar, nil

	case domain.DecisionOverwrite:
		content, err := itemContent(item, req)
		if err != nil {
			ar.Taken = domain.TakenFailed
			ar.Err = err.Error()
			return ar, nil
		}
		destPath := filepath.Join(deployRoot, item.TargetPath)
		if journal != nil {
			if recErr := journal.record(destPath); recErr != nil {
				ar.Taken = domain.TakenFailed
				ar.Err = fmt.Sprintf("atomic journal record failed: %s", recErr)
				return ar, nil
			}
		}
		formatChange := formatChangeOnOverwrite(destPath, content)
		if writeErr := mkdirAndWrite(destPath, content); writeErr != nil {
			ar.Taken = domain.TakenFailed
			ar.Err = writeErr.Error()
			return ar, nil
		}
		ar.FormatChange = formatChange
		ar.Taken = domain.TakenUpdated
		stamp := resolveVersionStamp(item, req.VersionStamps)
		entry := newManifestEntry(item, content, stamp, req.AgentOwnedContent)
		return ar, &entry

	case domain.DecisionBackupThenOverwrite:
		// Journal the target path before backup and overwrite. The backup file written to
		// .mosaic/backups/ is deliberately not journaled: backup copies survive reversal by
		// design (deleting a user's own backup is the more dangerous choice).
		srcPath := filepath.Join(deployRoot, item.TargetPath)
		if journal != nil {
			if recErr := journal.record(srcPath); recErr != nil {
				ar.Taken = domain.TakenFailed
				ar.Err = fmt.Sprintf("atomic journal record failed: %s", recErr)
				return ar, nil
			}
		}
		backupPath, err := backupConflictFile(item, req.Plan.WorkspacePath, srcPath)
		if err != nil {
			ar.Taken = domain.TakenFailed
			ar.Err = fmt.Sprintf("backup failed: %s", err)
			return ar, nil
		}
		ar.BackupPath = backupPath

		content, err := itemContent(item, req)
		if err != nil {
			ar.Taken = domain.TakenFailed
			ar.Err = err.Error()
			return ar, nil
		}
		destPath := filepath.Join(deployRoot, item.TargetPath)
		formatChange := formatChangeOnOverwrite(destPath, content)
		if writeErr := mkdirAndWrite(destPath, content); writeErr != nil {
			ar.Taken = domain.TakenFailed
			ar.Err = writeErr.Error()
			return ar, nil
		}
		ar.FormatChange = formatChange
		ar.Taken = domain.TakenBackedUp
		stamp := resolveVersionStamp(item, req.VersionStamps)
		entry := newManifestEntry(item, content, stamp, req.AgentOwnedContent)
		return ar, &entry
	}

	ar.Taken = domain.TakenFailed
	ar.Err = fmt.Sprintf("unrecognised conflict decision %q", decision)
	return ar, nil
}

// simulateAction builds an ActionRecord for a DryRun, mapping each plan action to its
// expected outcome without performing any filesystem write.
func simulateAction(item domain.PlanItem, req ExecRequest) domain.ActionRecord {
	ar := domain.ActionRecord{
		Ref:        item.Ref,
		TargetPath: item.TargetPath,
		Stale:      item.Stale,
	}
	if item.Ref.Kind == domain.ArtifactAgent {
		ar.SourceVersion = item.SourceVersion
	}
	switch item.Action {
	case domain.ActionCreate:
		ar.Taken = domain.TakenCreated
	case domain.ActionUpdate:
		ar.Taken = domain.TakenUpdated
		if item.BackupBeforeWrite {
			ar.Taken = domain.TakenBackedUp
		}
	case domain.ActionUnchanged:
		ar.Taken = domain.TakenUnchanged
	case domain.ActionConflict:
		decision := req.Conflicts[item.TargetPath]
		switch decision {
		case domain.DecisionSkip:
			ar.Taken = domain.TakenSkipped
		case domain.DecisionOverwrite:
			ar.Taken = domain.TakenUpdated
		case domain.DecisionBackupThenOverwrite:
			ar.Taken = domain.TakenBackedUp
		default:
			ar.Taken = domain.TakenSkipped
		}
	default:
		ar.Taken = domain.TakenSkipped
	}
	return ar
}

// computeOutcome derives the run outcome from the action records, any partial content-write
// error, and the fallback tier used.
//
// A complete fallback deployment (fallback != FallbackNone, partialErr == nil) is reported
// as OutcomeCompletedWithGaps because a GapFallbackLocation was already emitted; the workspace
// — the user's intended target — was not written. OutcomeFailed is only returned when content
// writes (not the workspace probe) failed mid-plan.
func computeOutcome(actions []domain.ActionRecord, partialErr error, fallback domain.FallbackTier) domain.Outcome {
	if partialErr != nil {
		return domain.OutcomeFailed
	}
	if fallback != domain.FallbackNone {
		return domain.OutcomeCompletedWithGaps
	}
	for _, a := range actions {
		if a.Taken == domain.TakenSkipped {
			return domain.OutcomeCompletedWithGaps
		}
	}
	return domain.OutcomeSuccess
}

// writeTodoFile renders MOSAIC-DEPLOYMENT-TODO.md and writes it to the workspace root.
// It combines pre-collected items from req.TodoItems (called once here, after all Content
// callbacks have run) with executor-generated gaps.
func (e *executor) writeTodoFile(req ExecRequest, execGaps []domain.Gap) (string, error) {
	collector := todo.NewCollector()

	// In production the executor's own collector (e.todos) and the app layer's TodoItems
	// provider are the same collector, so every executor gap is already in TodoItems().
	// Adding execGaps on top would list each executor gap twice. Skip items already present.
	seen := make(map[domain.TodoItem]bool)
	add := func(item domain.TodoItem) {
		if seen[item] {
			return
		}
		seen[item] = true
		collector.Add(item)
	}
	if req.TodoItems != nil {
		for _, item := range req.TodoItems() {
			add(item)
		}
	}
	gapCollector := todo.NewCollector()
	for _, g := range execGaps {
		gapCollector.AddGap(g)
	}
	for _, item := range gapCollector.Items() {
		add(item)
	}

	content := todo.RenderMarkdown(collector.Groups(), req.TodoMeta)

	path := filepath.Join(req.Plan.WorkspacePath, todo.FileNameAt(req.TodoMeta.GeneratedAt))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return "", err
	}
	if err := os.WriteFile(path, content, 0o644); err != nil {
		return "", err
	}
	return path, nil
}
