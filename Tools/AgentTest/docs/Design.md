# AgentTest — Design

**Status:** Active
**Scope:** What AgentTest is, how its pieces connect, and what full-control orchestrator testing requires.

---

## 1. What AgentTest Is

AgentTest is a Go CLI/TUI tool that answers one question:

> Does this orchestrator, run under this harness, actually make the routing decisions its workflow says it should?

It exercises a **real LLM orchestrator** through a **real agent harness** (Claude Code or OpenCode V2), replacing every collaborator invocation with a **declarative stub** at the harness's interception layer, then evaluates the resulting invocation sequence and orchestration state against declarative assertions.

The orchestrator under test is a real LLM making real judgement calls. The collaborators it dispatches are intercepted before they reach any model — the interception pipeline catches each dispatch, consults a stub registry, and has the harness deliver the declared response as the collaborator's answer (§5). The orchestrator never knows its collaborators are stubbed. This is what makes the test measure the orchestrator's routing behaviour in isolation.

### 1.1 What It Does Not Do (Yet)

- **Test individual subagents.** The architecture does not prevent this (the `layer: subagent` test mode exists and works), but the design focus and the open questions in this document concern orchestrator testing. Subagent testing is a planned future capability, not a current design concern.
- **Test the Runner.** `Tools/Runner` has its own test strategy: a `MosaicTest` workflow catalogue (`MosaicTestCatalog/`) with cheap-model stub agents, deployed manually into a real harness via `mosaic-deploy`, run via `mosaic-run`'s TUI, evaluated by watching the output. That is a separate, partially-manual testing tier. The two tools share no test infrastructure beyond the deploy tool itself. The MosaicTest design is documented in `MosaicTestHarnessSuiteBrainstorm.md`.

### 1.2 Core Use Cases

**Routing correctness.** A developer suspects the orchestrator makes a wrong routing decision — say, it misroutes a `COMPLETED_NEEDS_ACTION` response when `On Findings` is ambiguous. They prepare one or more **orchestrator variants** with different fixes, define a **test workflow** whose routing table sets up the exact condition, declare **stub responses** that trigger the behaviour, and run all variants against the same test to see which one routes correctly.

**Model and harness comparison.** Run the same test scenario 100 times against each of several models and each available harness. Compare models on routing accuracy (does the orchestrator make the right decision N% of the time?). Compare harnesses for negative influence (does one harness shape interfere with correct behaviour more than another?). The tool already supports this via `repetitions` and `pass_rate` in suite definitions, and `--harness` for harness selection. Model selection is per-subject via `subject.model`.

**Regression testing.** Once a routing fix ships into the production orchestrator, the test scenario that proved it works becomes a regression test. The test definition switches from pointing at the variant to pointing at the production orchestrator. The test workflow, stubs, and assertions stay the same.

These use cases all require full control over every variable: which orchestrator, which workflow, what stubs return, which model, which harness, and what the pass criteria are.

---

## 2. Piece Inventory

### 2.1 What Exists and Works

| Piece | Status | Where |
|-------|--------|-------|
| **Interception Pipeline** | Complete | `internal/intercept`, `internal/interceptor`, `internal/stubmatch`, `internal/dispatches`, `internal/runstate`, `internal/invlog`, `internal/sideeffects` |
| **Harness Adapters** | `claudecode`, `opencodev2`, `fake` (scripted, no-LLM) | `internal/harness/` |
| **Conformance Suite** | Complete — every adapter must pass it unchanged | `internal/harness/contract/` |
| **Authoring & Preflight** | Complete — `.test.yaml`, `.stubs.json`, `.suite.yaml` parsing, `$ref` fixture resolution, cross-validation | `internal/authoring/`, `internal/fixtures/`, `internal/preflight/` |
| **Execution & Evaluation** | Complete — sandbox lifecycle, evidence assembly, pure verdict engine, repetitions, pass-rate aggregation | `internal/runner/`, `internal/suite/`, `internal/evaluate/`, `internal/concurrency/`, `internal/protocolcheck/`, `internal/orchstate/`, `internal/cost/` |
| **Reporting** | Complete — single `report.Result` model, text + JSON renderings | `internal/report/` |
| **Saved Suites** | Complete — saving, continuing, fingerprinting and the block handling (§11) | `internal/savedsuite/`, `internal/suitesession/`, `internal/suitecheck/`, `internal/fingerprint/` |
| **Frontends** | CLI + TUI (bubbletea) | `internal/cli/`, `internal/tui/` |
| **Deploy Integration** | Complete — `domain.AgentDeployer` port delegates to the `mosaic-deploy` subprocess (`deploy` and `render`, §8) | `internal/agentdeploy/` |
| **Architecture Enforcement** | Complete — static import-layer checker | `tools/importcheck/` |
| **Test Catalogue** | Orchestrator, workflows and stub agent definitions (§3) | `catalog/` |
| **Example Suites** | `examples/` (fake harness, exercised by Go e2e tests), `tests/` (real harnesses) | `examples/`, `tests/` |

### 2.2 Wiring That Is Complete

These connections are implemented, tested, and working end-to-end:

**Subject agent rendering.** The `.test.yaml` field `subject.agent` names a catalogue agent key. During setup, the runner has the deploy tool render that agent for the harness, with the sandbox as workspace (by `Deploy.Deploy` or `Deploy.Render`, see below). The deploy tool renders the generic-form agent into the harness's expected location inside the sandbox. The runner records the rendered path in the setup ledger for teardown.

**Workflow selection.** The `.test.yaml` field `subject.workflows` carries a list of workflow IDs. It is parsed by `authoring`, passed through `runner.setup` into the deploy request, and forwarded to the deploy tool as `--workflows <ids>`. The deploy tool injects exactly those workflows into the orchestrator's `<AvailableWorkflows type="managed">` region. The field is required: `[]` = explicitly none, `[id, ...]` = exactly these, and an absent or `null` field is an error, so a forgotten field never silently decides which workflows the orchestrator sees.

**Catalogue deployment.** A catalogue-based test deploys the subject and every workflow-referenced agent with one `Deploy.Deploy` call, using the test catalogue named by `--catalog-folder` (§3).

**Stub agent rendering.** A test that declares `stub_agents` instead renders the subject and each listed source file with its own `Deploy.Render` call. This makes the dispatch legal from the harness's perspective; the stub *reply* comes from the interception layer, not from these files.

**Seed files.** The `.test.yaml` field `seed_files` places files into the sandbox before the subject runs, with `{run_id}` expansion in paths and `$ref` resolution for content.

**MOSAIC root override.** AgentTest's CLI accepts `--mosaic-root <dir>`, wired through `WiringConfig.MosaicRoot` into `agentdeploy.Options.MosaicRoot`, forwarded as `--mosaic-root <dir>` to the deploy tool.

---

## 3. The Test Catalogue

Test workflows and test orchestrator variants do not belong in the product catalogue (`Catalog/`, `Catalog/Workflows/`). They would pollute real deployments, and they exist to test specific conditions that may not correspond to any shipped workflow shape.

### 3.1 The Problem with `--mosaic-root`

`--mosaic-root` replaces the **entire** MOSAIC root, not just the catalogue. The deploy tool reads non-catalogue resources from the root too:

- `Catalog/CommunicationProtocol.md` — the protocol text injected into every agent (rationale in `Development/Designs/CommunicationProtocol.md`)
- `Catalog/CatalogFilesFormat.md` — the bundle spec
- Skill folders under `Catalog/Skills/`

A test catalogue used as `--mosaic-root` would need copies of all of these, or protocol loading and bundle loading would fail. This is why `MosaicTestCatalog/` at the repo root does not follow the standard catalogue structure (its agents live under `Agents/MosaicTest/`, not `Subagents/MosaicTest/`) — it was built for manual deployment, not as a `--mosaic-root` target for the `render` subcommand.

### 3.2 `--catalog-folder`

The deploy tool supports `--catalog-folder <dir>` as a persistent, repeatable flag on all subcommands. Each occurrence adds one layer to a **catalogue stack**; one `--catalog-folder` without `--include-default-catalog` is a stack of that folder alone, and the default catalogue (`{mosaicRoot}/Catalog`) is left out. Agents, workflows, skills and hooks, and also the protocol (`CommunicationProtocol.md`), the bundle (`DeployedSections.md`) and the harness injections (`HarnessInjections/<Harness>/`) of the built-in harnesses, all come from the stack's layers. The test catalogue therefore supplies its own copies of the protocol, bundle and harness injections; they do not come from the real MOSAIC root. Harness descriptors (external and descriptor-only harnesses) are not part of the stack.

Each layer is one catalogue root with a `catalog-identity.yaml`. When `--catalog-folder` is absent, the stack is the default `{mosaicRoot}/Catalog` alone (or the stack persisted with the workspace).

For AgentTest, this means the test catalogue is a simple directory:

```
Tools/AgentTest/
├── catalog/
│   ├── Orchestrator/
│   │   └── orchestrator.md             # production orchestrator (or a variant)
│   ├── Subagents/
│   │   └── TestStubs/
│   │       ├── researcher.md
│   │       └── planner.md
│   └── Workflows/
│       ├── Index.md                     # workflow index for this catalogue
│       └── AgentTest/
│           ├── ambiguous-findings.md
│           └── three-agent-linear.md
```

The test author puts the orchestrator under test into the catalogue tree as the orchestrator. The deploy tool resolves it by its standard path, renders it with the test workflows, and the result is a properly transformed orchestrator with exactly the workflows the test needs. No `--source`, no `--mosaic-root` — just `--catalog-folder` pointing at the test tree.

**This dissolves the `subject.agent` vs `subject.source` question (an open question in an earlier draft).** There is no need for an arbitrary source path in the test definition. The orchestrator variant goes into the test catalogue as `Orchestrator/orchestrator.md`. The test definition uses `subject.agent: orchestrator` as normal. If the test author wants to compare five variants, they either:
- Run the same test five times, swapping the orchestrator file in the catalogue between runs
- Or maintain five catalogue trees, one per variant (cheap — the only file that differs is the orchestrator)

The second is heavier but fully parallel and automatable. The first is the common workflow for interactive use.

### 3.3 What This Means for AgentTest

The test author recreates the agents/workflows directory structure, puts their orchestrator and test workflows there, and points the tool at it with `--catalog-folder`. Protocol injection, bundle loading and the built-in harnesses' injections come from the same catalogue stack, so the test catalogue carries its own copies; harness transformation itself is the deploy tool's.

**Maintenance obligation.** The copies of `CommunicationProtocol.md`, `DeployedSections.md`, `HarnessInjections/` and `Orchestrator/orchestrator-script.md` in `Tools/AgentTest/catalog` (and in `Tools/Runner/TestCatalog`) must be synced when the default ones in `Catalog/` change. The synced `Orchestrator/orchestrator-script.md` must keep `recommended_tier: TEST-SUBJECT` (the default declares `HIGH`); preflight rejects any catalogue agent whose tier is outside `TEST-SUBJECT` / `TEST-STUB`. The frozen golden fixture `Tools/Deployment/testdata/frozen-catalog/Catalog` is a deliberate snapshot and is not synced. `Tools/AgentTest/catalog` uses agent ids 1-25, which overlap the default catalogue's ids, so a stack of the default layer plus the AgentTest catalogue fails composition with a numeric-id collision. This is correct behaviour: the test catalogue is meant to deploy standalone, without the default-layer flag, and is not a defect.

### 3.4 Why Not Reuse the Product Catalogue

Three reasons, each sufficient alone:

1. **Pollution.** Test workflows would appear in `mosaic-deploy`'s workflow selection for real deployments.
2. **Variant testing.** The core use case involves testing orchestrator variants that don't exist in the catalogue and may never ship.
3. **Decoupling.** A test suite should be self-contained. Its orchestrator, workflows, stubs, and assertions form a unit.

### 3.5 Relationship to `MosaicTestCatalog/`

`MosaicTestCatalog/` at the repo root serves `Tools/Runner`'s harness conformance tests. It is a manually-deployed catalogue tree with test-only workflows and cheap-model stub agents. MosaicTest deploys manually via `mosaic-deploy` TUI/CLI.

Now that `--catalog-folder` exists, `MosaicTestCatalog/` could also use it instead of its current informal deployment process. The two testing tools share the same catalogue-redirection mechanism.

---

## 4. How a Test Works End-to-End

### 4.1 What the Test Author Creates

To test whether an orchestrator handles a specific routing condition correctly:

1. **An orchestrator** (`catalog/Orchestrator/orchestrator.md`) — the production orchestrator, or a variant with a specific fix. This is a generic-form file, placed at the standard orchestrator path within the test catalogue.

2. **A test workflow** (`catalog/Workflows/AgentTest/<id>.md`) — a workflow definition whose routing table sets up the condition. Agent names in the routing table must match the stub agent definitions and the stub registry entries. Standard workflow schema (frontmatter with `id`, `referenced_agents`, `<Workflow type="core" name="<id>">` block).

3. **Stub agent definitions** (`catalog/Subagents/TestStubs/<name>.md`) — generic-form placeholder files for each collaborator the workflow references. Their content is never used, because no collaborator model runs; all behaviour comes from the stub registry. They exist solely to pass the deploy tool's agent-exists validation. Common stubs are shared across tests.

4. **A stub registry** (`tests/<suite>/<test>.stubs.json`) — declares what each collaborator returns when intercepted. This is where the routing condition is created.

5. **A test definition** (`tests/<suite>/<test>.test.yaml`) — ties everything together: names the subject, the workflow(s), the stub registry, seed files, and assertions. Each test definition carries four identity and versioning fields:
   - `name` (string) — the human-readable display name, also what the stub registry's `test_id` field must match
   - `id` (integer) — a stable numeric identity, unique across all test definitions in the repository, never reused even if the test is renamed or deleted
   - `version` (integer) — the content version, starting at `1` and incremented by the author when assertions, stubs, fixtures, or seed files change
   - `changelog` (list) — version history entries recording when and why `version` was bumped; must contain an entry matching the current `version`

6. **A suite file** (`tests/<suite>/<suite>.suite.yaml`) — groups test definitions with shared defaults (timeout, repetitions, pass rate).

### 4.2 What Happens at Runtime

```
                        preflight (dry-run validation)
                                    │
                    ┌───────────────┴───────────────┐
                    ▼                               ▼
            deploy orchestrator              resolve fixtures
            + all referenced agents          (seed files,
            (mosaic-deploy deploy             $ref expansion)
             --catalog-folder <test-cat>)         │
                    │                               │
                    ▼                               │
            provision sandbox                       │
            (hooks, bridge,                         │
             logger bundle)                         │
                    │                               │
                    ├───────────────────────────────┘
                    ▼
            launch subject
            (harness CLI invocation)
                    │
            ┌───────┴───────┐
            │               │
            ▼               ▼
    orchestrator        interception
    runs (LLM)         pipeline catches
        │               each dispatch
        │                   │
        ├──── dispatch ────►│
        │                   ├── accept, number,
        │                   │   choose stub
        │                   ├── release when
        │◄── stub reply ────┤   allowed
        │                   ├── append to
        │                   │   invocation log
        │                   │
        ▼                   ▼
    subject completes   evidence snapshot
                        (invlog, orchstate,
                         protocol check,
                         concurrency, cost)
                            │
                            ▼
                    evaluate (pure verdict)
                            │
                            ▼
                      report / render
```

1. **Preflight** dry-runs the deploy call to catch catalogue misses, bad workflow IDs, and missing agent definitions before any sandbox is created.
2. **Setup** creates a fresh sandbox, deploys the orchestrator and all referenced agents into it via a single `mosaic-deploy deploy --catalog-folder <test-catalogue>` call (or via per-agent `render` calls when using the `stub_agents` path), seeds declared files, provisions the interception hooks. The deploy tool resolves agents, workflows, protocol, bundle and harness injections from the test catalogue (a stack of that one folder), not from the real MOSAIC root.
3. **Launch** starts the orchestrator through the harness CLI. The orchestrator sees a real harness environment with its workflow(s) baked into its system prompt.

**Model pinning.** The subject runs the selected subject model by explicit launch argument (`--model <selected>` for Claude Code, `--model provider/model` for OpenCode V2), never a harness default. The launch-time argument takes precedence over the definition's `model` field in both harnesses (versions, evidence and the Claude Code subagent order for stubs are recorded in `HarnessKnowledge/KnownIssues/CrossHarnessComparison.md`, section 10). Between setup and launch the runner also reads every deployed definition (subject and stubs) back through the adapter and aborts the run as an infrastructure failure if its `model` field is missing or differs from the model selected for its tier. The tier is the one each agent declares (`recommended_tier`) in the test catalogue files the deployer is given, joined to the deployed agent by agent key (the file name without `.md`), never taken from the deploy tool's output and never inferred from which agent is the subject. A deployed agent with no catalogue file, no declared tier, a tier without a selected model, or a key matching more than one catalogue file fails the check (fail closed). Every `stub_agents` entry is treated as declaring the stub tier. Stubs call no model: their definitions carry the subject's model, or the adapter's stand-in model where it names one (§5.6).
4. **Interception** — every time the orchestrator dispatches a collaborator, the harness routes the call through the interception pipeline. The pipeline numbers the dispatch, chooses its stub reply and releases it to the harness, which hands it to the orchestrator as if a real collaborator had produced it. No collaborator model runs (§5).
5. **Snapshot** captures the invocation log, the orchestration document the orchestrator wrote, and any side effects, while the sandbox still exists.
6. **Evaluate** is a pure function from evidence to verdict: did the orchestrator dispatch the right agents in the right order? Did it reach the expected final state? Did the invocation sequence match? Did one dispatch wait for another? Did the tool itself fail?
7. **Teardown** removes exactly the sandbox the setup ledger records.

### 4.3 What the Test Author Asserts

Available assertion classes, all evaluated from the evidence snapshot:

| Assertion | What It Checks |
|-----------|---------------|
| `invocation_sequence` | The order of collaborator dispatches (exact or subsequence), including parallel group steps (§4.6) |
| `dispatch_order` | One dispatch started only after another had finished (§4.5) |
| `final_state` | The orchestration document's final phase and last status |
| `execution_log` | Agent instance IDs and/or uniform status across the log |
| `protocol_violations` | Count of Communication Protocol violations in intercepted messages |
| `artifact_created` | Named files exist in the sandbox after the run |
| `artifact_not_created` | Named files do not exist |
| `min_concurrency` | Minimum observed simultaneous invocations per parallel group |
| `task_messages` | Content assertions on individual task invocation messages |

Two further checks are made on every run without being declared, and are never inverted by a negative test: a reply still held for a release condition when the run should have delivered it (`REPLY_HELD`, §5.3), and a failure of the tool itself (`INFRASTRUCTURE`, §5.8).

### 4.4 Task Message Assertions and Artifact Set Semantics

The `task_messages` assertion class inspects individual task invocation messages recorded by the interception pipeline. Each entry targets a specific dispatch, either by ordinal position (`at`) or by a `dispatch` selector naming the agent and one input or output artifact it carries (with `match: n` for the n-th such dispatch). A selector that fits no dispatch, or several without `match`, fails the entry and lists what was seen. Each entry can assert on several fields:

| Field | What it checks |
|-------|---------------|
| `identity` | The collaborator identity (`tool`/`agent`) matches |
| `human_in_the_loop` | The HITL flag matches the declared value |
| `required_input_artifacts` | Every listed artifact must be present in the dispatch's `input_artifacts` |
| `optional_input_artifacts` | These artifacts may be present but are not required |
| `required_output_artifacts` | Every listed artifact must be present in the dispatch's `output_artifacts` |
| `optional_output_artifacts` | These artifacts may be present but are not required |
| `task_description_contains` | The task description contains all listed substrings |

**Artifact set evaluation is closed.** When `required_input_artifacts` or `optional_input_artifacts` is declared (either one, or both), the evaluator applies closed-set semantics to the observed artifact list. Specifically:

1. Every artifact in the `required` list must appear in the observed list. Any missing required artifact fails the assertion.
2. Artifacts in the `optional` list may appear in the observed list or not -- neither case affects the outcome.
3. **Any observed artifact that appears in neither the required nor the optional list fails the assertion.** The observed set is not open-ended; every artifact the orchestrator passes must be accounted for in one of the two declared lists.

This means a test author must anticipate every artifact the orchestrator might reasonably include. Omitting an artifact from both lists does not silently ignore it -- it causes a hard failure with the detail message: `"input artifact(s) in neither the required nor the optional set: {path}"`. When a test is about one specific routing concern (e.g. wildcard expansion) but the dispatch may carry artifacts unrelated to that concern, those artifacts belong in the `optional` list so the test does not fail for reasons outside its scope.

**When neither list is declared** for a given direction (input or output), the evaluator skips that check entirely -- no artifact assertion is produced for that direction, and the orchestrator may pass whatever it wants.

### 4.5 Dispatch Order

`dispatch_order` entries name two dispatches by selector, `dispatch` and `after`. The entry passes when `dispatch` started at or after the moment `after` finished. Recorded times are compared, never positions in the log. It fails when `dispatch` started earlier, when `after` never finished, or when either selector does not single out one dispatch.

### 4.6 Parallel Groups

In a parallel step of a sequence without `exact`, each dispatch of the group gets one of three roles:

- **Member:** fills a declared place of its agent that is still open. Places fill in dispatch order.
- **Follow-up:** has no open place and started at or after the finish of a member that had overlapped another member. This is correct behaviour: an orchestrator may continue as soon as one member of a burst is done.
- **Extra:** any other dispatch without an open place.

The step passes when the members fill all places. An extra fails it when it started before any member had finished, or when it directly follows the group's other dispatches. Members must be contiguous; follow-ups do not break that, and after overlapping members neither do other dispatches started once one of them had finished. `min_concurrency` leaves out non-members that started after a member had finished. With `exact: true` the step allows no extra dispatch at all.

### 4.7 Report Fields for Test Identity and Versioning

The report JSON emitted after a suite run carries the test identity and versioning fields through all levels:

**Per-test aggregate (one entry per test definition in the suite):**
- `test_name` — the test definition's `name` field (human-readable display name; renamed from `test_id` in prior schema versions)
- `test_id` — the test definition's numeric `id` (stable numeric identity)
- `description`, `layer` — unchanged

**Per-run (one entry per repetition of a test):**
- `run.test_name` — the test definition's `name` (in the run key)
- `test_version` — the test definition's `version` at the time the run was executed
- `test_id` (integer) — the test definition's numeric `id`

The report may change, including existing fields and values, as long as summary creation can still read it.

**Model fields:**
- Per-run `observed_subject_models` — the subject model(s) the run's logs show (always an array) — and `model_verification` (`verified`, `mismatch`, `no_evidence`, `not_assessed`). `subject_model` is the **selected** model, not a label. The `stub_model` key is always empty.
- Top-level `model_verdict`, `model_label` (the runs' common observed model when `MODEL_VERIFIED`, `""` otherwise) and `unverified_runs` (count of runs of kind model unverified). The verdict is derived once in the report model and rendered by the JSON and text reports, the CLI progress line and the TUI results screen.

**Failure kinds:** the report model sorts each failed run into one kind. The first matching row wins.

| Order | Run | Kind |
|---|---|---|
| 1 | The logs show another model than the selected one, or usage that cannot be assigned (no-evidence reason `unattributed_usage`, `unidentified_requests` or `empty_provider`) | model unverified |
| 2 | Condition `run_not_started` | not started |
| 3 | Condition `infrastructure_fault` | tool error |
| 4 | Condition `subject_never_started` and the model is not verified | not started |
| 5 | The model is not verified or not assessed | model unverified |

A failed launch (§11.3) is in no report, so a new report has no run of kind not started. The kind remains for reading reports stored earlier.

**Suite and session verdict,** first match wins: `MODEL_UNVERIFIED` when there are no runs or a run is model unverified; `NO_MODEL_RESULT` when a run did not start or hit a tool error; `MODEL_UNVERIFIED` for a session holding a suite without runs; `MODEL_VERIFIED` otherwise. A suite with a run that did not start or hit a tool error is an infrastructure failure.

**Shown to a reader:**
- The text report opens with one counted headline per kind (`RUNS NOT STARTED`, `TOOL ERROR`, `MODEL UNVERIFIED`) and repeats them in the summary with one cause per run. The results screen shows the headlines of the whole session, each followed by its causes, wrapped and scrollable with PgUp and PgDn; the test detail screen, like the report's per-run lines, claims no unverified model for a run that did not start or hit a tool error.
- Per-run and exclusion lines of runs that did not start or hit a tool error name their cause and make no claim about the model.
- The "suite finished" line adds `[model <label>]` or `[MODEL UNVERIFIED]`, and nothing for `NO_MODEL_RESULT`.
- The JSON per-run fields and `exclusions` keep the recorded evidence unfiltered.
- Labels are by the observed model only. A model name may appear in a cause or an exclusion detail, never in a headline or as a label. The text report prints an `observed subject model:` line for verified runs only. The report file name never carries the selected model.

These fields feed the results storage and summary system. The numeric `test_id` allows the summary generator to track a test across renames (when `test_name` changes but `test_id` stays the same). The `test_version` lets the internal summary list tests whose stored results come from different versions of the test (`TestResultsDesign.md` §4.4).

---

## 5. Answering a Dispatch

A stubbed dispatch is answered by AgentTest itself: the harness hands the stub reply to the orchestrator and no collaborator model runs.

### 5.1 What a Harness Must Be Able to Do

| Ability | How an adapter provides it |
|---------|----------------------------|
| Supply the reply | `TranslateOutcome` renders a `deliver` answer with the exact reply text |
| Link it to its dispatch | The pre-invocation, release and dispatch-failed calls of one dispatch carry the same non-empty, run-unique correlation token |
| Choose the moment of release | It understands the release call and renders `wait` distinctly from `deliver` |
| Detect an inactive plugin | `PluginStatus` reports `pending`, `active` or `inactive` for this run |

All four are part of the `domain.HarnessAdapter` port and are checked on every adapter by the conformance suite.

### 5.2 Direct Delivery and Release

A dispatch is answered in two steps, each by a short-lived interceptor process:

1. **Accept (pre-invocation).** The dispatch is numbered and tracked in run state, its stub is chosen and the stub's declared files are written. A dispatch with no stub under `on_unmatched: halt`, with an unreadable message, or with several equally fitting stubs is numbered and refused.
2. **Release.** The harness plugin asks repeatedly. The answer is `wait`, `deliver` with the reply, or a refusal. A delivery is recorded as the end of that dispatch; asking again returns the same reply.

A dispatch the harness itself rejects after acceptance, such as one naming an unknown agent, is reported back and finished as `harness_failed`. The reply is the stub's `response` (or the generic response) with `{run_id}` and `{agent_instance_id}` replaced, otherwise byte for byte as written.

A stub is chosen by agent and artifact where its `match` names an `input_artifact` or `output_artifact` (`invocation` then counts only the dispatches carrying that artifact), and by agent and call number otherwise.

### 5.3 Release Conditions

A stub may hold its reply until one or several other dispatches have `started`, or have `finished` (`release_when`). One condition names one event and either a single dispatch or a list of them; the reply is released only when every named dispatch has had the event. A dispatch is started once numbered, and finished once delivered, failed or refused. Time passing never releases a held reply. This lets a test fix the order in which the members of a burst finish, and keep it independent of the order in which they start.

Pre-flight checks every named dispatch. It rejects one that no stub can answer (under `on_unmatched: halt`) and stubs that wait for each other to finish or for themselves.

A reply still waiting for its condition when the run ends fails the run with `REPLY_HELD`, except after an early stop, where it is only reported. The same holds when the harness gives up on the waiting collaborator first (Claude Code does so after 10 minutes): the subject did not start the awaited dispatch, so this is a result about the subject and not a fault of the tool. In a run that ended normally, an uncollected reply that waited for nothing is an infrastructure fault.

### 5.4 Linking

Every finish is attributed by the dispatch's own correlation token (Claude Code's `tool_use_id`, the tool call id on OpenCode V2), never by start order or reply text. The harness's own post-invocation and completion events are attributed to no dispatch.

### 5.5 How Each Harness Delivers

- **Claude Code:** a hook on the dispatch tool accepts or denies, and a generated plugin loaded with `--plugin-dir` answers the subagent's model requests with the released reply.
- **OpenCode V2:** a generated plugin replaces what the `subagent` tool executes. It makes the native agent checks, returns "working in the background" at once, keeps the parent session open while replies are outstanding, and sends each reply as a `<background-result>` message.

The behaviour these rest on was verified in live tests: [Claude Code](../../../Development/Analysis/LiveTest-DirectStubbing-ClaudeCode.md) and [OpenCode V2](../../../Development/Analysis/LiveTest-DirectStubbing-OpenCodeV2.md).

### 5.6 Plugin Detection

Without its plugin a harness would run real collaborators, so the plugin must prove itself with a marker file naming the run:

- Before a dispatch is answered, a status other than `active` refuses it and stops the run.
- While the subject runs, the runner stops it when the plugin is `inactive`, when the interceptor left a stop file, or when there is still no proof after 60 seconds.
- On OpenCode V2 the proof exists before the subject's first output line, so the status is also checked at that line.
- A short file conflict on the marker is no fault: the plugin tries the write again for a while and records a fault only if it keeps failing, and the tool reads a marker again for a moment when it cannot be opened or is incomplete.
- On OpenCode V2 every other agent able to run as a subagent is given a model no provider serves (`unavailable/unavailable`), so a native dispatch fails before reaching a model.

**Known limit (OpenCode V2):** a native dispatch that passes its own `model`, or a session started through `execute`, escapes the stand-in model. Only the start check covers it, and that depends on timing. The run is still an infrastructure failure.

### 5.7 Claude Code Permission Mode

Claude Code tests run in `dontAsk`, allowing the tools the deployed definition grants.

**Accepted limit:** real MOSAIC runs use `auto`, which delivers subagent replies to the orchestrator in a different format. Tests do not cover that format.

### 5.8 Failures of the Tool

The interceptor fails closed: a call it cannot process that could start a collaborator or deliver a reply is refused. Such failures, plugin faults and the fault files a plugin leaves become `infrastructure_fault` records. Any of them fails the run with `INFRASTRUCTURE`, also for a negative test, and excludes it from the pass rate.

---

## 6. Cutoff Semantics and Evidence Boundaries

### 6.1 What N Counts

`stop_after_invocations: N` stops the run when dispatches 1 to N have **all finished**, in whatever order. A dispatch finishes when its reply is delivered, when the harness fails it, or when it is refused. Dispatches numbered above N neither trigger nor delay the stop.

### 6.2 The Termination Moment

The interceptor writes the early-exit sentinel right after the answer that completes the condition. The supervisor observes it on its next poll (every 250 ms) and cancels the subject's launch context. There is no grace period: the subject is terminated in the middle of whatever it was doing next.

Until the sentinel exists, no dispatch is refused because of the threshold, so dispatches beyond N may be accepted. Once it exists, a new dispatch is refused without being numbered, and held replies stay held.

### 6.3 What the Evidence Contains

When a run exits via `stop_after_invocations: N`, the evidence snapshot contains:

- **At least N invocation start records.** Dispatches beyond N that were accepted before the stop also appear; in a burst there can be several. They need not have an end record.
- **The orchestration document as it existed when the subject process was terminated** — which may be mid-update if the subject was writing it when the supervisor cancelled it.
- **Any files the stub side effects created** — these are written when the dispatch is accepted, before its reply can be delivered, so they are always present regardless of the cutoff.
- **Nothing reliable that the subject did after the last reply** — the subject is terminated before it can be counted on to write output artifacts for that dispatch or log that agent in its execution log.

### 6.4 Post-Reply Bookkeeping Caveat

Because the subject is terminated immediately after the reply that completes dispatches 1 to N is delivered, any **bookkeeping the subject performs after receiving dispatch N** — writing the Nth dispatch's result to the orchestration document, recording the Nth agent in the execution log, writing the Nth output artifact — may be absent from the evidence. This is expected behaviour, not evidence corruption.

**Practical consequence for test authors:** Do not assert on the subject's own post-reply state for the final dispatch (dispatch N). For a single-dispatch test (`stop_after_invocations: 1`), do not assert `final_state`, `execution_log`, or `artifact_created` for artifacts the subject writes after receiving the reply — these assertions observe the subject's own bookkeeping, which may be incomplete when the cutoff fires. The `invocation_sequence` assertion observes the interception pipeline's own log and is always reliable regardless of cutoff.

### 6.5 What Each Assertion Class Observes

| Assertion | Source | Reliable after cutoff? |
|-----------|--------|------------------------|
| `invocation_sequence` | Interception pipeline log | Always reliable — written by the pipeline before the reply is delivered |
| `task_messages` | Interception pipeline log | Always reliable — messages are recorded when intercepted, before the reply |
| `dispatch_order` | Interception pipeline log | Always reliable |
| `min_concurrency` | Interception pipeline log | Always reliable |
| `final_state` | Subject's orchestration document | Unreliable for dispatch N — the subject may not have updated it yet |
| `execution_log` | Subject's orchestration document | Unreliable for dispatch N — same reason |
| `artifact_created` / `artifact_not_created` | Files in the sandbox | Reliable for files stub side effects create; unreliable for files the subject writes after receiving dispatch N |

The reliable group all observe data the interception pipeline records independently of the subject's own activity. The unreliable group observe the subject's own output, which the cutoff may have interrupted mid-write.

### 6.6 Protocol-Envelope Precondition for Run Identity and Cost Attribution

AgentTest's evidence bucketing and per-run cost attribution depend on the subject's events carrying the MOSAIC run ID of the attempt. On both Claude Code and OpenCode V2, AgentTest sets `MOSAIC_RUN_ID` to that ID in the subject's environment before launch. The logger bundle resolves the run identity as follows:

1. A valid `MOSAIC_RUN_ID` is used from the first record on.
2. A collaborator dispatch in the documented protocol envelope that names a run (`run_id`) takes precedence from then on. On OpenCode V2 only the first such dispatch does; on Claude Code the latest does.

A subject that never dispatches a collaborator, for example one that aborts early, is therefore still attributed to its run.

**Pre-dispatch events:** Events the subject emits before its first collaborator dispatch are recorded in the run named by `MOSAIC_RUN_ID`. Records go to the `unknown-run` fallback bucket only when the variable is missing or malformed and no dispatch has bound the session.

**Practical consequences:**
- A cost report of `unknown_bucket` therefore points to a run identity fault, not to normal events before the first dispatch. It is not a pricing configuration failure.
- A cost report of `unavailable` (with "no usage data found") means the logger bundle either did not run or the subject terminated before emitting any events.

---

### 6.7 Observed-Model Verification and Run Validity

The evidence carries two things for the subject model: the **selected** model (what the run was configured to use) and the **observed** model(s) (what the run's logs say the subject session used). After the subject finishes and before teardown, the runner asks the observed-model port, which delegates to `mosaic-log-analyzer report`, for the observed models. A missing port or a port error is recorded as "no evidence"; the selection is never substituted for an observation. Models used by stub invocations are neither verified nor recorded.

A message the harness writes itself, such as Claude Code's `<synthetic>` entry for a failed API call, is not a model call and never an observed model. A run with only such entries has no evidence.

A run is **valid** only when every observed subject model equals the selected subject model by exact string equality (an alias, a case difference or a suffix difference is a mismatch). Otherwise the run is invalid:

- **Mismatch:** an observed model differs from the selection.
- **No evidence:** the subject model could not be determined (missing, empty, unparseable, tool failure, or a harness whose logs carry no subject model).

An invalid run fails with the `MODEL_UNVERIFIED` reason, is excluded from pass rates (`model_mismatch` or `model_evidence_missing`), and marks the test as an infrastructure failure on its own, with a detail naming both the selected and the observed values. Precedence between exclusions: a mismatch outranks every other reason; state integrity, spawn failure and a run the tool itself stopped outrank missing evidence; missing evidence outranks other infrastructure faults.

Invalid-model runs are **not retried**: they are reported immediately. A state-integrity fault is retried once (§9.1). A failed launch is never judged by its model: it is not a result, and its repetition is run again (§11.3).

## 7. Design Decisions

### 7.1 Test Workflow ↔ Stub Consistency

A test workflow references agent names in its routing table. Those same names must appear in the stub registry (what they return) and in the stub agent definitions (the files that make the dispatch legal). This is a three-way coupling the test author maintains manually.

Preflight validates the deploy calls (agent key exists, workflow ID resolves) but does not cross-check that every agent named in the workflow has a stub entry. A missing stub entry surfaces at runtime as an unmatched invocation, handled per the configured policy (halt or generic response).

**Current position:** Manual consistency is acceptable. The error paths are well-defined and diagnosable. Cross-validation could be added later without changing the authoring format.

### 7.2 Orchestrator Variant Lifecycle

Orchestrator variants are experimental files placed in the test catalogue. They have no lifecycle beyond git. After a fix ships, the test should switch to the production orchestrator. Keeping stale variants is the same forking problem the transformation architecture exists to prevent.

**Position:** Variants are disposable. The test catalogue's orchestrator slot is a workbench, not an archive. Once a fix ships, the test points at the production orchestrator and becomes a regression test.

**Deferred: workbench folder concept.** A possible future enhancement: a `workbench/` folder alongside the test catalogue, holding named orchestrator variants. The test tool could offer a picker dialog letting the user select which variant to test. This would avoid manual file-swapping for interactive variant comparison. Not designed — noted as a direction.

### 7.3 Multiple Variants in One Test Run — Resolved

The core use case (§1.2) involves comparing variants. Running the same test against five variants means five test runs, each with a different orchestrator in the catalogue.

**Decision: manual swap.** The test author replaces `catalog/.../orchestrator.md` between runs. Simple, interactive, no tooling needed. Parallelisation is achievable via workspace copies — duplicate the catalogue, put a different variant in each, run simultaneously. Not elegant, but variant comparison is an infrequent interactive activity, not a hot path.

### 7.4 Stub Agents — Resolved

**Decision: stubs live in the test catalogue.** Placeholder stub agent definitions live at `catalog/Subagents/TestStubs/<name>.md` within the test catalogue. This lets the deploy tool's `deploy` subcommand resolve all agents referenced by the test workflow in a single call — no separate `--source` rendering needed per stub.

Stub files are placeholders whose content no model ever reads. All actual stub behaviour comes from the stub registry (`.stubs.json`). This means the existing `stub_agents` field in `.test.yaml` becomes unnecessary for catalogue-deployed tests — the deploy tool handles stub agent rendering as part of the full deployment.

The `stub_agents` mechanism remains available for edge cases or subagent-layer tests that don't use the test catalogue path.

---

## 8. Deploy Tool Dependency

AgentTest uses the deploy tool as a subprocess, through the `domain.AgentDeployer` port. This is a binary dependency, not a library import — the harness isolation boundary forbids importing `mosaic-deploy` directly.

### 8.1 Primary Interface: `deploy` Subcommand

The `deploy` subcommand deploys an orchestrator and all agents referenced by the selected workflows into a workspace in a single call: one call produces a fully-wired sandbox with the orchestrator and all its stub collaborators. The port passes `--catalog-folder`, `--workspace`, `--workflows`, `--harness` and `--output json`, and preflight uses `--dry-run`.

### 8.2 Secondary Interface: `render` Subcommand

The `render` subcommand (single-agent rendering) serves tests declaring `stub_agents`: subagent-layer tests, rendering from an arbitrary source path, or any test that needs an agent not covered by the workflow-driven deployment.

---

## 9. Concurrent Execution Model

### 9.1 What the Bound Governs

Tests run one at a time in declared plan order. For each test, one warm-up run goes alone, and the test's remaining repetitions then run in parallel. `MaxConcurrentRuns` limits how many of them run at the same time. The next test starts only when the current one has no repetitions left to do.

The warm-up run exists for cost: it fills the provider's prompt cache, which the parallel runs then read. Parallel runs therefore start only after a warm-up run that was not a failed launch (§11.3). A new warm-up run is needed whenever runs start again after an interruption: when a saved suite is continued, after a manual pause and at the end of a block. This applies in the middle of a test too.

The scheduling unit is one repetition of one test. Each unit occupies one slot for its entire lifecycle: sandbox setup, supervised execution, evidence snapshot, and teardown. A slot is not released until teardown completes.

A state-integrity fault is retried once inside the same slot, strictly after the first attempt. A failed launch is not retried in its slot: the repetition goes back to the repetitions to be done (§11.3).

### 9.2 What a Bound of 1 Guarantees

A bound of `1` is the sequential degenerate case: only one attempt is ever in progress at any moment. The suite processes each (test, repetition) pair in declared plan order, one at a time, completing each attempt's full lifecycle before beginning the next. This reproduces the pre-concurrency behaviour exactly and is guaranteed never to create a second sandbox while the first exists.

A bound of `1` therefore guarantees:
- At most one sandbox exists on disk at any moment.
- At most one harness process is running.
- At most one block of interceptor processes is contending on lock files.
- No parallelism of any kind within a suite run.

This is the right choice for inspecting a single run's diagnostic output interactively, for running on a machine with very limited resources, or for comparing against a concurrent run to verify identical behaviour.

### 9.3 How Ordering and Identity Are Preserved Under Concurrency

**Report ordering.** The report is built from the finished repetitions: tests in declared plan order, each test's runs by repetition number. The order in which concurrent runs finish does not affect it.

**Run identity.** Each attempt receives a UUID-based run ID generated at slot-acquisition time, before the slot's lifecycle begins. The run ID is passed through the sandbox name, the subject environment (`MOSAIC_RUN_ID`), the interception pipeline's run-state file, and the evidence snapshot. Every component of one attempt uses the same ID and no other attempt's ID — identity is established before any I/O begins and never shared.

**Evidence isolation.** Each attempt runs in its own sandbox directory, named `<suiteRunID>-<testID>-<runNumber>`. The interception pipeline acquires a lock file inside that sandbox before writing any run-state; the lock is unique to the directory and cannot be acquired by a concurrent attempt. The invocation log, orchestration document, and diagnostic output are all written inside the sandbox, so no concurrent attempt can observe or corrupt them.

---

## 10. Resource Cost of a Chosen Bound

The concurrency bound directly multiplies the resources AgentTest holds simultaneously. This section states what each resource is, how many exist at a given bound, and how sandbox retention changes the figures.

### 10.1 Per-Attempt Resources

Each attempt in flight — one slot of the bound — creates and holds:

| Resource | Description | Approximate size |
|----------|-------------|-----------------|
| **Sandbox directory** | Root directory under `<workspaceRoot>/`; named `<suiteRunID>-<testID>-<runNumber>` | 1 entry in the filesystem; the container for everything below |
| **Deployed agent tree** (`subject/`) | The subject orchestrator and all its stub collaborators, as rendered by the deploy tool into the sandbox's `subject/` subdirectory | Proportional to the catalogue agents referenced by the test — typically a few hundred KB of text files |
| **Relocated harness configuration tree** (`subject/<harness-config-dir>/`) | The harness's own configuration directory (e.g. `.claude/` for `claude-code`), relocated into the sandbox so the harness process sees per-run configuration rather than the user's real configuration | Session transcript tree plus hook files; on an observed live run this was several MB including the transcript |
| **Interception control directory** (`control/`) | The stub registry and parallel-group documents, the run state and its lock, the invocation log, the early-exit sentinel, the plugin marker, the stop file and fault files, and on Claude Code the generated plugin | A few KB per attempt; the invocation log grows with each intercepted dispatch but stays small for typical test suites |
| **Deploy log** | One log file written by the deploy tool subprocess during sandbox setup, capturing the rendering trace for the attempt's agents | Tens of KB per attempt; captured in the run's own log folder outside the sandbox |
| **Diagnostic capture** | The subject process's stdout and stderr, captured to a file by the harness adapter during supervised execution | Tens of KB per attempt for a typical run; grows with the number of dispatches and the verbosity of the subject's output |
| **Harness process** | The harness CLI process (`claude` or equivalent) running the subject agent | One OS process per slot; each process holds its own open file handles and memory for the session |
| **Interceptor processes** | Short-lived processes spawned by the harness for each dispatch, converging on the slot's lock file | Several per dispatch; each answers one call and exits |

### 10.2 Total Resources at a Given Bound N

At a bound of N, at steady state (all N slots occupied):

- **N sandboxes** exist simultaneously on disk.
- **N deployed agent trees** (subject + stubs) occupy disk.
- **N relocated harness configuration trees** occupy disk, each potentially several MB.
- **N diagnostic capture files** are being written simultaneously.
- **N deploy logs** were written during setup (one per attempt, not N simultaneously — setup is sequential within a slot, so they are written one per slot start, not all at once at the same instant).
- **N harness processes** run simultaneously.
- Up to **N × (dispatches per turn)** interceptor processes may overlap, each short-lived.

All of these are released when a slot completes teardown. Teardown always runs, so resources do not accumulate beyond the bound under normal operation.

### 10.3 Multiplication Under Sandbox Retention

When retention is set to `OnFailure` or `Always`, teardown deliberately skips sandbox removal for the matching runs. This breaks the resource-release guarantee:

- With `Always`: every completed attempt leaves its sandbox, deployed agent tree, harness configuration tree, diagnostic capture, and invocation log on disk permanently until the user deletes them manually. A suite of T tests × R repetitions at bound N retains T × R complete sandboxes after the suite run ends. For a suite with 2 tests × 50 repetitions, this is 100 retained sandboxes, each potentially several MB.
- With `OnFailure`: only failing runs retain their sandboxes. The number of retained sandboxes equals the number of failing attempts, which depends on the subject's behaviour.

The deploy log is written outside the sandbox (in the log store) and is not subject to sandbox retention policy — it persists regardless of the retention setting until the user clears the log store.

**Practical consequence:** Do not set `Always` retention for large-repetition suite runs without first estimating the total disk footprint. For a typical suite with a moderate harness configuration tree (a few MB per sandbox), a 50-repetition suite with `Always` retention can easily retain several hundred MB of sandboxes. `OnFailure` is the practical default for diagnostic workflows: it retains evidence exactly where it is needed and discards the rest.

---

## 11. Saved Suites

Usage limits of a harness or model subscription can be smaller than one suite, and they reset in windows of hours or days. A suite execution is therefore kept on disk and can be done in as many sittings as needed. The remaining quota is not known, and nothing here depends on knowing it.

### 11.1 Terms

- **Run:** one execution of one test.
- **Repetition:** one planned result of one test. It normally takes one run, and one more for each failed launch.
- **Saved suite:** the on-disk state of one suite execution, from which it is continued and reported.
- **Failed launch:** a run that gives no evidence about the subject because the harness did not start or ended with an error, whatever the cause.
- **Block:** a period in which every run fails to launch, for example because a usage limit is used up.

### 11.2 Saving and Continuing

Each finished repetition is written to the saved suite as soon as it finishes. A crash or a closed tool loses only the runs in progress. The report is built from the saved suite, so one suite execution gives one report however many sittings it took. When several suites are queued, each has its own saved suite, including those that have not started.

Continuing runs only the repetitions that are not done, with the saved suite's own settings. Results from different subjects are never mixed:

| Difference from the saved suite | Effect |
|---|---|
| Orchestrator content, model or harness | Continuing is refused, with the reason |
| A test was added or removed, a repetition count changed, or the suite no longer passes pre-flight | Continuing is refused, with the reason |
| A test: its version, or the content of its definition, stubs, fixtures or test workflow | Only that test starts over. The user sees the affected tests and repetitions and confirms before any result is dropped |
| Harness version | None. The report lists every version used |

Test content is compared as well as the version, because a test can be edited without raising its version.

The subject is also checked while a session runs: when runs start again after a pause, and before each try of a block. If its content changed, the session ends with the suite unfinished.

When the user stops a session, the runs in progress can be left to finish, so that what they have already cost is not lost.

### 11.3 Failed Launches

A failed launch is not a test result. It is in no report and does not affect the pass rate; its repetition stays to be done. Such repetitions are done before the suite moves on to the next test, while that test's prompt cache is still warm.

A failed launch is recognised by how the harness ended, before the observed-model check (§6.7) is applied. A run that timed out while the harness's structured output shows it was in provider retries is also a failed launch. Any other timeout is a `TIMEOUT` result.

The tool does not try to tell a usage limit from other causes. Harness messages and error fields differ between harnesses and versions, and the reaction would be the same.

The raw output, error output and exit code of failed launches and timed-out runs are kept for diagnosis.

### 11.4 Blocks

Several failed launches in a row (default 5) are a block, whichever tests they belong to. The tool stops starting runs and lets those in progress finish. It then tries one run at a time after 1, 5 and 15 minutes, and after that every 30 minutes. The short first waits are for brief outages, the long ones for usage limits.

The tried run is the next repetition to be done, so it warms the cache of the test that continues. When it is not a failed launch, it counts as a normal repetition and as the warm-up run, and the suite continues. After 15 failed tries, a little over 6 hours and so longer than a 5-hour limit window, the session stops and the saved suite can be continued by hand.

The number of failed launches that starts a block, the longest wait and the number of tries are run settings. During a block the frontend shows the harness's error message, the time of the next try and the tries left, and the user can try at once or stop.

### 11.5 Left Out on Purpose

- **Budget caps.** The size of the limit is unknown, and runs differ too much in cost for a run count to stand in for it.
- **Scheduled starts.** Retrying during a block reacts to the real reset; a fixed time would be a guess.
- **Spreading repetitions over all tests in turn.** It would give an earlier overview at the price of a new cache warm-up for every switch between tests.

---

## Related Documents

- `Tools/AgentTest/docs/LaunchGuide.md` — where to run the binary from, what to stage beside it, the frontend selection rules, configuration overrides, and a worked example of the "wrong launch location" pre-flight failure
