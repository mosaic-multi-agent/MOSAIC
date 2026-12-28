# Harness System

> Part of: mosaic-deploy
> Responsibility: Abstracts over every way a harness implementation can be supplied to the tool, and supplies the shared algorithms that keep all provision tiers behaviourally identical.

## Overview

A "harness" (Claude Code, Codex, GHCP CLI / VS Code GHCP Copilot, OpenCode, OpenCode V2, VS Code GHCP Local, or a
third-party harness someone else authors) is anything that can implement the
single `domain.HarnessModule` port: map generic tools to harness-specific
ones, shape frontmatter, resolve deployment paths, supply injection content,
and plan hook deployment. This area exists so that `transform`, `plan`, and
`deploy` never need to know *how* a harness is provided — only that they hold
a `domain.HarnessModule`.

Three tiers can provide a `HarnessModule`:

1. **Built-in** — Go code compiled into the binary, one sub-package per
   harness, each using its descriptor from `Tools/Common/harness/builtindesc`
   and registering itself via `init()`.
2. **Descriptor-only** — a `harness.yaml` dropped on disk under
   `<MosaicRoot>/MosaicDeploy/harnesses/<folder>/` with no code at all. Every
   method is driven purely by shared, descriptor-interpreting algorithms.
3. **External** — a folder there that holds an executable
   (`harness-exec`; `harness-exec.exe` or `harness-exec.bat` on Windows).
   The executable speaks a JSON-over-stdio protocol (version 3.0) and supplies
   everything harness-specific; nothing else in the folder is read.

A fourth package, `contracttest`, is not a provision tier — it is the shared
assertion suite every tier's own test package drives its module through, so
no tier hand-writes its own copy of "does this obey the `HarnessModule`
contract" checks.

## Components / Subdomains

| Component | Purpose |
|-----------|---------|
| **descriptor** | Owns the YAML wire format for `harness.yaml` (`Load`/`Parse`/`Validate`), parses the JSON description of an external handshake (`ParseHandshake`, which refuses the parts a method answers), maps both onto the tag-free `domain.HarnessDescriptor`, and exports the shared algorithms of the built-in and descriptor-only tiers: `MapTools`, `ApplyFrontmatterSpec`, `ResolveTargetPath`. |
| **registry** | `Discover` walks built-in factories plus on-disk harness folders, applies tier precedence, and returns a `Registry` whose `List`/`Resolve` are the only way any other package obtains a `HarnessModule`. Also holds `runtimeModule`, the descriptor-driven implementation used for the descriptor-only tier. External-tier harnesses are constructed via `external.New` instead. |
| **builtin** | Parent namespace for six harness sub-packages (`claudecode`, `codex`, `ghcpcli`, `opencode`, `opencodev2`, `vscodeghcp`). Each takes its descriptor YAML from `Tools/Common/harness/builtindesc` (the single source also read by Runner and AgentTest) and adds the minimal module code needed for behaviour the descriptor schema cannot express. |
| **external** | Client side of the protocol: `external.New` starts the module, performs the handshake and sends each request as one JSON line. Returns a `domain.ExternalHarnessModule`, which adds `LoadHarnessText` and `RunFailure`. Defines the failure kinds (`RequestError`) and enforces the declared folders. |
| **contracttest** | `contracttest.Run(t, module, fixtures)` drives universal invariants unconditionally, plus optional per-method sub-suites (`ToolCases`, `FrontmatterCases`, `InjectionCases`, `TargetPathCases`, `HookPlanCases`) when fixtures are supplied. |

## Key Flows

### Descriptor loading and validation
`descriptor.Load`/`Parse` unmarshals YAML into an unexported `wireDescriptor`
(the only type with `yaml` struct tags), rejects unknown fields, checks
`schema_version` against `SupportedSchemaVersions` (currently only `"1"`) as
a distinct error from a missing version, maps the wire struct onto
`domain.HarnessDescriptor`, then runs `Validate` for semantic checks (required
fields present, no duplicate `tools.mappings[].generic` entries). Multiple
validation problems collapse into one returned error whose message notes how
many more exist, so descriptor authors see one File:Line:Field per fix cycle
but know there is more to do.

### Tool mapping (`MapTools`)
The single implementation of "map an agent's generic tool list to
harness-specific names" for the built-in and descriptor-only tiers (external modules map in their own process). Per generic tool, in priority order:
explicitly skipped by the user → user-supplied custom name (the bare server
name, written in the harness's whole-server form from `Tools.MCP` by `mcpname.Format`) → an
entry in `descriptor.Tools.Mappings` (present even with an empty `HarnessTools`, meaning
"explicitly unsupported") → unmapped.
`Tools.MCP` (`domain.MCPNameForms`: `ServerForm`, `ToolForm`, `ExtraServerReadForms`,
`NormalizeServerName`) replaces the retired `custom_tool_template`, which the loader rejects
with a message naming the new keys (`descriptor/mcp_forms.go`). `harness/mcpname` parses a name
into server and optional tool (several readings for an ambiguous single-tool name) and formats it
again; transform uses it to convert MCP names between harnesses. A descriptor with
`report_unknown_tool_names` (both GHCP harnesses) has unknown tool names reported as gaps.
Output rendering then branches on `ToolSpec.Shape`:
- **List shape** (`buildListToolFields`) — by-convention tools are always
  included; mapped/custom tools are deduplicated and sorted by descriptor
  `Universe` order; tools with a non-empty `Field` on their mapping are
  diverted into their own separate frontmatter key instead of the main list
  (e.g. an MCP-server-style secondary field).
- **Permission shape** (`buildPermissionToolFields`) — every tool in the
  descriptor's `Universe` appears exactly once as a key/value pair
  (`allow` when resolved or by-convention, otherwise the descriptor's
  declared `Unused` disposition), always in `Universe` order.

A separate placeholder path (`req.Placeholder` non-empty, `req.Generic`
empty) expands `PlaceholderExpansion` (or the full `Universe` if that list is
empty) into a flow-style list — this is how orchestrator/utility agents that
declare the `{tool-permissions}` placeholder get a full tool set without a
harness needing bespoke placeholder code.

### Frontmatter shaping (`ApplyFrontmatterSpec`)
Translates a descriptor's static `frontmatter.add` / `frontmatter.drop` /
`frontmatter.key_order` declarations directly into a `domain.FrontmatterPlan`
(`Set`, `Remove`, `KeyOrder`). The module never edits a document itself —
`transform` applies the plan via `docformat`. This keeps the port
implementable across a process boundary (the external tier ships the same
plan shape over JSON).

### Harness discovery and precedence (`registry.Discover`)
1. Constructs every built-in from its registered factory.
2. Reads every immediate subdirectory of
   `<MosaicRoot>/MosaicDeploy/harnesses/`. A folder with a recognised
   executable is an external module; otherwise a folder with a `harness.yaml`
   is a descriptor-only harness; other folders are skipped.
3. A descriptor-only harness overrides a built-in with the same id, so a
   shipped harness can be patched without a rebuild.
4. With `Options.AllowExternal`, each module is started and listed under the id
   of its handshake. An external module never overrides anything: one whose id
   a built-in or descriptor-only harness uses (usable or not) is refused, as are
   all modules that report the same id. A refused module is closed.
5. A module that is not allowed (never started), fails to start or is refused
   is listed with an empty `ID`, its folder name as display name, `Usable:
   false` and the reason. No lookup by id can reach it. A module failure never
   makes `Discover` fail.
6. A descriptor that fails to load is listed with `Usable: false` and a reason.
7. `List` returns the entries with an id, sorted by id, then the unavailable
   modules by folder name. `Resolve` of an unknown id returns
   `*HarnessNotFoundError`, which names every unavailable module and its reason.
8. `Rebuild` carries external entries over without starting or closing a
   module, except that a carried module is closed and refused when a harness of
   another tier now has its id.

The `ToolMappings` and `ModelCatalog` hooks do not apply to external modules,
so `tool_destinations` has no effect on them. The app warns once per run when
an entry names one (`app/ignored_tool_destinations.go`), and the
`tool_mappings_version` stamp of an external harness covers no entries.

### Injection content source and the external-harness boundary
A built-in module does not own a fixed MOSAIC-root path for its injection files. `registry.BuiltinOptions.ContentDir` is a per-harness resolver (`func(harnessDirName string) (string, error)`); each built-in asks it once, with its own `catalogpaths.HarnessDirName*` value, and reads injections only from the directory it returns. `Options.BuiltinContentDir` supplies the resolver to every built-in factory; when nil, `Discover` uses `MosaicRootContentDirs(mosaicRoot)` (`<mosaicRoot>/Catalog/HarnessInjections/<dir>`), which keeps existing callers and tests unchanged. `cmd/mosaic-deploy` passes a resolver backed by `stack.Catalog.HarnessInjections()` (`registry.StackContentDirs`, `DiscoverForStack`), so the injections of a built-in come, per harness directory and as one unit with no per-file fallback, from the highest catalog layer that has `HarnessInjections/<dir>`. When the active stack changes (the TUI stack screen), `RebuildForStack` re-runs only the built-in factories against the new stack's result and carries every other entry over unchanged. A built-in whose directory no layer supplies stays listed with `Usable: false`; `Resolve` returns an error wrapping `*injections.NotSuppliedError`.

**Boundary.** Only the built-in tier resolves its injections through the stack. Descriptor-only harnesses load their injections next to their descriptors, whatever stack is in effect. External modules return theirs from the `injections` request; where they come from is the module's business. `StackService.CheckHarnessInjections` returns nil for a usable harness of either kind. `cmd/harness-opencode-module` reads the two injection files from the folder of its own executable.

### External module protocol (client side)
`external.New(execPath, opts)` starts the module and sends `handshake`. The
description in the answer is the module's only descriptor. The methods are
`handshake`, `injections`, `tools`, `frontmatter`, `target_path` and
`hook_plan`; `docs/external-protocol.md` is the specification. Deploy adds no
environment variable for the module.

**Harness text.** Flows that write harness regions call `LoadHarnessText`
before planning (`app/harness_text_run.go`): one `injections` request per run
supplies both regions and their versions, which then appear on `Descriptor()`.
A run ends at `Close()`; the next request starts the module again.

**Failures.** A failed request is a `*RequestError` naming the method. The
module keeps the first failure of its run (`RunFailure`), and
`domain.ModuleRunFailure` returns it (always nil for other tiers). The app asks
it before a question, the plan review and execution (`app/module_failure.go`),
the planner returns it instead of a plan, and `deploy` obtains all content
before its first change (`ExecRequest.ModuleFailure`, `deploy/module_content.go`).
A failed run writes nothing. A death, timeout, protocol mismatch or unreadable
response also ends the process until `Close()`.

Two answers are not failures: a region left out of `injections`, and
`unsupported_artifact` from `target_path`. Unsupported artifacts (also an
unsupported hook plan) are taken out of the run before anything is asked about
them (`plan.SupportedArtifacts`) and listed in `Plan.UnsupportedArtifacts`.

**Declared folders.** Every `target_path` answer and every hook file
(`target_dir` plus `target_name`) must lie below the folder the description
declares for that kind (`external/declared_folder.go`); anything else is a run
failure, because a later update looks nowhere else. Registration targets are
not checked.

### Built-in module exceptions
All six built-in harnesses are thin wrappers around the same shared
algorithms; each documents (in its package doc comment) the small number of
things its descriptor genuinely cannot express and that require Go code:

| Harness | Descriptor-inexpressible behaviour |
|---------|-------------------------------------|
| **claudecode** | Tools rendered as a comma-separated scalar (not a YAML list); skill path key-subdirectory composition; version stamps applied later by transform, not by the module. |
| **ghcpcli** | Tools rendered as a flow-style, single-quoted YAML sequence (descriptor `FieldValue` has no combined flow+per-item-quote option); same skill-subdirectory and version-stamp notes; agents are named `X.agent.md` (descriptor extension), hooks use the `ghcp-cli` variant in `.github/hooks`. |
| **codex** | Agent files are TOML, not Markdown — the descriptor declares `agent_format_id: codex-toml` and all encode/decode goes through the Codex TOML translator. No `tools` key is emitted; tool grants are expressed via `sandbox_mode = "read-only"` (always emitted). Skills are resolved from a shared `.agents/skills` root rather than a harness-local directory. Deploy-path normalisations (name forcing, description fallback, sandbox_mode fallback, foreign-key drop) are applied by the translator's `Encode` method. Hooks are unsupported. |
| **opencode** | Tools replaced by a full permission mapping; `mode: subagent` vs `mode: primary` depends on whether the agent is the orchestrator (inspects `AgentKey`, which a static descriptor `Add` field cannot do); distinct key order; hooks deployed as plugins with no registration steps. Explicitly designed with no in-process-only assumptions so the identical logic can run as the external reference module (`cmd/harness-opencode-module`). |
| **opencodev2** (experimental) | Shares the `.opencode/` paths with `opencode`, so the one-target rule (`opencode_targets.go`, manifest harness decides, never paths) and the OpenCode pair transform (`transform_plan_opencode_pair.go`) live in the app layer. Tools use the `rules` shape (ordered permission rules, deny by default; `write`, `edit` and `patch` share the `edit` action) rendered by the shared descriptor mapper; `mode` comes from the descriptor `value_by_role`. The module never writes `opencode.json` or any config file; hooks deploy the `opencode-v2` bundle variant as plugins, and a bundle without that variant yields a supported plan with no files. |
| **vscodeghcp** | Same flow-style/single-quote tool rendering and skill-subdirectory notes as ghcpcli; agents are named `X.agent.md` like ghcpcli; hooks use the `vscode-ghcp` variant in `.github/hooks`; the "enable chat hooks" registration step is always `Performable: false` because it requires a user-level VS Code setting the tool cannot write, so it always surfaces as a TODO item. |

### Contract testing
Every built-in, the descriptor-only adapter, and the external adapter are
driven through `contracttest.Run` in their own `_test.go` files with
harness-specific `Fixtures`. Universal invariants (checked unconditionally,
no fixtures required) include: non-empty and stable `Ref().ID`; same
`Descriptor()` pointer across calls; one `ToolResolution` per requested
generic tool in request order; `FrontmatterPlan.KeyOrder` and `.Remove` never
overlap; `TargetPath` for an unknown artifact kind always returns
`domain.ErrArtifactUnsupported` and never a non-empty path with a nil error;
`Injection` returns `ok=false` for any name outside
`docformat.CanonicalInjections`; an unsupported `HookPlan` always carries a
non-empty `Reason` and no `Files`; every method is deterministic across two
identical calls; `Close()` is nil-returning and idempotent. This is what lets
built-in, descriptor-only, and external implementations honour one
`HarnessModule` contract without every tier re-testing it independently.
`app` and `plan` still treat a `domain.ExternalHarnessModule` differently for
what only another process can cause.

## Relationships

| Talks To | For |
|----------|-----|
| **domain** | The only port interfaces (`HarnessModule`, tool/frontmatter/path/hook request-response shapes) and the tag-free `HarnessDescriptor`/`FieldValue` vocabulary this whole area is built around. |
| **docformat** | `contracttest` imports `docformat.CanonicalInjections` to assert unknown injection names are correctly rejected by every tier. |
| **catalog** | Resolves hook variant reuse (a variant that declares it reuses another variant's files) before calling a module's `HookPlan`, so modules never implement reuse logic themselves. |
| **transform / plan / deploy** | Obtain a `HarnessModule` exclusively through `registry.Resolve`; never construct or import a `builtin/*` package directly. |
| **cmd/mosaic-deploy** | The only place `registry.Discover` is called in production, wiring `AllowExternal` from the CLI flag or `tool-config.yaml` and the stack-backed injection resolver for the built-ins. |
| **catalog/stack/injections** | Resolves per harness directory which catalog layer supplies injections; the registry consumes its result only through the content-directory resolver and never imports `stack`. |
| **cmd/harness-opencode-module** | The reference module, id `opencode-external`: answers the protocol with the built-in OpenCode module's behaviour. |

## Key Concepts

| Concept | Meaning |
|---------|---------|
| **ProvisionTier** | `builtin` \| `descriptor` \| `external` — how a `HarnessModule` was constructed; carried on `HarnessRef`. |
| **HarnessDescriptor vs wire type** | The domain type carries no YAML struct tags (so `domain` stays decoupled from the YAML library); an unexported `wireDescriptor` in `descriptor` owns all tags and is mapped across. |
| **ToolShape** | `list` (flat/diverted tool list) vs `permission` (full allow/deny map over the declared `Universe`) — determines which tool-field builder runs. |
| **FieldValue** | The shared scalar/list/mapping value representation used for every rendered frontmatter field; it is also the exact shape mirrored by the external protocol's wire types, so a harness's rendering logic is representable identically in-process or over JSON. |
| **InjectionClass** | `harness` (filled from the descriptor on every transform) / `project` (always empty on create, preserved on update) / `workflow` (assembled from selections) — `Injection(name)` only ever answers for the `harness` class. |
| **Diversion field** | A tool mapping whose `Field` is non-empty routes its harness tool names to a separate frontmatter key instead of the main tools list (e.g. splitting MCP tools from native tools). |

## Boundaries

- **Owns:** the `HarnessModule` abstraction itself; descriptor parsing/validation; the shared descriptor-driven algorithms; tier discovery and identity; the external protocol's client side, its failures and the declared folder rule; contract verification shared across tiers.
- **Does not own:** choosing which catalog layer supplies a built-in's injections (the stack, via the content-directory resolver); injection loading for descriptor-only harnesses stays next to their descriptors, and external modules supply their own. Also not owned: applying a `FrontmatterPlan` to an actual document (that's `transform` + `docformat`); reading MOSAIC source files or resolving hook-variant reuse (that's `catalog`); writing any file to disk (that's `deploy`); deciding which harness the user picks or presenting the selection UI (that's `app`/frontends).

## Invariants & Conventions

- No package outside `harness/registry` may import `internal/harness/builtin/*` directly — built-in harnesses must be reached through the registry (module-level import-boundary rule, enforced by `tools/importcheck`).
- `domain.HarnessDescriptor` carries no struct tags (CD-1) — only the wire type in `descriptor` does.
- Tool-mapping and frontmatter-shaping logic exists exactly once (CD-2), in `harness/descriptor`; the built-in and descriptor-only tiers delegate rather than reimplementing.
- `HarnessModule` implementations must be deterministic and free of hidden state — enforced by `contracttest`'s determinism checks on `Tools`, `Frontmatter`, and `Injection`.
- External harnesses require explicit opt-in (`allow_external_modules: true` in `tool-config.yaml`, or `--allow-external` on the CLI); without it no module is started.
- An id belongs to one harness; an external module needs an id of its own.
- A descriptor's `schema_version` must be one of `descriptor.SupportedSchemaVersions` (currently `{"1"}`); an unsupported (but present) version is a distinct, sentinel-matched error (`ErrUnsupportedSchemaVersion`) from a missing one.
