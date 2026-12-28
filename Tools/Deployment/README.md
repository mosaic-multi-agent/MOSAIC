# mosaic-deploy

`mosaic-deploy` transforms and installs MOSAIC generic agent definitions into a
target AI harness workspace. It handles several operations:

- **Deploy** — create a new workspace from scratch by selecting agents, skills,
  workflows, and model assignments, then writing every file in one pass.
- **Update** — bring an existing workspace up to date with the latest agent
  versions, preserving project and custom regions, models and tool choices; also refreshes
  hook bundles that are already deployed.
- **Deploy agents** — deploy a chosen mix of subagents, utility,
  infrastructure and standalone agents and their required skills, without
  touching workflows or hooks; declarations for new infrastructure agents are
  added to an existing orchestrator.

The tool reads from a stack of catalogs (generic agents, skills, hook bundles,
workflow definitions; by default the MOSAIC default catalog alone, see
[Catalog stacks](#catalog-stacks)) and writes harness-specific files to a workspace you own.
It never modifies MOSAIC sources.

---

## Contents

- [Installation](#installation)
- [First run](#first-run)
- [The main flows](#the-main-flows)
  - [Deploy — create a new workspace](#deploy--create-a-new-workspace)
  - [Update — bring a workspace up to date](#update--bring-a-workspace-up-to-date)
  - [Utility/infrastructure only — deploy a subset without workflows](#utilityinfrastructure-only--deploy-a-subset-without-workflows)
  - [Runner deployment](#runner-deployment)
- [Harness-only agents](#harness-only-agents)
  - [How Update detects harness-only agents](#how-update-detects-harness-only-agents)
  - [Refresh-scope prompt](#refresh-scope-prompt)
  - [What is never touched](#what-is-never-touched)
  - [Version staleness](#version-staleness)
- [Catalog stacks](#catalog-stacks)
- [Promote — generate a generic agent from a harness-only file](#promote--generate-a-generic-agent-from-a-harness-only-file)
- [Config file reference](#config-file-reference)
  - [tool-config.yaml](#tool-configyaml)
  - [user-config.yaml](#user-configyaml)
- [Runtime layout](#runtime-layout)
- [Harness modules](#harness-modules)
- [Build from source](#build-from-source)
- [Import-boundary guard](#import-boundary-guard)
- [Relationship to boundary_transformer.py and boundary_validator.py](#relationship-to-boundary_transformerpy-and-boundary_validatorpy)
- [Troubleshooting](#troubleshooting)

---

## Installation

### Option 1 — Install from the MOSAIC repository (recommended)

Run the following from `Tools/Deployment/` (requires [Task](https://taskfile.dev)
and Go 1.22+):

```sh
task install
```

This compiles the binary for your current platform and writes it to the MOSAIC
root directory. It also creates the `MosaicDeploy/` runtime tree and seeds it
with default config files if they are not already present. Existing config
files are left untouched. The tool itself also creates a missing
`user-config.yaml` or `tool-config.yaml` from the commented templates on
startup, so a pre-built binary needs no manual seeding.

After install, the MOSAIC root contains:

```
MOSAIC/
  mosaic-deploy[.exe]           # the binary
  MosaicDeploy/
    config/
      tool-config.yaml          # project-level config (commit this)
      user-config.yaml          # per-user config (do NOT commit)
    harnesses/                  # optional runtime harness modules
    logs/
      latest.log                # most recent run
      history.log               # all runs, newest first
    fallback/                   # second-choice deployment target
```

### Option 2 — Download a pre-built binary

Download the binary for your platform from the release page and place it in
the MOSAIC root directory. The tool creates the `MosaicDeploy/` tree and any
missing config file on its first run; `task install:config` from
`Tools/Deployment/` does the same up front.

### Prerequisites

- Go 1.22 or later (only for building; the binary itself has no runtime dependency)
- [Task](https://taskfile.dev) (only if using the Taskfile)
- The MOSAIC repository cloned locally

---

## First run

From the MOSAIC root, with the binary installed:

```sh
# Interactive TUI (requires a terminal)
./mosaic-deploy

# CLI — deploy a new workspace
./mosaic-deploy deploy --harness claude-code --workspace /path/to/my-project --auto-confirm

# CLI — update an existing workspace
./mosaic-deploy update --harness claude-code --workspace /path/to/my-project --auto-confirm

# CLI — deploy a chosen mix of agents
./mosaic-deploy agents --harness claude-code --workspace /path/to/my-project --yes
```

On Windows, use `.\mosaic-deploy.exe` instead of `./mosaic-deploy`.

When you launch the TUI (no arguments; it takes no flags), a guided workflow
starts at the mode screen and walks you through the harness, workspace path,
catalog stack, agent and workflow selection, and model assignment. Deploy
workspace, Deploy agents, Deploy hooks and Promote ask harness, then path, then
stack. Update workspace, Change workflows and Transform harness ask the path
first, then the harness, then the stack; the harness screen offers only the
harnesses recorded in the manifest at that path (one usable recorded harness is
selected automatically; with no usable manifest it shows the full list).
Transform asks the target harness right after the source harness. Esc on a
later entry screen goes back one screen keeping your choices; Esc on the mode
screen exits. After a run any key returns to the mode screen with the previous
mode and harness highlighted. Selections made during a TUI run are persisted in
`user-config.yaml` so repeated runs are faster. After you answer the custom tool
question, Deploy offers to save the answer as a `tool_destinations` entry for the
harness (the target harness in transform) in `user-config.yaml`; accepting stops
later runs on that harness, also in the same session, from asking for that tool
again. Declining saves nothing, and non-interactive CLI runs get no offer. See
[configuration](docs/configuration.md#tool_destinations).

---

## The main flows

### Deploy — create a new workspace

The deploy flow creates a new workspace. It:

1. Asks you to select a harness (claude-code, opencode, ghcp-cli, etc.) after
   you pick the mode
2. Asks for a workspace path (must exist or be creatable), then the catalog stack
3. Lets you select workflows to include in the orchestrator
4. Lets you select utility agents
5. Maps tier-level model preferences
6. Shows a plan for review before writing any file
7. Writes every agent, skill, and hook file

After deploy, the workspace contains harness-specific agent files ready to use.
A `TODO.md` checklist is written to the workspace root listing any items that
need manual attention (empty injection sections, unmapped tools, hook registration steps).

**CLI example:**

```sh
./mosaic-deploy deploy \
  --harness claude-code \
  --workspace /path/to/my-project \
  --selections selections.yaml \
  --auto-confirm
```

**Selections file (`selections.yaml`):**

```yaml
workflows:
  - brownfield-tdd
  - build
utility_agents:
  - code-reviewer
tier_models:
  HIGH: claude-opus-4-5
  LOW: claude-haiku-3-5
```

Pass `--dry-run` to see the plan without writing any files.

### Update — bring a workspace up to date

The update flow updates an existing workspace to the latest agent versions. It:

1. Reads the deployment manifest (written by the previous deploy/update)
2. Computes which files are stale (version, transform_version, or an injection version changed)
3. Identifies files it cannot confirm as its own: unparsable, or with no manifest record
4. Shows a plan for review
5. Applies updates, using your chosen conflict resolution strategy for those files

**Conflict resolution (`--conflict`):**

| Value | Behaviour |
|-------|-----------|
| `skip` (default) | Leave the file unchanged; add it to the TODO checklist |
| `overwrite` | Replace with the latest version |
| `backup` | Copy the file to `.mosaic/backups/<path>.<timestamp>.bak`, then overwrite |

`update` on the command line never prompts: without `--conflict` it leaves such files
unchanged, as `skip` does. Each skipped file gets one "Skipped files" TODO entry. Its
skip reason (also in `latest.log` and the JSON output) names what is wrong with the
file (not written by MOSAIC, could not be read, locally modified, or no Deploy record
of writing it) and what decided the skip (your answer in the TUI, `--conflict skip`,
a closed prompt, a non-interactive run without `--conflict`, a dry run, or Deploy
itself).

**Agent id claimed by more than one deployed file:** when two or more files that a
MOSAIC deploy stamp or a manifest record corroborates declare the same agent id,
deploy, deploy agents, update and workflows (CLI and TUI) skip only that agent and
leave all of those files unchanged. The log shows the agent as skipped, and a
"Skipped files" TODO entry names the agent, the id, every conflicting file and the
fix (remove or rename the extra file, or give it its own id). The run continues and
ends as `completed-with-skips` (exit code 2) without a failure report.

**What an update keeps.** Only project and custom regions, models and tool choices survive an update. Edits elsewhere in an agent or skill file are replaced the next time the file is rewritten, and `--conflict` does not protect them. Keep your own content in project and custom regions.

**Hook refresh:** Update also refreshes hook bundles that are already deployed in
the workspace (files of the harness's hook variant found on disk) when the Catalog
version is newer than the version recorded in the manifest. Up-to-date hooks are
reported unchanged and are not rewritten. Update never adds a hook that is not
deployed; use Deploy or the deploy-hooks mode for that.

- Refreshed hook files are overwritten with the Catalog version (local edits are
  lost); files the new version no longer has are left in place.
- An existing registration target (for example `.claude/settings.json` or
  `.github/hooks/mosaic-logger.json`) is never modified. For every refreshed hook
  whose registration target exists, the update reports a TODO with the registration
  fragment, whether or not the fragment changed. A missing registration target is
  created. Up-to-date hooks and hooks skipped in a conflict produce no registration
  TODO. The TODO is produced when the update is applied; it is not listed in the plan
  review and `--dry-run` reports none.
- A deployed hook with no manifest record is treated as a conflict:
  `--conflict skip` leaves it as is, `overwrite` and `backup` refresh it.
- Both GHCP harnesses (`ghcp-cli` and `vscode-ghcp`) use `.github/hooks`, and
  `claude-code` uses `.claude/hooks`; Update refreshes the hook folder of the
  harness it runs for.
- For a GHCP workspace, Update also migrates agents the manifest records as `X.md`
  to `X.agent.md`, with backups under `.mosaic/backups/`.

**CLI example:**

```sh
./mosaic-deploy update \
  --harness claude-code \
  --workspace /path/to/my-project \
  --conflict backup \
  --auto-confirm
```

### Agents only — deploy a subset without workflows

The agents flow deploys a chosen mix of subagents, utility agents, infrastructure agents, and standalone agents plus the skills they require. It never asks about workflows or hooks. Use it when you want to add or refresh agents in a workspace that already has its orchestrator and workflows configured.

If an orchestrator file (`orchestrator.md`, `orchestrator-script.md`) is already present, declarations for newly deployed infrastructure agents are added to it. Existing declarations, including hand-added ones, are kept, and a re-deployed agent is refreshed in place, keeping its project and custom regions, models and tool choices. An orchestrator the tool cannot confirm as its own follows `--conflict`; when skipped, a TODO entry explains the manual step. No orchestrator is created when none is present, and its workflows are not changed: injecting infrastructure agents keeps the deployed workflow tables exactly as they are, and does not add the `Row` column described below.

### Workflow `Row` column

Whenever mosaic-deploy rebuilds workflows into an orchestrator (a full deploy or `mosaic-deploy workflows`), it adds a first-column `Row` (1..N) to each workflow routing table. Catalog workflow sources never contain it and authors do not write it. The Runner accepts tables with or without the column, and refuses a table whose `Row` numbers do not match row positions, for example after a hand edit. Orchestrators deployed before this column existed gain it only when their workflows are next redeployed, for example with `mosaic-deploy workflows`. A version stamp does not trigger it.

The update flow likewise refreshes catalog-backed infrastructure declarations in the orchestrator when their definition changed in the catalog; it never adds new declarations or touches hand-added ones.

### Kept custom workflows

`update` and `workflows` keep deployed custom workflows that the catalog stack does not supply. A kept workflow stays in the orchestrator exactly as deployed and is not updated or validated; the run warns `<id> is not in the catalog stack; kept as deployed, not updated or validated.` (also with `--dry-run`). In the `workflows` checklist these appear with the hint `not in catalog; deployed only` and start unchecked, like deployed catalog workflows: confirming without ticking one removes it, and the run summary names it. `update` keeps all of them. An explicit `--workflows` id the catalog does not supply is accepted only when it names a deployed custom workflow; any other is an unknown-workflow error. These two flows do not show the removed-layer hint for unknown ids; `deploy` does. If a deployed orchestrator file has a line that begins with a workflow tag and carries more content on that line, the update for that file fails and nothing is written.

**CLI example:**

```sh
# Ask interactively which agents to deploy.
./mosaic-deploy agents \
  --harness claude-code \
  --workspace /path/to/my-project

# Non-interactive: pre-answer the selection (unspecified classes are empty).
./mosaic-deploy agents \
  --harness claude-code \
  --workspace /path/to/my-project \
  --utility "code-reviewer,test-runner" \
  --infra "docker-manager" \
  --yes
```

Pass `--dry-run` to see the plan without writing any files. See the [CLI Reference](docs/cli.md#agents-subcommand) for the full flag list and pre-answer convention.

### Runner deployment

The MOSAIC Runner (`mosaic-run`) executes workflows by invoking agents via the
harness CLI (e.g., `opencode run --agent <id>`). Some harnesses block CLI
invocation of agents deployed with restrictive frontmatter — for example,
OpenCode refuses to run agents marked `mode: subagent` from the command line
because that mode is reserved for agents spawned as child tasks by another agent.

Runner deployment places the script-mode orchestrator alongside the regular
agents in the harness's standard agents directory. No flag is needed: every
deploy writes it when the catalog has one, and update refreshes it when it is
present in the workspace.

**What changes:**

| | Regular directory | Notes |
|---|---|---|
| **Path** | `.opencode/agents/` | Single directory; Runner reads from here |
| **Subagents** | Standard frontmatter (e.g., `mode: subagent`) | Runner transforms these at runtime (see below) |
| **Orchestrator** | Both regular and script-mode orchestrator | `orchestrator-script.md` added alongside the regular orchestrator |

The regular directory is unchanged for interactive orchestration. The Runner
applies harness-specific transforms to agent files at runtime without modifying
the deployed files permanently — it backs up the originals, transforms in-place
for the run, and restores on completion. See the Runner's agent snapshot
documentation for details.

**Note on runtime directories:** The Runner creates a `.agents-backup/` sibling
directory (e.g., `.opencode/.agents-backup/`) at runtime for name-based harnesses
(OpenCode, GHCP CLI) as a safety backup during active runs. This directory is
created and deleted by the Runner and is not a deployment artifact. On Claude Code
the Runner creates no directory; an `agents-runner-{run_id}/` directory left by an
older Runner version is not a deployment artifact and is safe to delete.

**Known Runner-specific transformations:**

| Harness | Field | Regular | Runner | Why |
|---------|-------|---------|--------|-----|
| OpenCode | `mode` | `subagent` | `primary` | `mode: subagent` blocks CLI invocation via `opencode run` |

This set is expected to grow as new harness-specific constraints are discovered.

---

## Harness-only agents

A *harness-only agent* is an agent file that lives in the workspace's
deployed-agents directory but has no counterpart in `Catalog/` — it was
authored specifically for one harness without a generic source backing it. The
Update flow detects and refreshes these agents automatically, without any
additional flag or configuration.

Harness-only **orchestrators** are out of scope. A file named `orchestrator.md`
or `orchestrator.agent.md` (matched case-insensitively by filename) is never
treated as a harness-only agent by the Update flow, regardless of its contents.

### How Update detects harness-only agents

Before running the conflict loop, the Update flow scans the active harness's
deployed-agents directory. A file is recognised as a harness-only agent only when
**both** detection signals are present:

1. **A MOSAIC version stamp in frontmatter.** Either the current
   `harness_version` stamp (written by `mosaic-deploy`) or the older
   `transform_version` stamp (written by
   `Tools/OldAgentsTransform/boundary_transformer.py`), in the `mosaic_`-prefixed
   or unprefixed form. A hand-authored file that carries neither is left
   completely untouched.

2. **A structurally valid set of canonical boundary tags.** The body must
   contain at least one `<Name type="core">` tag whose name is in the MOSAIC
   canonical vocabulary, and the document must pass structural validation
   (no unbalanced tags, no mismatched tags, no unknown `<Name type="managed">`
   names, no duplicate boundary names).

A file that fails either signal is skipped silently and receives no treatment
during the run. "Untouched" is an assertable property of the run, not an
implication.

**Prerequisite:** a hand-authored agent file must be run through
`Tools/OldAgentsTransform/boundary_transformer.py` before `mosaic-deploy update`
will recognise and maintain it. The transform stamps `transform_version` and
adds the boundary tag structure that satisfies signal two (files deployed by
`mosaic-deploy` already carry the `harness_version` stamp). Without that step the
file is invisible to the Update flow.

### Refresh-scope prompt

When one or more harness-only agents are found, the Update flow asks for each
how much of its content to regenerate. Two options are presented:

| Option | What it regenerates |
|--------|---------------------|
| **Refresh CommunicationProtocol only** | Only the `<CommunicationProtocol type="managed">` region |
| **Refresh all tool-managed DEPLOYED regions** | Every canonical `<Name type="managed">` region in the MOSAIC vocabulary |

An "Apply to all" variant of each option applies the chosen scope to every
remaining harness-only agent in the run without asking again, matching the
conflict loop's apply-to-all behaviour.

When the question is cancelled, skipped, or otherwise not answered, the tool
defaults to **Refresh CommunicationProtocol only**. The scope is never widened
without an explicit affirmative answer.

The prompt fires at most once per harness-only agent (or once total when the
apply-to-all option is used). It is suppressed entirely when no eligible
harness-only agents are found in the scan.

### What is never touched

For harness-only agents the tool owns only the regions it regenerates. Every
other byte in the file is left unchanged:

- **`<Name type="project">` content is preserved verbatim.** Injection regions
  are never merged, compared, diffed, or replaced. There is no generic source
  to validate them against, so they are carried through byte-identical. This is
  a hard guarantee, not a best effort.
- **`<Name type="core">` tag structure and section body prose are not
  reformatted or validated.** Without a generic counterpart there is nothing to
  align section structure against, so section tags, their order, and all content
  between them are left exactly as they are under every scope.
- **`<Name type="managed">` regions that are not in scope** are preserved
  byte-identical. Only the regions the chosen scope names are rewritten.
- **Frontmatter is not touched at all.** No field is added, removed, reordered,
  or restamped: no `version`, `protocol_version`, `bundle_version`, or other
  stamp is written for harness-only agents. Stamping implies a catalog source
  version to stamp from; harness-only agents have none, and writing a stamp would
  make the file appear catalog-backed on the next run.
- **No manifest entry is written.** Harness-only agents remain invisible to the
  deployment manifest. Detection stays purely the two-signal rule described
  above.

### Version staleness

Harness-only agents are always eligible for refresh regardless of whether their
frontmatter carries a `version` field. The Update flow never performs a staleness
comparison for these agents: they bypass the planner that compares deployed
versions against catalog source versions. The user's explicit scope answer (or
the default when the question goes unanswered) is the sole gate on whether the
file is written.

---

## Catalog stacks

The tool reads its sources from a **catalog stack**: an ordered list of catalogs, highest layer first. By default the stack is the MOSAIC default catalog (`<mosaic-root>/Catalog`) alone. `--catalog-folder <dir>` (repeatable; first is highest) adds user layers; `--include-default-catalog` adds the default catalog as the bottom layer. A CLI run that names a user catalog leaves the default catalog out unless `--include-default-catalog` is given, and that flag alone means the default catalog alone. The TUI shows a stack screen as the last entry screen in every mode, after the path and harness screens. The user-facing walkthrough (TUI keys, conflict report, provenance, persistence, reset to default-only, migration notice) is in [docs/DeploymentGuide.md](../../docs/DeploymentGuide.md#catalog-stacks); flags and output are in [docs/cli.md](docs/cli.md#catalog-stack-flags).

Resolution rules:

- Keyed items (agents of every role, workflows, skills, hook bundles) come from the highest layer that has the key; a skill or hook bundle is replaced whole.
- The orchestrator pair (`orchestrator` + `orchestrator-script`) comes from one layer, the highest that supplies the pair. A layer supplying only one of the two is a composition error. The pair is declared as an override with the single flag `orchestrator_pair: true`.
- `CommunicationProtocol.md` and `DeployedSections.md` are each taken whole from the highest layer that has the file.
- Harness injections are resolved per harness directory (`HarnessInjections/<Harness>/`): the highest layer having the directory supplies all of that harness's files, with no fallback to lower layers.
- There is no merge of the default catalog's skills and hooks into a custom catalog any more; skills and hooks come only from the layers.
- Every layer needs a `catalog-identity.yaml` (id, name, version, optional declared overrides). Stack validation (before anything is written) fails on: an empty stack, an invalid layer list, a layer that fails to load or has no valid identity, a duplicate catalog id, an incomplete orchestrator pair, and a numeric agent id used by two different resolved agents (a numeric-id collision is a composition error). `check-index` reports each layer in its own block.

**Boundary for harness injections.** Only the built-in harnesses resolve their injections through the stack. Descriptor-only harnesses (under `<mosaic-root>/MosaicDeploy/harnesses/`) load their injections from next to their descriptors. External harnesses get theirs from their module, which decides where they come from; MOSAIC reads no injection files for them (see [External Module Protocol](docs/external-protocol.md#ownership-the-module-supplies-everything-harness-specific)). The reference module `cmd/harness-opencode-module` chooses to read the two injection files from the folder of its own executable. A built-in harness whose injections no layer supplies is listed as not usable, and resolving it fails with an error naming the missing `HarnessInjections/<Harness>`. If the winning layer's directory exists but lacks `HarnessInjections.md` or `HarnessInjectionsOrchestrator.md`, or holds a file that cannot be parsed, the run fails and writes nothing; the error names the layer (id and root), the harness directory and the file, and says that injections are not merged across layers, so the layer must supply a valid file or drop the directory.

**Reports and provenance.** Items a higher layer shadows are listed in a conflict report (`info` when the winner declares the override, `warning` otherwise; it never changes the exit code). Harness-injection shadows are reported only for the harness the run deploys to. The manifest records the supplying catalog per entry (and the protocol and bundle suppliers); workflows have no manifest entries, so their provenance is per resolved item in the stack. A change of supplying catalog makes an item stale: when the catalog recorded for an agent, skill file or hook differs from the catalog that supplies it now, `deploy` and `update` replace the file from the current catalog and the reason names both catalogs (an unknown recorded or current catalog, e.g. a manifest written before stacks, changes nothing). CLI output reports the stack in effect (layers in precedence order and whether it came from stack input, the persisted stack, or the default alone).

**Persistence.** A write run (`deploy`, `update`, `workflows`, `agents`, `hooks`) given stack input stores the stack in the workspace manifest; later runs reuse it unless new stack flags are given (they replace it, never merge). `promote` reuses the stack of the workspace containing its file, `transform` that of its `--workspace`, and neither persists; `check-index` never reuses. `--include-default-catalog` alone resets a workspace to the default catalog.

---

## Promote — generate a generic agent from a harness-only file

The `promote` command produces a generic source file from a harness-only agent,
so that a one-off agent can be shared across harnesses through the normal
Deploy / Update flow. It is a separate, opt-in command and is never triggered
by an Update run.

### Eligibility

The source file must satisfy the same two-signal detection rule the Update flow
uses: a `harness_version` or `transform_version` stamp in frontmatter and a structurally valid set of
canonical boundary tags. An ineligible file is rejected with an error; nothing
is written.

### What promote generates

The generated generic file:

- **Keeps every `<Name type="project">` region**, with its tags, at any depth
  including inside managed regions. Its content is kept byte-identical by
  default, or emptied when you choose to (`--empty-project-regions` on the CLI,
  the keep-or-empty question in the TUI batch flow). Kept content becomes the
  deploy-once default of that region.
- **Removes every `<Name type="custom">` region**, at any depth, and reports
  each removed region by name (CLI output, TUI summaries). Custom regions belong
  to the one workspace and do not travel into a generic source.
- **Strips every `<Name type="managed">` region to an empty tag pair**, apart
  from project regions nested in it. Managed content is regenerated at deploy
  time; a source whose managed region holds anything but nested project regions
  is rejected by the pipeline.
- **Carries over `<Name type="core">` tag structure and section body prose
  from the source as-is.**
- **Writes frontmatter per a defined field policy:**
  - `id` — assigned automatically as one greater than the largest numeric id
    across all agents of the catalog stack in effect.
  - `version` — taken from the source file's `version` field, or `"1.0.0"`
    when the field is absent (common in hand-authored harness-only agents).
  - `name` — taken from the source `name` field when present; otherwise derived
    from the output filename.
  - `role` — taken from the source `role` field.
  - Source-only keys `infrastructure`, `triggers` and `on_failure` are in the
    default drop set of every builtin harness and never appear in deployed files.
  - All other source fields not in the drop set are carried over verbatim (e.g.
    `description`, `recommended_tier`, `tools`, `required_skills`).
  - Deployment and transform stamps are **dropped**: `transform_version`,
    `injections_version` (a legacy stamp, distinct from the removed descriptor field of the same name), `bundle_version`, `protocol_version`,
    `tool_mappings_version`, `model`. These are per-deployment artifacts that
    have no place in a generic source. See "The `tool_mappings_version` stamp"
    in `docs/configuration.md` for what that particular field is (a hash of the
    harness descriptor's tool data plus the config `tool_destinations`) and
    where it comes from.

The source (harness-only) file is **never modified or deleted**.

### Target category

The target category is required and is never inferred from the source file.
The tool asks interactively when `--category` is absent. Available categories
are derived from the subdirectories present under the target layer's
`Subagents/` folder (`Catalog/Subagents/` for the default catalog), plus
a special `UtilityAgents` option that places the file under the layer's
`UtilityAgents/` folder.

### Target layer

With a catalog stack, promote writes into one layer. An agent whose key already
resolves in the stack goes to the layer that supplies it. A **new** agent in a
stack of two or more layers needs a target layer: `--target-catalog <catalog id>`
on the CLI (the command fails and writes nothing without it), or a choice the TUI
asks for; the default layer is a valid target. With one layer there is no choice.

Registration is automatic: writing a well-formed file into the chosen directory
IS the registration — the catalog discovers agents by scanning those directories.
No catalog file is edited.

### Collision policy

The CLI refuses an existing key in the target layer, whatever category is
chosen, unless `--overwrite` is given. With `--overwrite` the replaced agent
keeps its numeric id and exactly one agent with that key remains. There is no
silent overwrite and no automatic renaming. Tier, tier rationale and required
skills are left out of the generated file when empty.

### Deploying after promote

Promote writes the generic file only. Deploying that agent out to a harness
workspace is a separate, user-initiated step:

```sh
./mosaic-deploy update --harness <harness> --workspace /path/to/workspace
```

### CLI

```
mosaic-deploy promote --file <path> [--category <category>] [--target-catalog <catalog id>] [--empty-project-regions] [--overwrite] [--dry-run] [--output json]
```

| Flag | Description |
|------|-------------|
| `--file <path>` | Path to a single harness-only agent file to promote. Must be an existing regular file, not a directory. Required. |
| `--category <name>` | Destination category. When absent, the tool asks interactively. |
| `--target-catalog <catalog id>` | Catalog id of the stack layer that receives a new agent. Required when promoting a new agent non-interactively into a stack of two or more layers. |
| `--empty-project-regions` | Empty every project region in the generic. Without it the content of every project region is kept. The CLI never asks. |
| `--overwrite` | Replace an existing generic file at the destination path. |
| `--dry-run` | Validate and compute everything; write no file. |
| `--output json` | Emit the result as a single JSON document instead of human-readable text. Removed custom regions appear as `removedCustomRegions`. |

Exit codes: `0` on success (or dry-run validation pass), `1` on any service
error (source path does not exist, source path is a directory rather than a
regular file, ineligible source, refused collision, category not provided),
`3` on a missing `--file` flag or unparseable flag value.

### Interactive (TUI)

The TUI mode screen includes a **Promote** option. When promote is selected,
the path screen asks for the harness-only agent **file** path (not a
directory). It validates the entry inline before advancing: a path that does
not exist or that points to a directory is rejected with an inline error
message, and the user stays on the path screen until a valid regular file path
is entered. This validation happens before any service call is made. Once a
valid file path is confirmed, the category question is presented interactively.

**Batch promote (TUI only).** Promote also offers a batch flow: after the
harness, the folder holding the agents and the catalog stack, a multi-select
list shows the promotable agents, including those whose key already exists in
the stack (hand-written agents that are not promotable are not listed). Asked
once per batch: the target layer (stacks of two or more layers), whether to keep
or empty project region content (Keep pre-selected; asked only when a selected
agent has project content, and the summary states the answer), a single
generic tool name for each harness tool that does not map back (several harness
tools can be given the same name; a list is refused in place), and the recommended tier per distinct source model
(agents without a model are asked individually). Asked per agent: the category
(mandatory), the tier rationale and required skills (Ctrl+K skips for this
agent, Ctrl+X for the rest of the batch), and for an existing key replace or
skip (default skip; the question names the layer holding the existing agent).
Replacing keeps the numeric id and key, writes into the chosen layer under the
chosen category, removes the old file in that layer when the category differs
and leaves other layers untouched. Esc on any batch question aborts the batch;
agents already promoted stay promoted. A failing agent does not stop the batch,
and the summary lists every agent as promoted, skipped, failed or not
processed. Source files are never changed. The CLI keeps single-file promote.

Each promote calls the same `Service.Promote` method, so single-file and batch
results are built the same way.

---

## Config file reference

### tool-config.yaml

**Location:** `MosaicDeploy/config/tool-config.yaml` (at MOSAIC root)

Project-level configuration. Commit this file to your MOSAIC repository so
all team members share the same settings.

| Field | Type | Default | Description |
|-------|------|---------|-------------|
| `schema_version` | string | `"1"` | Config schema version. Do not change. |
| `utility_agent_allow_list` | list of strings | `[injections-helper]` | Keys of utility agents that may be selected during deployment. An empty list means no utility agents are offered. |
| `allow_external_modules` | bool | `false` | Whether external harness modules in `MosaicDeploy/harnesses/` may be used. Must be `true` for the external harness module tier to work. |
| `log_retention_runs` | int | `0` | Maximum history log entries to keep. `0` means keep all. |
| `tool_destinations` | map | `{}` | Generic-tool → harness-tool mappings, keyed by harness id. Declaring a tool here permanently answers the "custom tool" prompt for it. See [docs/configuration.md](docs/configuration.md#tool_destinations). |

**Example:**

```yaml
schema_version: "1"
utility_agent_allow_list:
  - code-reviewer
  - documentation-writer
allow_external_modules: false
log_retention_runs: 50
tool_destinations:
  claude-code:
    - generic: knowledge_base
      destinations:
        - to: main
          names:
            - "mcp__mosaic-kb__search"
```

> **Note on defaults:** when this file is absent entirely, only
> `injections-helper` is offered by default; the creator agents ship at MOSAIC
> root and remain available through the Deploy agents flow. Once the file
> exists, its values are
> authoritative — `utility_agent_allow_list: []` really does mean "none".

### user-config.yaml

**Location:** `MosaicDeploy/config/user-config.yaml` (at MOSAIC root)

Per-user configuration. Do NOT commit this file. The MOSAIC root `.gitignore`
already excludes the entire `MosaicDeploy/` tree.

| Field | Type | Default | Description |
|-------|------|---------|-------------|
| `schema_version` | string | `"1"` | Config schema version. Do not change. |
| `tier_models` | map | `{}` | Recorded tier-to-model mappings. Structure: `harness-id -> tier-name -> model-id`. Written automatically during deployment. |
| `custom_model_ids` | map | `{}` | Model IDs you typed by hand, per harness. Offered as selectable options (never pre-answers) in later runs. Append-only, deduplicated. |
| `tool_destinations` | map | `{}` | Personal generic-tool → harness-tool mappings. Same syntax as the `tool-config.yaml` key; takes precedence over it. See [docs/configuration.md](docs/configuration.md#tool_destinations). |

**Example (after a deployment run):**

```yaml
schema_version: "1"
tier_models:
  claude-code:
    HIGH: claude-opus-4-5
    LOW: claude-haiku-3-5
  opencode:
    HIGH: gpt-4o
    LOW: gpt-4o-mini
custom_model_ids:
  claude-code:
    - claude-sonnet-4-5-20250929
tool_destinations:
  claude-code:
    - generic: user_interaction
      destinations:
        - to: main
          names:
            - "mcp__user-feedback__ask_user_questions"
```

> **The tool rewrites this file** when it records a selection. All keys,
> comments and two-space indentation survive the save.

For the full key-by-key reference — including `tool_destinations` syntax,
precedence, validation rules, and worked examples — see
[docs/configuration.md](docs/configuration.md).

---

## Runtime layout

After `task install`, the MOSAIC root contains:

```
MOSAIC/
  mosaic-deploy[.exe]           # the installed binary
  MosaicDeploy/
    config/
      tool-config.yaml          # project-level config (utility allow-list, external opt-in, tool mappings)
      user-config.yaml          # per-user config (tier-to-model mappings, custom models, tool mappings)
    harnesses/                  # optional runtime harness modules (drop-in executables)
    logs/
      latest.log                # full log of the most recent run
      history.log               # all run summaries, newest first
    fallback/                   # fallback deployment location when workspace is unavailable
```

`MosaicDeploy/` is entirely git-ignored. The only tracked item is the source
tree under `Tools/Deployment/`, which includes the default config templates.

The `harnesses/` directory is where external harness modules are discovered
when `allow_external_modules: true`. Each module is a subdirectory containing
an executable; the module describes itself, and MOSAIC reads no other file in the folder. See [docs/harness-contributor-guide.md](docs/harness-contributor-guide.md).

---

## Harness modules

Six built-in harnesses are compiled into the binary:

| ID | Display name |
|----|--------------|
| `claude-code` | Claude Code |
| `opencode` | OpenCode |
| `ghcp-cli` | GHCP CLI / VS Code GHCP Copilot |
| `vscode-ghcp` | VS Code GHCP Local |
| `codex` | Codex (experimental) | Experimental: runs through `mosaic-run` only, no native orchestration, no MOSAIC log. Two departures from the Markdown norm: agent files are TOML (not Markdown), and skills are resolved from a shared `.agents/skills` root rather than a harness-local skills directory. |
| `opencode-v2` | OpenCode V2 (experimental) | Experimental: everything is supported, but the harness is not yet tested. Shares `.opencode/` with `opencode`, so a workspace holds one OpenCode target at a time; Transform moves between the two. Rules-shape permissions (deny by default) |
Use `ghcp-cli` for the terminal and for VS Code's default chat harness, and `vscode-ghcp` only for VS Code's Local harness. A workspace holds one GHCP target at a time. See [Choosing a GHCP target](../../docs/DeploymentGuide.md#choosing-a-ghcp-target).

To add a harness without writing Go code, create a `harness.yaml` descriptor in a
subfolder of `MosaicDeploy/harnesses/` and select it with `--harness <id>`. See
[docs/descriptor-schema.md](docs/descriptor-schema.md).

To build a fully custom harness, implement the external module protocol. See
[docs/harness-contributor-guide.md](docs/harness-contributor-guide.md) and
[docs/external-protocol.md](docs/external-protocol.md).

---

## Build from source

### Build and install (current platform)

```sh
cd Tools/Deployment
task install
```

### Cross-compile for all platforms

```sh
cd Tools/Deployment
task build:all
```

Outputs:
- `Tools/Deployment/dist/mosaic-deploy.exe` — Windows (amd64)
- `Tools/Deployment/dist/mosaic-deploy-linux-amd64` — Linux (amd64)

Both binaries are statically linked with no external runtime dependency
(`CGO_ENABLED=0`).

### Verify static linking

```sh
cd Tools/Deployment
task verify:static:windows
task verify:static:linux
```

### Run tests

```sh
cd Tools/Deployment
task test
```

### Run the end-to-end verification

The end-to-end verification (build → install → deploy → update → locally-modified-file) is the
release gate. Run it before publishing a new binary:

```sh
cd Tools/Deployment
task verify:e2e HARNESS=claude-code
```

---

## Import-boundary guard

The `tools/importcheck` program enforces the module's dependency direction at
build time. Run it with:

```sh
cd Tools/Deployment
task check:imports
```

Or as part of the full release-gate build:

```sh
task build-checked
```

**Rules checked:**

| Package | Rule |
|---------|------|
| `internal/domain` | May not import any package in this module |
| `internal/transform` | May not import `os`, `io/fs`, `net`, `time`, `math/rand`, `crypto/rand`, or any I/O package |
| `internal/app` | May not import `internal/tui` or `internal/cli` |
| any package | May not import `internal/harness/builtin/*` packages directly (use the registry) |

To verify that the check actually catches violations, introduce one deliberately
and confirm the tool fails:

```sh
# Example: add `import "os"` to internal/transform/transform.go
echo 'import _ "os"' >> internal/transform/transform.go
task check:imports   # should exit 1
git checkout internal/transform/transform.go  # restore
```

---

## Relationship to boundary_transformer.py and boundary_validator.py

`Tools/OldAgentsTransform/boundary_transformer.py` and
`Tools/OldAgentsTransform/boundary_validator.py` are separate tools that perform
a different, completed task: a one-shot structural retrofit of MOSAIC generic
source files to add `<Name type="core">` and `<Name type="project">` boundary tags. They
are not part of the deployment pipeline and are not invoked by `mosaic-deploy`.
See [Tools/OldAgentsTransform/README.md](../OldAgentsTransform/README.md).

`mosaic-deploy` reads generic source files that already have the correct
boundary structure and transforms them into harness-specific deployed files.
It introduces a third boundary kind, `<Name type="managed">`, for regions it
regenerates on every deploy (harness constraints, language patterns, the
communication protocol, and similar tool-managed content). These are distinct
from `<Name type="project">` regions, which belong to the user and are preserved
across updates.

For the generic source-file format reference (fields, boundary conventions,
version bump rules), see [Catalog/CatalogFilesFormat.md](../../Catalog/CatalogFilesFormat.md).

---

## Troubleshooting

### "not a MOSAIC repository"

The tool could not find the MOSAIC repository root (the directory containing
`Catalog/`). Run from inside the MOSAIC repository, or pass the root
explicitly:

```sh
./mosaic-deploy --mosaic-root /path/to/MOSAIC deploy ...
```

### "harness not found"

The harness ID you specified is not recognised. Check the available harnesses:

```sh
./mosaic-deploy deploy --help
```

For a custom descriptor under `MosaicDeploy/harnesses/`, pass its id:

```sh
./mosaic-deploy deploy --harness my-harness ...
```

### Catalog stack errors

A stack that cannot be built stops the run before anything is written (exit code 1). The message names the layer. Typical causes: no valid `catalog-identity.yaml` in a `--catalog-folder`, two layers with the same catalog id, a layer with only one orchestrator file, two resolved agents with the same numeric id, no layer supplying `CommunicationProtocol.md`, `DeployedSections.md` or a built-in harness's `HarnessInjections/<Harness>/`, or a persisted layer whose folder moved (pass new stack flags to replace it). See [docs/cli.md](docs/cli.md#catalog-stack-flags).

### "external harness modules require explicit opt-in"

External harness modules are disabled by default for security. To enable them,
set `allow_external_modules: true` in `MosaicDeploy/config/tool-config.yaml`,
or pass `--allow-external` on the command line.

### The binary has a dynamic dependency

If `task verify:static:linux` reports dynamic library references, CGO was
accidentally enabled. Rebuild with:

```sh
CGO_ENABLED=0 go build ./cmd/mosaic-deploy
```

Or use `task build:linux` which sets `CGO_ENABLED=0` explicitly.

### A config file is not being picked up

The tool looks for `MosaicDeploy/config/` under the MOSAIC root. If you moved
the binary, ensure the MOSAIC root is set correctly with `--mosaic-root`.

### Logs

Run logs are written to:

- `MosaicDeploy/logs/latest.log` — full log of the most recent run
- `MosaicDeploy/logs/history.log` — summary of all runs, newest first

The log directory is created on first run if it does not exist.

To write logs to a different directory for one invocation, pass `--log-dir`:

```sh
./mosaic-deploy --log-dir /path/to/my-logs deploy ...
```

Both flag forms are accepted:

```sh
./mosaic-deploy --log-dir /path/to/my-logs deploy ...
./mosaic-deploy --log-dir=/path/to/my-logs deploy ...
```

When `--log-dir` is supplied, the two sink files are written there and the
default `MosaicDeploy/logs` location is not created or written to. The
supplied directory is created on demand. Write failures accumulate as
degradation rather than stopping the run, consistent with the default location.
Omitting `--log-dir` preserves the existing behaviour exactly.

### TODO file

After deploy or update, a `MOSAIC-DEPLOYMENT-TODO-<timestamp>.md` file is written
to the workspace root.
It lists every item that needs manual attention: model selections that were
skipped, unmapped tools, injection sections that need project-specific content,
hook registration steps, and skipped files (one entry per file, with its skip
reason). Work through the checklist before using the workspace. Deploy and update
also print warnings on the console: orchestrator content with no region to go into,
a region a role may not carry, and kept custom workflows. A `--dry-run` prints the
same warnings as the real run.
