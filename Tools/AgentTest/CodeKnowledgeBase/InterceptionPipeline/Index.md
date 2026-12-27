---
run_id: 20260809T123015Z-79fd
created_by: knowledge-base-generator#2
human_approved: false
---

# Interception Pipeline

> Responsibility: Decide, per intercepted collaborator call, what the harness should be told, and durably record that decision - as a short-lived, out-of-process step invoked once per call inside a live agent turn.

## Overview

This is the heart of the tool. Every time the subject under test dispatches a collaborator, the harness routes the call through this pipeline, and the harness then hands the subject the declared stub reply itself: no collaborator model runs. The pipeline records what happened so the Runner (see Execution & Evaluation Flow) can reconstruct the whole run as evidence.

A dispatch is answered in two steps. The **pre-invocation** call accepts and numbers it (or refuses it). Repeated **release** calls then answer "wait" until the reply may be delivered. A **dispatch-failed** call settles a dispatch the harness itself rejected. The harness's post-invocation, completion and agent-start events are observation only and are attributed to no dispatch.

The area is split into a **pure decision core** (`intercept`, plus the pure helpers `stubmatch` and `dispatches`) and an **imperative shell** (`interceptor`) that performs I/O around it. Three infrastructure packages back the shell: a lock-guarded state document (`runstate`), an append-only log (`invlog`), and a file-effect materialiser (`sideeffects`). The decision logic is testable without a filesystem, a clock or a process.

The defining constraint: **the interceptor fails closed and never hangs the subject.** A call it cannot process that could start a collaborator or deliver a reply is refused with a neutral text, and the cause is recorded as an infrastructure fault, which makes the run an infrastructure failure. A call that only observes is answered neutrally.

## Components / Subdomains

| Component | Purpose |
|-----------|---------|
| **intercept** | Pure decision core. Given a normalized call and the current run state, decides the outcome (accept / wait / deliver / halt / passthrough), the state mutation, the log records and the file side effects - all returned as data. |
| **stubmatch** | Pure stub choice: by agent and carried artifact for artifact stubs, otherwise by agent and overall call number; reports ambiguity, or which unmatched policy applies. |
| **dispatches** | Pure view of the numbered dispatches: selector matching and release-condition evaluation, shared with Evaluation. |
| **interceptor** | The imperative shell. Reads the native payload, translates it, guards the plugin, drives the state read-modify-write, applies side effects, appends records, writes the reply and the stop signals. Owns all failure containment. |
| **runstate** | The crash-safe, lock-guarded JSON state document through which independent interceptor processes (and the Runner) share state about one run, including every tracked dispatch. |
| **invlog** | The append-only JSONL invocation log that many short-lived processes write concurrently. |
| **sideeffects** | Materialises a stub's declared file effects beneath the subject directory and records exactly what it created, so teardown can reverse exactly that. |

## Key Flows

### Accept (pre-invocation)

1. The harness invokes `intercept --phase pre` with the native payload on stdin; the adapter translates it into `domain.InterceptedCall`.
2. If the early-exit sentinel exists, a new dispatch is halted on entry (`HaltEarlyExit`) without touching state. Only pre calls are halted this way; release and dispatch-failed calls still reach the core.
3. **Plugin guard:** if the adapter does not report the plugin `active` for this run, the dispatch is refused (`HaltPluginInactive`, `StopRun`), a fault is recorded and the stop file is written. It is not numbered.
4. One lock-guarded read-modify-write calls `intercept.Decide`. The dispatch is numbered and tracked: `waiting` with its chosen reply and release condition, or `refused` (unreadable message, unmatched under `halt`, ambiguous stubs).
5. Side effects are applied and records appended after the lock releases and before the reply is written.

### Release

The plugin calls `--phase release` repeatedly. A `waiting` dispatch whose condition holds is delivered and gets its end record (with the reply); otherwise the answer is `wait`, also once the run is stopped. A `delivered` dispatch gets the same reply again; a refused or failed one is closed; an unknown token is an infrastructure fault. `--wait-hold` (0 to 1s) delays a `wait` answer outside the lock.

### Early stop

With `stop_after_invocations: N`, the decision that finishes the last of dispatches 1 to N (delivered, failed or refused, in any order) sets the stop. The shell writes the sentinel after the reply.

### Failure containment

Every failure - unreadable payload, translation error, absent or corrupt state, lock timeout, side-effect or log write failure, a panic - converges on `interception.fail`. A dispatch that call had accepted or delivered is withdrawn (marked refused), a fault is recorded, and a refusal is written. Exit code is 0 whenever a well-formed answer was written and 2 when a refusal could not be written.

A call without an absolute `--workspace` (missing, empty or relative) is a setup fault: the subject folder is unknown and is never resolved against the current directory. Pre and release calls are refused. The fault is recorded at pre, release and dispatch-failed; the last is otherwise answered and processed as usual.

### Lock acquisition and reclamation

`runstate.Store.Update` takes an exclusive lock file before every read-modify-write, polling with exponential backoff for up to `AcquireTimeout` (long enough for a busy machine, and below the shortest harness call limit, so a stuck lock is reported as such, with its holder). Only a dead holder's lock is **reclaimed**, however old a living one is; takeovers are serialised by an OS file lock (`state.lock.takeover`), read the holder again under it (so a lock another process has just acquired is never taken) and replace the lock file by rename. `Update` commits and releases only while the lock still carries its own nonce, else `ErrLockLost`. `runstate` only reports a reclaim (it may not import `invlog`); the shell logs `RunEventLockReclaimed`. A reclaimed lock means a state update may have been lost, so the run's verdict is suspect.

### Side-effect lifecycle

A matched stub can declare file effects (path plus content or `$ref`). `sideeffects.Applier.Apply` expands `{run_id}` and `{agent_instance_id}` in content, refuses paths escaping the subject directory, and records created files and directories in a ledger, so a later `Remove` deletes exactly those.

## Relationships

| Talks To | For |
|----------|-----|
| Harness Adapters (`domain.HarnessAdapter`) | `TranslateCall` / `TranslateOutcome` / `PluginStatus`; the pipeline encodes no harness knowledge. |
| Authoring & Preflight / Fixtures | Reads the resolved active registry and parallel-group documents from the control directory; resolves `$ref` effect content. |
| Execution & Orchestration (Runner) | The Runner reads run state and the log as evidence, and drives `sideeffects.Remove` at teardown. They communicate only through on-disk artifacts. |
| Domain | Every package here imports only `domain` and, per the layering rule, each other. |

## Key Concepts

| Concept | Meaning |
|---------|---------|
| Correlation token | The harness's own call identifier (`tool_use_id` on Claude Code, the tool call id on OpenCode V2). It links the pre, release and dispatch-failed calls of one dispatch. Nothing is derived from start order or reply text. |
| Tracked dispatch | Run state's record of one numbered dispatch: state `waiting`, `delivered`, `failed` or `refused`, reply and release condition. |
| Release condition | `release_when: started` or `finished` on one dispatch or a list of dispatches; the reply is released when all of them have had the event. Time passing never releases a held reply. |
| Halt reasons | `early_exit`, `unmatched`, `extraction_failed`, `dispatch_closed`, `infrastructure`, `plugin_inactive`. |
| Run-level vs. per-invocation records | `RecordStart` / `RecordEnd` describe one dispatch; `RecordRun` describes the run (lock reclaimed, early exit, unmatched, infrastructure fault). |
| Effect ledger | The record of exactly what `sideeffects.Apply` created. |

## Boundaries

- **Owns:** the interception decision, stub choice, release conditions, the shared run-state document and its locking protocol, the invocation log, and materialising/reversing file effects.
- **Does Not Own:** translating native payloads (Harness Adapters); starting or supervising the subject (Runner); computing a verdict (Evaluation); validating authored files before a run (Preflight).

## Invariants & Conventions

- No package here reads the clock except through an injected `domain.Clock` (shell) or `Input.Now` (core).
- Run state mutations go through the lock-guarded read-modify-write; the mutating closure performs no I/O.
- State commits are write-temp-then-rename.
- The invocation log is append-only JSONL; one `Append` issues one write. A trailing partial line is tolerated; a malformed line elsewhere is skipped and reported.
- Absent, corrupt and unreadable run state are distinct `errors.Is` conditions.
- On Windows, lock and state file operations can transiently fail under contention; `runstate` retries them.
- Refusal texts and every other text a subject can see contain no test vocabulary.

## Known Complexity

No deeper-tier documentation is recommended. For the lock protocol see `runstate`; for failure containment see `interceptor/failure.go`.
