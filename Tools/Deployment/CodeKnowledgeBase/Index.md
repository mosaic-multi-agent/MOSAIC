# mosaic-deploy

> Purpose: Transforms generic MOSAIC agent/skill/workflow/hook sources into harness-specific files and installs (or updates) them into a target AI harness workspace, without ever modifying MOSAIC sources.

## Overview

`mosaic-deploy` is a Go CLI/TUI tool rooted at `Tools/Deployment`. It has two
top-level operations exposed identically through both frontends:

- **Deploy** — build a brand-new harness workspace: select a harness, a
  workspace path, workflows, utility agents, and tier-to-model mappings, then
  write every resolved file in one pass after a plan-review step.
- **Update** — bring an existing (manifest-tracked) workspace up to date with
  the latest generic sources, detecting edits of Deploy-owned content and applying a
  chosen conflict-resolution strategy (`skip` / `overwrite` / `backup`).

Both flows are pure data pipelines up until the final write step: read source
→ compute a plan → transform bytes → execute writes → record a manifest → emit
a TODO checklist for anything that needed a human decision.

## Areas / Domains

| Area | Responsibility | Key Relationships |
|------|---------------|-------------------|
| **Domain & Contracts** | Shared vocabulary (all cross-package types) and the two port interfaces (`HarnessModule`, `Interaction`) every other package programs against. Imports nothing else in the module. | Everything depends on it; it depends on nothing internal. |
| **Source Reading** (catalog, catalog/stack, catalog/identity, docformat) | `catalog` loads one catalog root and exposes agents/skills/hooks/workflows as typed values. `catalog/stack` composes an ordered stack of such roots (highest layer first, each with a `catalog-identity.yaml` read by `catalog/identity`) into one resolved catalog, resolving the protocol, bundle and built-in harness injections from the layer that supplies them. These are the only packages that open catalog source files for reading; there is no fixed MOSAIC-root source and no default skills/hooks merge for custom catalogs. `docformat` is the single authority on the MOSAIC document format (YAML frontmatter + markdown body with `<Name type="core">` / `<Name type="project">` boundary tags), parsing and serialising with byte-exact fidelity. | catalog is consumed by plan; docformat is consumed by transform and catalog. |
| **Harness System** (descriptor, registry, builtin, external, contracttest) | Provides harness implementations in three tiers (compiled-in built-in, descriptor-only YAML, external subprocess module) and the registry that discovers them. A descriptor-only harness overrides a built-in with the same id; an external module needs an id of its own. An external module supplies everything harness-specific over protocol 3.0, and a failed request fails the run. | registry is consumed by main/app; the built-in and descriptor-only tiers share descriptor's MapTools/ApplyFrontmatterSpec algorithms. |
| **Agent Format** (agentformat, agentformat/formatid, agentformat/codextoml, agentformat/all) | The per-format translator layer: each harness stores agents in its own on-disk format (Markdown, Codex TOML) and the rest of the tool works on one canonical form. Holds the `Translator` contract, the format registry, the carriage container and `Traits`. The decode funnel in `app` is the only reader of deployed agents. Also documents the owned-content and hand-edit model and how to add a format. See [Agent Format](./AgentFormat/Index.md). | Resolved from the descriptor's `agent_format_id`; used by app (funnel) and transform (via `Request.DeployedRaw` and `Op`); `deploy` never imports it. |
| **Transformation & Planning** (transform, plan) | `transform` is a pure function (bytes in, bytes out — no I/O, no clock, no randomness) that applies one harness's transformation to one generic source file via docformat, producing an audit Report. `plan` computes a full `domain.Plan` of every action a run would take (reading catalog + manifest snapshot, comparing staleness) without performing any writes. | plan calls into harness modules (via registry) and reads catalog + manifest; transform is invoked during planning/execution to determine per-file output. |
| **Execution & Persistence** (deploy, manifest, config, logging, todo) | `deploy` executes a `domain.Plan`: writes files, manages backups for locally-modified files, performs hook registration, writes the manifest, and records every action as a `domain.ActionRecord` even on partial failure. `manifest` reads/writes `<workspace>/.mosaic/manifest.yaml`, distinguishing absent/empty/corrupt/future-schema states. `config` loads/saves `tool-config.yaml` (project-scoped) and `user-config.yaml` (user-scoped, tier-to-model mappings). `logging` writes `latest.log`/`history.log`, degrading rather than failing on write errors. `todo` collects manual-attention items into `MOSAIC-DEPLOYMENT-TODO.md` and the on-screen summary from one shared source. | deploy is the sole writer of workspace files and the manifest; all five packages are wired together in cmd/mosaic-deploy and consumed by app. |
| **Use-Case Layer** (app) | Owns flow sequencing for DeployNew and Update, decides when to consult the user via the Interaction port, latches `SkippedAll` per question, persists tier-to-model mappings, and assembles the `domain.RunSummary` returned to both frontends. All flows get a rewritten item's deployed bytes from one rule (`deployed_bytes.go`), so re-runs of `deploy` and `agents` keep regions, tools and models like `update`. `update` and `workflows` keep deployed custom workflows the catalog stack does not supply, with a per-workflow warning (see Frontends and Deployment Pipeline). Imports every core package but never tui/cli — frontends depend on app, not the reverse. | Central orchestrator called by both cli and tui; calls plan, deploy, catalog, registry, config, manifest, logging, todo. |
| **Frontends** (cli, tui, cmd/mosaic-deploy) | `cli` is the non-interactive frontend: parses args, builds a pre-answered `Interaction` that never blocks (unresolved questions become TODO items), supports `--output json`. `tui` is the interactive terminal frontend built on Bubble Tea; owns the terminal, presents question-shaped prompts via Interaction, renders plan-review and summary screens, and contains no flow logic of its own. `cmd/mosaic-deploy` is the single entry point: constructs every dependency once, decides CLI vs. TUI (subcommand present, or isatty on both stdin/stdout), and dispatches. | Both frontends depend only on app.Service; main.go is the only place infrastructure is constructed. |
| **Tooling** (tools/importcheck, cmd/harness-opencode-module) | `importcheck` is a build-time guard enforcing the module's import-direction rules (domain imports nothing internal; transform bans I/O packages; app must not import tui/cli; builtin harnesses must be reached only via the registry). `cmd/harness-opencode-module` is a reference external harness module — a standalone binary implementing the JSON-over-stdio protocol from `internal/harness/external`, built from the same source as the built-in OpenCode harness. | importcheck runs via `task check:imports`/`task build-checked`; the opencode module binary is an example external-tier implementation. |

## System-Wide Patterns

- **Ports and adapters:** `domain.HarnessModule` and `domain.Interaction` are the only two port interfaces in the system. Every harness (builtin/descriptor-only/external) implements the former; every frontend (cli/tui) implements the latter. New harnesses or frontends plug in without changing app, plan, or deploy.
- **Plan before write:** No file is written until a `domain.Plan` has been computed and (in interactive/TUI use) shown for review. `--dry-run` on the CLI writes nothing: the dry-run executor builds the content of exactly the items the real run would write (so region warnings match the real run) and the CLI prints the same console warnings as the real run.
- **Pure computation vs. effects:** `transform` and `plan` are read-only/pure; `deploy` is the only package that performs writes. This separation is enforced at build time by the import-boundary guard (`tools/importcheck`), not just by convention.
- **Never fail silently, never abort on degraded auxiliary systems:** logging failures accumulate in `Degraded()` rather than aborting a deployment; catalog reports index/disk mismatches as structured issues rather than aborting on the first one; deploy records `ActionRecord`s even through partial failure so the manifest reflects real on-disk state.
- **One implementation per cross-cutting algorithm:** tool-mapping and frontmatter-field algorithms live once in `harness/descriptor` and are delegated to by the built-in and descriptor-only tiers. External modules do their own mapping.
- **Catalog sources are read-only inputs:** the `catalog` family (`catalog`, `catalog/stack`, `catalog/identity`) is the only code that opens catalog files for reading; the tool never writes back into a catalog (except `promote`, which writes a new generic agent into the chosen layer), only into the target workspace.
- **Catalog stack:** every run uses an ordered stack of catalogs (default: the MOSAIC default catalog alone). Stack input (CLI flags, TUI stack screen) replaces, never merges with, the stack persisted in the workspace manifest. The built-in harnesses take their injections from the stack; descriptor-only harnesses keep loading theirs next to their descriptors, and external modules supply their own.

## Key Invariants

- `internal/domain` may not import any other package in this module (acyclic dependency root).
- `internal/transform` may not import `os`, `io/fs`, `net`, `time`, `math/rand`, `crypto/rand`, or any I/O package — it must remain a pure function.
- `internal/app` may not import `internal/tui` or `internal/cli` — frontends depend on the use-case layer, never the reverse.
- No package may import `internal/harness/builtin/*` directly; built-in harnesses must be reached through the registry.
- External harness modules require explicit opt-in (`allow_external_modules: true` or `--allow-external`); without it no module is started.
- The deployment executor resolves the deployment root location exactly once, before any content write.
- Manifest content hashes use the canonical `sha256:<lowercase-hex>` form with no byte normalisation — a line-ending-only change is a detectable modification.
- The manifest (schema 2) holds several harnesses: every entry names its harness, each harness has its own section, and there is no top-level `harness_id`. It is reconciled with the disk before every action, and the entries dropped on the way are reported in the plan and the preview. A schema-1 manifest is upgraded in memory on load; older builds refuse schema 2.
- Hook bundles are recorded file by file. Edits of Deploy-owned content (agent body outside project and custom regions, computed from the decoded form; whole skill and hook files) are detected by comparing owned-content records and become an update with a backup; entries written before the records existed get no check until their next write. A file no record vouches for is a conflict (see [Agent Format](./AgentFormat/Index.md)).
- `internal/deploy` imports no `internal/agentformat` package; agent formats are reached only through the app layer's decode funnel. The boundary guards run in `go test ./...`.
- Every write flow (deploy, deploy agents, deploy hooks, update, workflow update) decides conflict items through one shared step (`app/conflict_decision.go`; precedence: pre-set, `--conflict`, apply-to-all, question). Every skipped file carries a reason naming the file problem and what decided the skip, and gets exactly one "Skipped files" TODO entry.
- An agent id claimed by two or more corroborated deployed files is data, not an error: that agent alone becomes a skip pre-decided by Deploy (its files are never written, renamed, removed or backed up), and the run ends `completed-with-skips` (exit code 2) with no failure report.
- A workspace holds one GHCP target at a time, decided from the harness of its manifest entries, never from file names or a top-level harness id.
- MCP tool names are read and written through the whole-server and single-tool forms a descriptor declares under `tools.mcp` (`harness/mcpname`); there is no custom tool template.

## Known Complexity

Areas flagged for deeper-tier documentation (see KBProgress.md):
- **[Harness System](./HarnessSystem/Index.md)** — three provision tiers with identity rules, a shared contract-test suite, and a JSON-over-stdio subprocess protocol for external modules.
- **[Deployment Pipeline](./DeploymentPipeline/Index.md)** — the catalog → plan → transform → deploy → manifest sequence, including staleness comparison, conflict resolution, and the byte-exact docformat parsing model.
- **[Agent Format](./AgentFormat/Index.md)** — the translator contract, the read funnel and its inventory guard, the prior-bytes channel, the boundary rules, the owned-content and hand-edit model, and the checklist for adding a format.
- **[Use-Case & Frontend Layer](./Frontends/Index.md)** — app's flow sequencing (DeployNew/Update), the Interaction port's four question shapes, and how cli/tui each implement it differently.
