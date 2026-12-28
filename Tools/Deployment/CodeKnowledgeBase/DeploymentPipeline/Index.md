# Deployment Pipeline

> Responsibility: Turn a selection of MOSAIC sources (agents, skills, hooks, workflows) into a concrete, harness-specific set of files on disk, tracking what was written so future runs can detect drift — without ever touching MOSAIC source files.

## Overview

The Deployment Pipeline is the data-flow backbone of `mosaic-deploy`: a strict five-stage
pipeline that turns "what MOSAIC has" plus "what the user selected" into "what is now on
disk in the target workspace." Each stage has a single, non-overlapping responsibility, and
the stages compose in one fixed direction — no stage reaches backward into an earlier one.

```mermaid
flowchart LR
    A[catalog + catalog/stack\nread and resolve the catalog stack] --> B[plan\ncompute domain.Plan]
    M[manifest\nprior deployment state] --> B
    B --> C[transform\napply harness shaping]
    C --> D[deploy\nwrite files + hooks]
    D --> M
    D --> T[todo\ncollect manual items]
    D --> L[logging\nrun audit trail]
```

Two of the five stages are pure functions with zero I/O (`plan.Build`, `transform.Apply`);
this is an enforced architectural boundary (see Tier 1 `Known Invariants` and
`internal/tools/importcheck`), not just a convention. All filesystem writing is concentrated
in one package (`deploy`), which is also the only package the `app` use-case layer calls
to make anything happen on disk.

## Components / Subdomains

| Component | Purpose |
|-----------|---------|
| **catalog** | The per-layer loader: reads exactly one catalog root (`LoadSingleRoot`; `Load` delegates to it and never merges the default catalog) and exposes agents, skills, hook bundles, workflows, and tiers as typed, immutable values. With `docformat`, the only code that opens catalog source files for reading. There is no default skills/hooks merge for custom catalogs any more. |
| **catalog/stack** | Composes an ordered list of single-root layers (highest first, each with a `catalog-identity.yaml` read by `catalog/identity`) into one resolved catalog that satisfies `catalog.Catalog`. Resolves keyed items (agents, workflows, skills, hooks) from the highest layer having the key, the orchestrator pair as one unit, and, through the pure sub-packages `systemfile` and `injections`, `CommunicationProtocol.md`, `DeployedSections.md` and per-harness injection directories as whole units with no fallback. Reports provenance and shadow records, per-layer `check-index`, and validates the stack (`stackerr`: empty stack, invalid layer, load or identity failure, duplicate catalog id, incomplete orchestrator pair, numeric-id collision). `app` takes the protocol and bundle from `SystemFiles()` and builds the conflict report and manifest provenance from `Shadows()` and `Provenance()`. |
| **docformat** | The single authority on the MOSAIC document format (YAML-like frontmatter + markdown body with `<Name type="core">` / `<Name type="project">` boundary tags). Parses and serialises with byte-exact fidelity — untouched regions of a document round-trip unchanged. Used by both `catalog` (to extract workflow sections) and `transform` (to mutate frontmatter and injection regions). |
| **plan** | Computes a complete `domain.Plan` — what would happen to every selected artifact — by resolving the artifact set, deriving each target path via the harness module, and classifying each item against the manifest snapshot and current on-disk hashes. Performs no I/O; the caller supplies all catalog/manifest reads and on-disk hash lookups as plain data. |
| **transform** | A pure function (`Apply`): given one generic source file's bytes plus a harness module and request context, produces the harness-shaped output bytes and an audit `Report`. Drives all frontmatter field shaping and injection-region content through the harness module — no harness-specific logic lives in this package. A source whose managed region holds a project region with content is accepted; that nested content is the deploy-once default, and already deployed content wins on update. |
| **deploy** | Executes a `domain.Plan` against the real filesystem: resolves the deployment root once, writes/creates/updates/skips each item per its classified action, manages conflict resolution and backups, deploys and registers hooks, and persists the manifest and TODO file. The only package in the module that performs content writes. |
| **manifest** | Reads and writes `<workspace>/.mosaic/manifest.yaml` — the record of what this tool has deployed. Distinguishes five load states (present / absent / empty / corrupt / future-schema) so callers never conflate "no manifest" with "manifest we can't trust." Also owns the canonical content-hash function used for local-modification detection. |
| **config** (supporting) | Loads/saves `tool-config.yaml` (project-scoped: utility-agent allow-list, external-module opt-in, log retention) and `user-config.yaml` (user-scoped: tier-to-model mappings). Absent files yield documented defaults, never errors. |
| **todo** (supporting) | Collects every gap produced across the pipeline (plan, transform, deploy) into one ordered set of categories and renders it two ways — `MOSAIC-DEPLOYMENT-TODO.md` and the on-screen run summary — from the same underlying data so the two views cannot disagree. |
| **logging** (supporting) | Writes a structured run record to two sinks (`latest.log` truncated per run, `history.log` appended). Write failures degrade rather than abort — logging can never be the reason a deployment fails. |

## Key Flows

### Plan Computation (catalog → plan)

1. The caller (app layer) takes the `catalog.Catalog` the composition root built from the
   catalog stack (a `stack.Catalog`; the plain single-root catalog only in unit tests) and
   loads a `manifest.Snapshot` for the
   target workspace, then probes every planned target path on disk to produce a
   `map[string]domain.DeployedArtifactState` (`plan.Input.DeployedState`). The state carries
   presence, a content hash, and the version stamps read directly from the deployed file's
   frontmatter. `plan.Build` itself never touches the filesystem.
2. `ResolveArtifactsFrom` derives the full artifact set from the user's selections: the
   orchestrator is included unconditionally in every mode **except** standalone-only, where
   `OrchestratorExcludedFor(mode)` returns true and `sel.ExcludeOrchestrator` is set.
   `OrchestratorExcludedFor` is the single authority for that decision, so the probe path and
   the build path cannot disagree. In a standalone-only run the skill set is the transitive
   closure of the selected agents only, because skills are collected from the included agent
   set. In every other mode: agents are pulled in transitively from every selected workflow
   plus explicitly selected utility agents; skills are pulled in transitively from every
   included agent's `RequiredSkills`; hook bundles come from the explicit hook selection,
   except in Update, where they are the hooks already deployed (see Hook deployment below).
   Everything is deduplicated and sorted by key for determinism.
3. For each artifact, `Build` asks the harness module (via `domain.HarnessModule.TargetPath`)
   where it would land in the target workspace, then classifies the item into one of four
   actions using `DeployedState` as the sole source of truth for version comparison and
   presence. The manifest contributes the recorded entry (and its Deploy-owned content record,
   for edit detection) and state signals (absent/corrupt). The snapshot a run plans against is
   the reconciled manifest narrowed to the run's own harness (see Manifest Lifecycle):
   - **Create** — no file at the current target path (`DeployedState[path].Present == false`),
     evaluated before consulting the manifest so an entry recorded by a different harness does
     not produce a spurious update.
   - **Conflict** — a file exists on disk that cannot be confirmed as tool-written: its
     frontmatter cannot be parsed, it has no manifest record for this target path, or the
     manifest itself is unusable. This is a conservative bias: "found on disk but can't
     confirm we wrote it" is always treated as a conflict, never silently overwritten. A
     content hash that differs from the record is no longer a conflict.
   - **Update** — one or more version fields (`version`, `mosaic_transform_version`,
     `mosaic_injections_version`, compared independently) differ between the deployed file and
     the current source/harness values, the deployed file carries no readable version stamps at
     all, or Deploy-owned content was edited locally. Legacy unprefixed names are accepted as
     fallback at every read site; a file carrying only legacy names is not spuriously stale and
     is migrated to the prefixed form on the next update. See Staleness Model below.
   - **Unchanged** — no edit found and all version fields agree with source.

   **Edit detection (`plan/build_edit.go`).** Each manifest entry written by this release
   carries an owned-content record (`domain.OwnedContent`: a hash, plus per-region hashes for
   agents). For an agent the owned content is the body outside the project and custom regions,
   computed from the canonical (decoded) form on both the write side (`agentOwnedContentFor`)
   and the probe side (`attachOwnedContent`), so the agent's on-disk format does not matter;
   for a skill file or hook file it is the whole file. The frontmatter and the project and
   custom regions belong to the user, for every harness, and are not part of the record.
   `markOwnedContentEdit` compares the recorded record with the one recomputed from the disk
   (`deployed.Owned`); a difference adds the reason "Deploy-owned content was edited locally"
   (naming the differing regions where known), sets `PlanItem.BackupBeforeWrite` and makes the
   item an update. The executor backs the file up under `.mosaic/backups/` before overwriting.
   For orchestrator-role agents the kept workflow ids (`plan.Input.KeptWorkflowIDs`) are passed to
   `transform.CompareOwnedContent`, which leaves the kept workflow regions out; a kept-only edit gives
   no reason and no backup.
   An entry with no record (written before this release) or a disk record that cannot be
   computed gets no check until its next write. `ContentHash` is separate and stays over the
   exact written bytes.

   The record comparison needs a record. Where none vouches for the file (no manifest, an
   unusable manifest, no entry for the path), the file on disk is a conflict (see Conflict
   above) and the frontmatter keys that differ from the incoming file are reported
   in `RunSummary.OwnedKeyDifferences` as information only; a file that cannot be parsed or
   decoded is a conflict with a parse reason. Both mechanisms exist because each covers what
   the other cannot. The eight hand-edit scenarios and their tests are in
   [Agent Format](../AgentFormat/Index.md), "Owned content and hand edits".
4. Gaps are also surfaced during planning, before any transform runs: an agent with no
   resolved model produces `GapNoModel`; a generic tool the harness cannot map produces
   `GapUnmappedTool`; a hook registration step whose target file already exists in the
   workspace produces `GapHookRegistration`.
5. The returned `domain.Plan` is fully renderable — both frontends show it to the user for
   review before anything is written. `--dry-run` needs no plan confirmation on any write
   command: the write flows skip the refusal for an unconfirmed review, stop before writing,
   and carry the reviewed plan on `RunSummary.DryRunPlan` (not serialised to JSON). A real
   non-interactive run without `--auto-confirm` still returns `ErrPlanNotConfirmed`.

### Staleness Model

Staleness is evaluated per-field, never as a single "is this stale" boolean:

- **Agents** compare three independent fields — `version` (the source file's own version),
  `mosaic_transform_version`, and `mosaic_injections_version` (both sourced from the harness
  descriptor, so a harness update alone can mark every agent stale even if no source file
  changed). The deployed field names carry the `mosaic_` prefix; each read site accepts the
  legacy unprefixed names (`transform_version`, `injections_version`) as fallback so that
  files produced before the prefix migration are not spuriously stale. The prefixed name wins
  when both forms are present. The complete pairing of deployed names to legacy aliases is
  defined in `Tools/Deployment/internal/agentfields` — no read or write site scatters literal
  prefixed strings; all derive from that registry. The registry also covers the `role` field:
  freshly deployed agent files carry `mosaic_role`; files deployed before the prefix migration
  carry the bare `role` key, which is accepted as a legacy fallback at every read site. A file
  carrying only the bare `role` key is **not** classified as stale on that basis alone —
  key-name migration is not a staleness input, only version-stamp and content comparisons are.
- **Orchestrator harness region.** Orchestrator-role agents also compare
  `orchestrator_injections_version`, read from the deployed `OrchestratorHarnessConstraints`
  region. When the source has no such marker and the harness supplies no (or blank)
  orchestrator content, the region can never be written, so the app layer
  (`orchestratorRegionUndeliverable`) lists that agent key in
  `plan.Input.OrchestratorRegionUndeliverable` and the planner expects an empty orchestrator
  version for it (`descriptorForAgent`): the file compares clean after one write. A markerless
  source on a harness that does have orchestrator content is unchanged: it stays stale and the
  undelivered-content warning repeats on every update. With the marker, a deployed file lacking
  the region is stale once, then clean. Nothing injects the region forcefully.
- **Skills** and **hook bundles** compare a single `version` field each.
- **Catalog change.** Every agent, skill file and hook bundle with a manifest entry is also
  stale when the catalog id recorded in its entry and the id of the catalog that supplies it
  now are both known and differ (`plan.CatalogStaleness`, delta field `source_catalog`). The
  reason names both ids and comes last. An unknown side (pre-stack manifest, non-stack
  catalog) contributes nothing. When both ids are equal but the recorded and current catalog
  names are both known and differ, the id may be shared by two catalogs and the item gets a
  name-collision warning (`CatalogDrift.Warning`), not a reason.

Each mismatching field produces a `VersionDelta` (field name, deployed value, source value)
and its own entry in `PlanItem.Reasons` (a list; `AddReason` skips an exact duplicate and
nothing replaces an earlier reason). Agent reasons are added in the order: edit, version
fields, no-version-info note, workflow, protocol, bundle, catalog. This granularity lets the
TODO/summary views and the log explain *why* something is stale, not just *that* it is.
Agent updates also carry the built-in tools the update adds to or removes from the tools field
as reasons (`app/update_tools_reasons.go`, computed by `transform.ToolsChange`, the same
function that decides the written tools field).

### Transformation (transform, applied per plan item during execution)

`transform.Apply` is invoked once per Create/Update/conflict-overwrite plan item, always as
a pure function: source bytes + harness module + request context in, output bytes + audit
`Report` out.

**Deployed bytes (`internal/app/deployed_bytes.go`).** All four flows (`update`, `workflows`,
`deploy`, `agents`) hand the content step the bytes of the file being rewritten through one
rule, `deployedBytes`; `readPathFor` is the single place that decides which file an item is read
from (its target path, or a flow-supplied override such as a recorded legacy file). With
deployed bytes, project regions, custom regions and tool choices are kept; without them an item
is rendered as a create. The tools field of a rewritten agent is merged with the deployed one
(`transform/tools_step.go`, `MergeToolsField`): built-in tools follow the catalog, custom tools
found in the deployed field are kept, and run-produced custom tools are added; the frontmatter
is otherwise the user's. `deploy` and `agents` also keep a rewritten agent's deployed model
unless the run resolved one for it (`keepDeployedModels`, `rerun_models.go`; `deploy` counts persisted tier mappings as run-supplied, `agents` does not). `deploy` keeps the
deployed `InfrastructureAgents` declarations only when the request made no infrastructure
selection; any selection, including an empty one, replaces them (`Request.ClearInfrastructureAgents`).

**GHCP legacy agents in plan and review (`ghcp_agent_legacy_paths.go`, `plan/build_legacy_agent.go`).**
Workspaces from earlier releases hold agents as `X.md`; the current build writes `X.agent.md`.
In all four flows `applyRecordedLegacyAgents` runs right after the deployed-state probe (and, in
`deploy` and `agents`, before model resolution): an agent whose `X.agent.md` is absent while the
manifest records its `X.md` and that file exists gets the `X.md` state as its deployed state, and
its target path -> legacy path lands in `plan.Input.LegacyAgentPaths`. It works from planned paths,
so agents without a `NumericID` are covered; an `X.md` without a manifest record is ignored.
The planned-path probe applies the same corroborated rule: a file found by numeric id is the
agent's deployed state only when corroborated (deploy stamp, manifest record at its own path, or
manifest record at a vanished path while no other present file is the recorded deployment);
otherwise it is a foreign file and the probe treats the planned path as undeployed.
`classifyAgentItemLegacyAware` then classifies such an agent against the manifest record of the
legacy path and plans it as an update with `PlanItem.RenamedFrom` set and the reason
`renamed from <X.md>` (plus `; stale: ...` when stale), never as a create or conflict.
`migrateLegacyGhcpAgents` keeps the planner's action and reason for these items and only adds the
`X.md` removal. `deploy` and `agents` ask no agent model question for a migrating agent and ask a
tier only when a non-migrating agent uses it (`splitMigratingAgents`, `resolveMigratingModels`); the
legacy file's model is kept unless the run supplied one. The content step receives the legacy `X.md` bytes for these items: `deployedBytes.withMigratedAgents`
(`deployed_bytes_migration.go`) captures them read-only when the rule is built (after review, before the
executor removes `X.md`), never from `.mosaic/backups/`; a rename with nothing stale keeps the legacy bytes
verbatim (`keepingUnchangedMigrations`).

1. **Frontmatter shaping** — the harness module's `Frontmatter` method returns a plan of
   field removals, field sets, and key order; `Apply` executes it in a fixed order (remove →
   add/overwrite → model field → version stamps → tool fields → reorder) so that a field
   dropped and re-added under the same key by different steps resolves predictably. Every
   field mutation is recorded as a `FieldChange` (key, before, after, reason) for the audit
   trail.
2. **Tool resolution** — generic tool names (or a scalar placeholder like
   `{tool-permissions}`) are resolved to harness-specific tool fields entirely through
   `Module.Tools`/descriptor `PlaceholderExpansion`; unmapped or skipped tools produce
   `GapUnmappedTool` rather than silently disappearing.
3. **Injection region handling** — each `<Name type="project">` region in the body is resolved
   according to its class:
   - **Harness-class** injections are always refreshed from the module on every transform
     (never lifted from the previously-deployed file) — they represent harness-owned content.
   - **Project-class** injections are emptied (with a `GapEmptyInjection` gap) on a brand-new
     deployment, or lifted byte-identically from the previously-deployed file on an update.
     An injection point newly added in the source (absent from the deployed file) starts
     empty rather than erroring.
   - **Workflow-class** (`AvailableWorkflows`) is fully reassembled every time from the
     currently-selected workflow blocks, in selection order — never merged with prior
     content, to prevent duplication.
   - An injection point present in the previously-deployed file but no longer present in the
     source is **orphaned**: its content is dropped from the output, but surfaced via a
     `GapRemovedInjection` gap (with the discarded content attached) so nothing is silently
     lost — the user can recover it from the pre-write backup if needed.
4. Body prose outside injection regions is never touched — this is what "byte-exact
   fidelity" means in practice: a re-run with no actual content change produces byte-
   identical output.

### Execution (deploy)

1. **Deployment root resolution (once, before any content write)** — the executor probes
   writability using the first Create/Update plan item. It tries, in order: the workspace
   itself, then `<MosaicRoot>/MosaicDeploy/fallback/<workspace-slug>/`, then
   `<os-temp>/mosaic-deploy/<workspace-slug>/`. Whichever tier succeeds becomes the
   deployment root for the *entire* run — the tier is never re-evaluated mid-run. If none of
   the three tiers are writable, the run fails outright.
   - When a fallback tier is used, every item is still physically written there (so the
     deployment is complete in one location), but each per-item action record is marked
     failed with respect to the workspace (the user's actual intended target), and a
     `GapFallbackLocation` gap is emitted so the user knows to move the files manually.
2. **Per-item execution** — for each plan item, in plan order:
   - `Unchanged` items are recorded as taken with no write and no manifest change.
   - `Create`/`Update` items call back into `transform.Apply` (via the injected `Content`
     function — the executor never imports `transform` directly, keeping it testable without
     a full transform pipeline) and write the result.
   - `Conflict` items require a caller-supplied decision per target path (`Skip` /
     `Overwrite` / `BackupThenOverwrite`); a missing decision for any conflict item is a
     programming error (`ErrUndecidedConflict`) — the app layer must resolve every conflict
     before calling `Execute`.
   - `Plan.Removals` and `Plan.Replacements` are handled before the per-item writes: each
     removed file (and its manifest entry, when `DropEntry` is set) and each replaced file
     is first backed up under `.mosaic/backups/`, and the result reports both lists. They
     are used for the GHCP agent migration from `X.md` to `X.agent.md` in the deploy flows
     and for the GHCP-pair Transform, which replaces the source deployment; every other
     run leaves them empty. In atomic mode a failure reverses the journaled writes.
   - `BackupThenOverwrite` copies the current on-disk file to
     `<workspace>/.mosaic/backups/<relative-path>.<RFC3339-compact-with-nanoseconds>.bak`
     before writing the new content, so repeated backups of the same file in the same run
     never collide.
3. **Hook deployment and registration** — hook bundle files are copied to the harness's
   declared target directory; claude-code uses `.claude/hooks/`, while ghcp-cli and
   vscode-ghcp both use `.github/hooks/` (a workspace holds only one of the two GHCP
   targets, decided by the harness of the manifest entries: `detectGhcpTargets` in
   `app/ghcp_targets.go`). In Update,
   hook membership is not a selection: a Catalog hook is included when at least one file of
   the harness's hook variant is on disk (`deployedHookIDs` in update_hooks.go, using the
   layout-aware `probeHookPlanPresence`), and its deployed version comes from the manifest.
   Each hook file has its own manifest entry (kind hook, the bundle as key, the file's own
   target path and content hash, an owned-content record of the whole file); registration
   files the user owns get no entry. A hook file with no manifest record is a conflict. A
   bundle-level entry recorded before per-file entries (empty-content hash) is overwritten
   without a conflict prompt and replaced by per-file entries; a bundle with some files
   missing is "damaged" (`Reconciliation.Damaged`) and completed by the next update. An edited
   hook file is an update with `BackupBeforeWrite`. Hooks never deployed are never
   added; refreshed files are overwritten and files the new version dropped stay.
   Registration steps (edits to files the tool doesn't own, e.g.
   `.claude/settings.json`) follow a fixed policy: not performable → always a manual-step
   gap; performable and target absent → write the fragment silently; performable and target
   present → never modify it, always emit a registration gap so the user pastes it in by
   hand. This "never touch a file that isn't ours to fully own" rule is deliberate — the tool
   does not attempt partial edits of user-owned config files.
4. **Manifest and TODO persistence** — the executor builds the final manifest from what
   actually landed on disk (not from what the plan predicted), so a partial failure mid-run
   still leaves a manifest that matches reality. The TODO file combines every gap collected
   across all three earlier stages (plan, transform, deploy) into one ordered checklist.
5. **Outcome classification** — `OutcomeFailed` only when an actual content write failed
   mid-plan (not merely a fallback); a complete fallback deployment or any skipped conflict
   produces `OutcomeCompletedWithGaps`; otherwise `OutcomeSuccess`.

### Manifest Lifecycle

The manifest is the pipeline's only persistent memory of prior runs. Its `Store.Load` never
collapses distinct failure modes into a generic empty result — absent, empty, corrupt, and
future-schema manifests are each a distinct `State`, and `plan.Build` treats every
non-present state identically (conservative: on-disk files are treated as possible
conflicts) rather than guessing. Content hashes use `sha256:<lowercase-hex>` with **no
normalisation** — a line-ending-only change between what's on disk and what the manifest
recorded is a real difference, not noise to be smoothed over. Edit detection compares the
owned-content records, not the whole-file hash (see Edit detection above).

**Schema 2.** One manifest holds several harnesses: every entry has a `harness`, a section per
harness records `protocol_source`, `bundle_source` and `updated_at`, `tool_version` and
`catalog_stack` sit at the top level, and there is no top-level `harness_id`. `SchemaVersion`
is `"2"`; `Load` still reads schema `"1"` and upgrades it in memory (`manifest/migrate.go`):
entries under `.claude/` and `.opencode/` take their harness from the path, other entries
take the old `harness_id` when that harness's descriptor paths cover the entry (this
attributes `.github/` entries), and unattributable entries go to `Snapshot.MigrationDropped`
with `DropReasonUnattributed` — their files stay and count as unrecorded. Nothing is written
by `Load`; `Save` always writes schema 2, so older builds, which report the manifest as
future-schema, refuse it.

**Reconciliation.** Every flow reads the manifest through `loadReconciledManifest`
(`app/manifest_reconcile.go`): load, apply the migration result, then `manifest.Reconcile`
the whole manifest with the disk (presence only, in memory). An entry whose file is missing is
dropped (`DropReasonMissing`); a hook bundle with some files missing is kept and reported as
damaged, all missing is dropped; a harness section left without entries goes too. Migration
and reconciliation drops are carried to `Plan.DroppedEntries`, shown in plan review and the
dry-run report, and in the transform result (`droppedEntries`). The flow then narrows the
snapshot to its own harness (`forHarness`), so a run sees and rewrites only its own entries.

## External module runs

- The planner plans only the artifacts an external module supports and names the rest in `Plan.UnsupportedArtifacts` (`plan/supported.go`).
- A failed module request yields no plan. The executor obtains all content before its first change (`ExecRequest.ModuleFailure`), so a failed run writes nothing. Details: [Harness System](../HarnessSystem/Index.md).

## Relationships

| Talks To | For |
|----------|-----|
| Harness System (`domain.HarnessModule` via registry) | `plan` calls `TargetPath`/`Tools`/`HookPlan` to resolve where things go and how they're shaped; `transform` calls `Frontmatter`/`Tools`/`Injection` to get harness-specific content. Neither package imports a specific harness — only the port interface. |
| Use-Case Layer (`app`) | Constructs `plan.Input`/`ExecRequest` from catalog + manifest + user selections, invokes `plan.Build` then (after review) `deploy.Executor.Execute`, and supplies the `Content` callback that bridges plan items to `transform.Apply`. |
| Frontends (via `app`) | Never call pipeline packages directly; all pipeline access is mediated by `app`. |

## Key Concepts

| Concept | Meaning |
|---------|---------|
| Plan item action | One of Create / Update / Unchanged / Conflict — the single classification a plan item carries into execution. |
| Version delta | An independent per-field staleness signal (`version`, `mosaic_transform_version`, `mosaic_injections_version` for agents; a single `version` for skills/hooks). Deployed field names carry the `mosaic_` prefix; legacy unprefixed names are accepted as fallback (prefixed wins when both present). The `role` field follows the same pattern: deployed as `mosaic_role`, legacy bare `role` accepted as fallback; key-name difference alone is not a staleness signal. |
| Orchestrator inclusion rule | The orchestrator is included unconditionally in every run mode except standalone-only. `OrchestratorExcludedFor(mode)` is the single authority for the mode → boolean decision; both the artifact-probe path and `plan.Build` derive `sel.ExcludeOrchestrator` from it, so the two paths cannot disagree. |
| Update set-membership rule | In `ModeUpdateWorkspace`, which agents to staleness-check is determined by a workspace scan of the harness's deployed-agents directory (`scanWorkspaceAgents`), not by workflow discovery. Every `.md` file found there is classified in one pass: catalog-matched files enter `plan.Selection.ScannedAgentKeys` and the full staleness pipeline. A numeric-id match alone does not make a file an agent's deployed copy: it counts only when corroborated by a MOSAIC deploy stamp, a manifest record for the agent at the file's own path, or a manifest record for the agent at a path that no longer exists (a rename) while no other present file is the agent's recorded deployment. Any other file that shares the id is a foreign file: it is left alone, never counted for the ambiguous-id error, warned about in `latest.log`/`history.log` and the TODO file when it shares an id with an agent the run handles, and handled through the conflict prompt when it sits at the agent's own file name. Prompts and dry-run output name the file actually on disk, not the planned path; unmatched but two-signal-eligible files enter the harness-only consent path; neither-classified files are left byte-identical with no plan item. The scope is agents only — skills keep their current derivation, and hooks are the already-deployed set (see Hook deployment, step 3). Workflow discovery feeds `plan.Input.WorkflowIDs` for orchestrator workflow-set drift reporting only; it no longer gates which non-orchestrator agents are checked. The manifest is a complementary per-item lookup, not an inclusion gate: an agent present in the workspace but absent from the manifest is still staleness-checked. No reconciliation pass adds catalog agents missing from the workspace — Update only updates what is deployed. |
| Injection class | Harness / Project / Workflow — determines whether region content is always refreshed, preserved-then-refreshed, or fully reassembled. |
| Gap | A structured "this needed a human decision or couldn't be automated" signal, produced at any of the plan/transform/deploy stages and funneled into `todo`. |
| Fallback tier | Workspace / MOSAIC-root / OS-temp — the three-tier writability chain resolved exactly once per run. |
| Deployment root | The single resolved directory (one of the fallback tiers) that every content write in a run targets. |

## Boundaries

- **Owns:** Reading catalog sources (every layer of the stack; the protocol and bundle come from the layer that supplies them, not a fixed MOSAIC-root path); computing what a run would do; shaping generic content
  into harness-specific bytes; performing the actual writes, backups, hook registration, and
  manifest/TODO/log persistence for one run.
- **Does Not Own:** Deciding *which* harness, workspace, workflows, or agents to use (that's
  the Use-Case Layer, via user interaction); knowing *how* a specific harness maps tools or
  frontmatter fields (that's the Harness System, reached only through `domain.HarnessModule`);
  presenting plans or prompting the user (that's the frontends).

## Invariants & Conventions

- `plan.Build` and `transform.Apply` perform no I/O, no clock reads, no randomness — every
  input arrives as a field on a request struct, enforced at build time by the import-boundary
  guard (`tools/importcheck`), not just convention.
- The deployment root is resolved exactly once per run, before any content write; it is never
  re-probed mid-run even if a later write to that root would fail.
- A file found on disk that cannot be confirmed as tool-written (no manifest, manifest
  unusable, no record for its target path, or unparseable) is always classified as a conflict,
  never auto-created or auto-overwritten.
- A local edit of Deploy-owned content (agent body outside project and custom regions, judged
  on the decoded form; whole skill and hook files) is never lost silently: when a record vouches
  for the file it becomes an update with a backup, otherwise the file is a conflict. Project and
  custom regions and the frontmatter are the user's, on every harness, and never count as edits.
- The manifest is reconciled with the disk before every action, and the entries dropped by
  reconciliation or by the schema-1 migration reach the plan and the preview.
- Content hashes are never normalised — byte-for-byte comparison only.
- Harness-class injection content is always regenerated from the module; project-class
  content is only ever lifted from what was actually deployed before, never invented.
- Registration steps never modify a workspace file that already exists; they either write to
  an absent target or defer to a manual TODO item.
- The manifest written after execution reflects actual on-disk state, including through a
  partial failure — it is never derived purely from the pre-execution plan.
- Catalog ids are unique within a stack, and the numeric agent ids of the resolved agents are
  unique across it; a violation is a composition error raised before any plan is built.
- Conflict-report lines (either severity) and the stack in effect never change a run's outcome
  or exit code. The persisted stack is written to the manifest only by runs given stack input,
  as `catalog_stack`; manifest entries carry the supplying catalog, and workflows (embedded in
  the orchestrator, no manifest entries) get provenance per resolved item in the stack.
- Every gap raised anywhere in the pipeline (plan, transform, deploy) flows into exactly one
  `todo.Collector`, so the TODO file and on-screen summary are always in agreement.
- The collector stores a gap once per identity until `Reset` (`internal/todo/gap_identity.go`).
  `AddGap` copies the gap kind into `TodoItem.Kind` (not serialised), which lets the CLI pick
  out the undelivered-orchestrator-content and role-forbidden-region warnings for console output.
  The planner and the transform both report a missing model and an unmapped tool, so for
  `GapNoModel` the identity is the agent (Subject) and for `GapUnmappedTool` it is agent (Owner)
  plus tool (Subject); wording, detail and fragment do not matter and the first report wins.
  Every other kind is identified by all fields, so gaps that differ in detail or fragment are
  all kept. Both sources set Owner = agent and Subject = tool for unmapped tools; a skipped
  custom tool is reported only by the transform and still gets its entry. `--strict-models`
  reads the plan's own gaps and is unaffected.

## Kept custom workflows

During `update` and `workflows`, a deployed workflow the catalog stack does not supply is a kept workflow. `plan.ResolveArtifacts` resolves only catalog-supplied workflow ids; kept ids are carried separately (`plan/resolve_kept.go`) and their agents are not pulled in. In the Workflow-class region (`AvailableWorkflows`) kept blocks are emitted byte-for-byte in selection order: `transform` marks them `Kept`, skips line-ending conversion for them, and does not place a custom region nested in a kept block a second time (`transform/workflow_kept_region.go`). Kept blocks are found by `transform.KeptWorkflowBlocks`; a line that begins with a workflow tag and carries more content on that line fails the call, so nothing is written for that file. Each kept id yields a `GapWorkflowKept` warning once, even when both orchestrator-role files hold it. The unknown-workflow removed-layer hint belongs to `deploy` only.

## Known Complexity

No further tier is recommended for this scope at this time. The five-stage flow, the
staleness model, and the injection merge policy are the load-bearing complexity here, and
they are captured above at a level a KB consumer can act on without re-deriving them from the
classification/execution code. If the docformat parsing/serialisation model (byte-exact
frontmatter and boundary-tag handling) proves to need independent reference documentation for
consumers working directly on document mutation logic, that would be the next candidate for a
deeper tier — it was not split out here because no flow in this pipeline requires understanding
its internal parsing algorithm, only its documented guarantees (byte-exact round-trip,
section/injection boundary recognition).

## Input validation notes

- An unknown hook id in the selection makes `plan.ResolveArtifactsFrom` return `*plan.UnknownHookError` (matches `plan.ErrUnknownHook`, names the searched catalogs), like unknown workflow and agent ids, before any write. A known hook the harness has no target for is still skipped silently in `Build`.
- `update` and `workflows` call `requireExistingWorkspace` (app/workspace_exists.go) before any write: a missing or non-directory path returns `app.ErrWorkspaceNotFound` (exit 1). `deploy` still creates a new folder.
