---
run_id: 20260809T123015Z-79fd
created_by: knowledge-base-generator#3
human_approved: false
---

# Harness Adapter Framework

> Responsibility: Isolate every piece of harness-specific knowledge behind one port (`domain.HarnessAdapter`), so the rest of the module can provision a sandbox, translate an intercepted call, and spawn a subject without ever naming which agent harness it is running under.

## Overview

The tool intercepts a real collaborator dispatch and answers it with a scripted stub reply. How hooks and plugins are registered, how a reply is handed to the orchestrator, how a dispatch is identified and which configuration scopes compete with the tool's own all differ per harness. This area is where that variability lives.

Three implementations exist: `claudecode` (Claude Code CLI), `opencodev2` (the experimental OpenCode V2 harness; OpenCode V1 is not supported) and `fake` (scripted, no LLM). All must pass the same conformance suite, unchanged.

Every adapter supplies four abilities: supply the exact reply, link it to its dispatch, choose the moment of release, and detect an inactive plugin.

The port is narrow. Process control (starting the subject) is a separate port, `SubjectLauncher`.

## Components / Subdomains

| Component | Purpose |
|-----------|---------|
| **`domain.HarnessAdapter` port** | Identity, capability declaration, configuration-scope enumeration and inspection, provisioning and deprovisioning, spawn-plan construction, environment check, call/outcome translation and plugin status. `StandInModelSource` and `HarnessVersionReporter` are optional. |
| **Conformance suite (`contract`)** | The executable specification of the port. A `Config` supplies an adapter constructor and the harness-native seams (building native pre, release and dispatch-failed payloads, observing replies, arranging the plugin's condition). It checks reply supply, reply linking, release control and plugin detection among the other obligations. |
| **`claudecode` adapter** | Hook registration and composition (`registration.go`, `bridge.go`), payload translation (`native.go`, `translate.go`, `direct.go`), the generated plugin (`mod.go`, `modfiles/register.ts`), plugin proof (`plugin.go`), allowed tools (`allowed_tools.go`), scopes (`scopes.go`), spawning (`spawn.go`), output decoding (`decode.go`), interpreter resolution and project layout. |
| **`opencodev2` adapter** | Writes the interceptor plugin `mosaic-interceptor.ts` into the sandbox's plugins directory and spawns the `opencode` CLI through `mosaic-common/harness`. Scope inspection, provisioning and the stand-in model protection live in the same package. |
| **`fake` adapter** | Scripted adapter; `Options.Plugin` makes its plugin active, missing or broken. It also stands in for the subject process through a `SpawnPlan` whose `Stdin` carries an encoded script. |

## Key Flows

### Provisioning a sandbox

Agent definitions are written into the sandbox by the `domain.AgentDeployer` port (`internal/agentdeploy`, `mosaic-deploy deploy` or `render`) during `runner.setup`, **before** `Provision`. `Provision` writes everything else under the sandbox and returns a ledger that `Deprovision` removes exactly and idempotently. It refuses (`ErrMultipleRewriters`) when the composed configuration would contain more than one entry that rewrites the intercepted call, and returns the partial ledger on any failure.

For `claudecode` it composes a `PreToolUse` hook and a `PostToolUseFailure` hook for the dispatch tool with any logger-bundle fragments, writes the plugin below the control directory, and seeds credentials into the relocated config home.

### Delivering a reply

- **`claudecode`:** the pre hook answers neutrally (accept) or denies. The plugin, loaded with `--plugin-dir`, links a subagent to its dispatch through the agent ID and `tool_use_id`, answers its model requests with the released reply, and never lets a subagent's request reach the model; its own failures give the neutral refusal text and a fault file.
- **`opencodev2`:** the plugin replaces what the `subagent` tool executes, makes the native agent checks, returns "working in the background" at once, holds the parent session while replies are outstanding and delivers each released reply as a `<background-result>` message. Its failures leave files in `harness-faults/` of the control directory. A program run by `execute` that refers to sessions is refused.

### Plugin proof

Each plugin writes a marker file naming the run. `PluginStatus` reads it: `pending` without proof, `active`, or (OpenCode V2) `inactive` when the plugin could not attach. A short file conflict is no fault: plugins retry the write and `PluginStatus` rereads a marker it cannot open or parse. `opencodev2` also sets `PluginProofAtFirstOutput` on its spawn plan, and gives every other subagent-capable agent the unserved model `unavailable/unavailable`. A dispatch with its own `model` or a session started through `execute` escapes that model and is covered only by the start check.

### Spawn planning and permissions

`SpawnPlan` is pure description. `claudecode` launches with `--model`, `--plugin-dir` and `dontAsk` permission mode, allowing the tools the deployed definition grants (all built-in tools and configured MCP servers when the definition has no `tools` field).

### Configuration-scope inspection

`ConfigScopes` lists every scope the harness merges; `InspectScopes` reports per non-sandbox scope whether it would rewrite the intercepted call and whether it was neutralized (redirected away, never edited). `claudecode` relocates its user-scope configuration into the control directory.

### Pre-flight environment check

`CheckEnvironment` validates before any subject is spawned that what the adapter needs can be resolved, for `claudecode` a working interpreter for the logger bundle, a readable bundle, the running binary's path and clean scopes.

## Relationships

| Talks To | For |
|----------|-----|
| Domain | The port and every model type this area speaks in. |
| Interception Pipeline | The interceptor calls `TranslateCall` / `TranslateOutcome` / `PluginStatus` per call. |
| Runner | Provisions, takes the `SpawnPlan`, and supervises the plugin status. |
| Composition Root | The only place outside `internal/harness/` that constructs a concrete adapter. |
| `mosaic-common/hookbundle`, `mosaic-common/harness` | Logger-bundle resolution, CLI argument construction and output parsing. |

## Key Concepts

| Concept | Meaning |
|---------|---------|
| **Correlation token** | The harness's own call identifier, declared as `Capabilities().CorrelationField`; non-empty and unique per run, with no test vocabulary. |
| **Single-rewriter invariant** | At most one registered entry may change the intercepted call; provisioning refuses otherwise. |
| **Neutralized vs. inspected scope** | Inspected once read and judged; neutralized only when the harness's view was also redirected away from it. |
| **Plugin proof** | Only a marker of this run counts; a marker left by another run is not proof. |

## Boundaries

- **Owns:** everything harness-specific - registration formats, native payloads, plugins, capability declaration, scope handling, spawn planning and output decoding.
- **Does Not Own:** starting or supervising the subject process, deciding the outcome of a call, or choosing which adapter is used.

## Invariants & Conventions

- No package outside `internal/harness/` imports a concrete adapter, except the composition root.
- `Capabilities()` is constant for an adapter's lifetime.
- `TranslateCall` / `TranslateOutcome` never panic and never return a zero-valued call as success.
- `Provision` writes only under its sandbox; `Deprovision` removes exactly what the ledger records.
- `SpawnPlan` performs no process control.
- Every implementation, including `fake`, passes `contract.Run` unchanged.
