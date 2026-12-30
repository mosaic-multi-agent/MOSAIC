# Unreleased

## Tools

### Deploy v1.16.0
#### Breaking changes
- **External harness modules must speak protocol 3.0.** Modules written for protocol 2.0 are refused. See `Tools/Deployment/docs/external-protocol.md`
- **The reference module has a new id, `opencode-external`.** It reads `HarnessInjections.md` and `HarnessInjectionsOrchestrator.md` from the folder of its own executable, so copy both there. Deploy no longer sets `MOSAIC_ROOT` for modules
- **A module needs an id of its own** and cannot replace a built-in harness, a descriptor-only harness or another module
#### Changes
- **A module supplies everything harness-specific**: its description, injections and their versions, tool mapping, frontmatter, paths and hook plans. It needs no `harness.yaml`, and `tool_destinations` entries for it are ignored with a warning
- **A failed module request fails the run** with the module's message, and nothing is written. Artifacts the module does not support are skipped and listed
- **Paths a module returns must lie inside the folders it declares**
- **A module that cannot be used stays in the harness list** with the reason, and an unknown harness id names these modules
- **A module can report tool notices**, shown in the plan and the TODO file

### Runner v1.17.3
#### Bugfixes
- **The re-dispatch for a missing human approval asks only for the review.** It repeated the original request, so the agent redid its whole task. It now lists only the unapproved output artifacts. A resumed run still reruns the step's normal task with its original inputs

### Runner v1.17.2
#### Changes
- **The response the Runner logs itself keeps `status_reason_codes`.** This applies to OpenCode and OpenCode V2 when the logging plugin did not record the end of an invocation. The Runner's dispatch log carries the field too. Routing is unaffected
- **Windows: Ctrl+C reaches only the Runner,** which then stops the running agent itself

### LogAnalyzer v1.10.0
#### Changes
- **Runs can have a display name.** Set it when exporting one run (in the TUI, or `export --run ID --name TEXT`). The TUI, the text report, the JSON report and the findings file show it. A name is part of a shared digest
- **Digest version 1.7.0** adds the optional `display_name` of a run
- **Behaviour change: exporting one run onto a digest that already holds it together with other runs now updates that run** and keeps the others, when forced or confirmed. Before, the file was replaced by the single run. Any other existing file is still replaced as a whole
- **Runs can be selected** (`space`) to limit Across runs to them
- **Across runs shows the status outcomes per agent type,** with percentages
- **Run groups and a group comparison** (`g`): statuses with their spread among runs, tokens, cost, likely rework, models and reason codes per agent type
- **CSV export** (`x`) with one row per subagent dispatch

### LogAnalyzer v1.9.0
#### Changes
- **A provider can state its own cache-write durations** in `pricing.yaml` (`cache_write_durations`, `assumed_cache_write_duration` and, per model, `cache_write_rates`), for providers that do not bill 5-minute and 1-hour writes
- **The shipped OpenAI entries use 30 minutes and 12 hours**, with 30 minutes assumed. Rates are unchanged; OpenAI writes logged without a duration are now labelled `30m` instead of `5m`
- **A harness set to `1h` in `default_cache_write_tier` no longer applies to the shipped OpenAI entries.** Their writes without a duration are priced at the 30-minute rate, so they cost less than before
- **Your own OpenAI entries with `cache_write_5m` and `cache_write_1h` still price as before,** and now show the finding `old_form_cache_write_price`, which suggests rewriting them
- **Some runs are now marked partial.** Cache writes of a duration the price entry has no rate for (such as OpenAI writes logged with a 5m/1h split), or without a duration when the provider has no assumed one, are unpriced, and every total that contains them says so

### LogAnalyzer v1.8.1
#### Bugfixes
- **Messages Claude Code writes itself after a failed API call (model `<synthetic>`) are no longer counted as model calls.** They caused an unpriced model, incomplete costs, extra calls, a final context of 0 and false compactions or capture gaps. Existing logs are now reported correctly, and AgentTest's model check no longer sees them

### LogAnalyzer v1.8.0
#### Changes
- **Status reason codes are read from agent responses** and shown with the status of a single dispatch on the Session screen and in the detail lines under the Timeline chart
- **By status counts the reason codes under each status**, for the whole run and per agent type: the number of dispatches with each code, and with badly formatted or unknown codes
- **By status no longer has a flags column.** Incomplete cost is still marked in the cost cell
- **By status and Across runs have a reasons page (`v`):** a tree of reasons with returns, their cost and the cost of the likely rework after them, a detail view per reason, and counts of returns without a code, badly formatted values and unknown codes
- **`report --format json` carries the same information** per run and across runs, as added keys
- **Digest format 1.6.0** keeps the codes, and of badly formatted values only their number. Digests from earlier versions open with unknown codes

### AgentTest v2.2.0
#### Changes
- **The order of the repetition settings changed.** The count is now the first one stated of: your value (`--repetitions` or the TUI), the test's line in the suite file, the suite-wide count, the test's own count; otherwise 1. Before, the test's own count won over the suite. All other settings are unchanged. A saved suite whose counts change through this cannot be continued
- **The Repetitions screen's input holds only your own value.** The defaults of all selected suites are listed separately, a suite with different counts as a range. Enter with nothing entered keeps each suite's defaults; a value applies to all selected suites and can be erased later
- **A held reply can wait for several dispatches** (`release_when` with a list), all started or all finished
- **The internal summary has two new sections:** tests with results from different test versions, and the AgentTest version of each report
- **The tests `mixed-dependencies`, `eight-domains` and `parallel-at-two-levels` no longer depend on the start order of parallel dispatches** (test version 2)
#### Bugfixes
- **A busy machine no longer makes runs fail.** A short file conflict on the plugin marker is no fault, and waiting for the run-state lock lasts longer under load. A stuck lock is still reported
- **A lock is no longer taken over from a process that has just acquired it**
- **Claude Code's `<synthetic>` log entries no longer make a run `MODEL UNVERIFIED`** (needs LogAnalyzer v1.8.1)

### AgentTest v2.1.1
#### Bugfixes
- **Stub files no longer land in the orchestrator's current directory** after it changed directory, for example with a bash `cd`
- **An unknown subject folder is now a tool failure.** The run shows as an infrastructure failure, not as a failure of the subject

### AgentTest v2.1.0
#### Changes
- **A suite can be stopped and continued later, also after a crash.** Each finished repetition is saved at once. Use **Saved Suites** in the TUI, or `list`, `continue`, `report` and `delete`
- **If a test changed, only that test starts over,** also in a finished suite. Storing the new report replaces the old one
- **Failed launches are run again and left out of the report,** for example at a usage limit. After 5 in a row the suite waits, tries single runs and continues by itself. The limits are settings
- **Parallel runs start only after a successful warm-up run,** also after continuing, a pause or such a wait
- **Unfinished suites can produce a partial report,** which `store` refuses. On the command line they exit with code 5
#### Bugfixes
- **An orchestrator that never starts a dispatch another reply waits for now fails with `REPLY_HELD` even if Claude Code gives up waiting first.** Such a run was excluded as a tool error, so pass rates could be too high
- **Summaries sort orchestrator versions by number.** 8.2.2 counted as newer than 8.10.0, so the regression check could compare them the wrong way round
- `store` no longer refuses a whole report because one run did not start

### AgentTest v2.0.0
#### Breaking changes
- **`subject.workflows` is required in every test definition.** `[]` means none; an absent or `null` field is a parse error
- **Settings of the old echo stubs are removed:** delete `echo_fidelity` from suites and drop the `--stub-model` flag. Stubs no longer call a model
- **`on_unmatched: "passthrough"` is rejected,** because it lets a real subagent run. Use `halt` or `generic-response`
- **OpenCode V1 is no longer supported.** AgentTest runs on Claude Code and OpenCode V2
#### Changes
- **Stub replies are delivered directly by the harness** instead of being echoed by a stub model, so the orchestrator gets them exactly as written
- **A stub can be chosen by artifact** (`match.input_artifact` / `match.output_artifact`), so parallel dispatches of the same agent can get different replies
- **A stub can hold its reply** until another dispatch has started or finished (`release_when`), which fixes the order in which parallel dispatches finish
- **Parallel steps accept correct follow-up dispatches:** the orchestrator may continue as soon as one member of a parallel group is done
- **Runs that did not start and tool errors are reported as such,** with their causes, instead of as `MODEL UNVERIFIED`. The report has a new model verdict for them, `NO_MODEL_RESULT`
#### Bugfixes
- On OpenCode V2, events before the first dispatch are logged in the test's run instead of `unknown-run`

## Hooks

### mosaic-logger v1.13.1
#### Changes
- **Claude Code: the folder and ID of a running agent can change.** When several copies of one agent are waiting to start, a started agent is first logged under a placeholder ID. It moves to its real ID once Claude Code's link between the agent and its dispatch can be read, normally at the latest when the agent finishes
#### Bugfixes
- **Claude Code: parallel copies of one agent no longer swap logs.** With only one copy waiting, its ID is used from the start and checked against the link later
- **A placeholder ID remains when Claude Code gives no link information or the session is cut off.** It also remains when an agent turns out to have been logged under another dispatch's ID and its own dispatch was never recorded; that prompt is then removed from its log. LogAnalyzer may report `instance_prompt_mismatch` for placeholder IDs
- Logs already written are not repaired

### mosaic-logger v1.13.0
#### Changes
- **OpenCode V2: a native session uses a valid `MOSAIC_RUN_ID` as its run** until a MOSAIC dispatch names one. Without the variable nothing changes
#### Bugfixes
- OpenCode V2: the harness's wrapper around replies of background subagents is no longer logged as part of the reply

## Orchestration System
- **Communication Protocol v1.14** (from v1.13): subagents can return the optional field `status_reason_codes`, which lists why they returned their status, for example `tests.false_green`. The codes are for statistics only and never affect routing

## Catalog
- **Subagents report status reason codes.** Every subagent except `orchestration-review` has default codes in its new `StatusReasonCodes` project region, which you can edit or replace. LogAnalyzer v1.8.0 shows them

# 0.8.2 (2026-12-10)

> **To upgrade:**
> - Run `Update workspace` with Deploy v1.15.1 to get the updated agents, workflows and orchestrators. On Claude Code, it also gives skill-declaring subagents the `Skill` tool.
> - New project regions: `StageSizeLimit` (planner-audit), `CommentStyle` (audit-to-pull-request), `PlatformConventions` (pull-request-comment-interface), `SeverityDefinitions` (architecture-, contracts-, implementation- and tests-audit) and `VerdictThresholds` (audit-review). A deployment that already has a custom region of the same name in that agent must rename it before updating.
> - Azure DevOps users of the PR workflows: the leading-`/` rule for inline comment paths is no longer in the catalog. Fill the new `PlatformConventions` region of `pull-request-comment-interface` in the same update, or comments are posted detached from their files. A prepared text is attached [here](https://github.com/user-attachments/files/35935534/ADO-PlatformInjections.md).

## Tools

### Runner v1.17.1
#### Bugfixes
- **A pending in-run manual dispatch request (`m`) takes over the next agent retry** (after PARTIALLY_DONE, E501 or HARNESS_ERROR, including the raw-text bypass) instead of waiting until all retries are done. Schedule-defect and HITL repair re-dispatches still run first. Esc at the dialogue's first step cancels the request and the retry runs as before. With no routing consultant configured, a harness error with a request pending opens the dialogue instead of ending the run

### Deploy v1.15.1
#### Changes
- **Claude Code subagents that declare the `skill` tool get `Skill`** in their deployed `tools:`, so they can invoke skills. `Update workspace` adds it to existing deployments: every Claude Code agent is rewritten once (agents without `skill` only get new version stamps), project regions are kept. `Transform harness` from Claude Code gives skill access only to agents whose deployed tools include `Skill`, so update before transforming
- **An agent id claimed by more than one deployed file skips that agent instead of failing the run.** All the conflicting files are left untouched, a "Skipped files" TODO entry names them and how to resolve it, and the run ends as `completed-with-skips` (exit code 2 instead of 1)
- **Skip reasons say what is wrong with the file and what decided the skip** (your choice, `--conflict skip`, a closed prompt, a non-interactive run, a dry run, or Deploy itself). A skip is no longer reported as your choice when nobody was asked. Each skipped file gets exactly one TODO entry
#### Bugfixes
- A file counts as an agent's deployed copy only when a MOSAIC deploy stamp or a manifest record corroborates it. A file that merely shares an agent's id is left alone and warned about
- A hand-made file at an agent's file name goes through the conflict question instead of being overwritten
- Workflow update no longer drops a needed agent silently: an undeployed agent the workflows reference is logged with the reason and gets a TODO entry. Agents already current are kept, not rewritten
- Prompts and dry-run output name the file actually on disk, and dry runs print the same warnings as the real run
- An edit inside a workflow kept as deployed is no longer reported as edited Deploy-owned content. Workspaces deployed with Deploy 1.14.0 or earlier may see the message once. "Edited locally" reasons name the innermost changed region
- `tool_destinations` in `user-config.yaml` saves `names` as a block list on every save path; flow-style lists still load
- The "Which MCP server provides X?" transform question says which part of each option is the server and which the tool

### LogAnalyzer v1.7.1
#### Bugfixes
- **`missing_model` and `missing_token_usage` are no longer raised when the model and token usage are logged in `usage_record` events** (e.g. OpenCode runs driven by the Runner). Costs and totals are unchanged

## Catalog
Workflow changes are described in each workflow's own changelog.

- **Workflows:** `brownfield-pr-audit` (v4.6), `brownfield-pr-fix` (v1.5), `brownfield-system-audit` (v2.0, description only); new: `workflow-build` (v2.0), `workflow-audit` (v2.0)
- **New subagents:** `pr-response-dedup` (v4.3.0), `pr-thread-closure` (v1.0.0), and for the MOSAIC utility workflows `workflow-requirements` (v2.1.0), `workflow-requirements-review` (v2.0.0), `workflow-designer` (v2.0.0), `workflow-review` (v1.5.0), `workflow-verification` (v2.0.0), `subagent-author` (v2.0.0), `subagent-review` (v1.4.0), `workflow-audit-scope` (v2.0.0), `workflow-audit-planner` (v2.0.0), `workflow-audit-plan-review` (v1.0.0), `workflow-file-audit` (v1.2.0), `subagent-file-audit` (v1.2.0), `workflow-audit-review` (v1.1.0), `workflow-audit-merger` (v1.1.0), `workflow-audit-seed-writer` (v1.2.0)
- **Updated subagents:** `architecture-audit` (v4.3.2), `contracts-audit` (v4.3.2), `implementation-audit` (v4.8.2), `tests-audit` (v4.8.2), `audit-review` (v3.10.2), `audit-response-merger` (v5.1.2), `audit-to-pull-request` (v6.3.0), `pull-request-comment-interface` (v3.3.0), `fix-to-pr-response` (v1.2.0), `response-merger` (v1.2.0), `approval-presenter` (v1.4.0), `planner-audit` (v6.3.1), `pr-requirements-analyzer` (v3.2.1), `codebase-research` (v4.7.1)
- **Orchestrators and injections:** `orchestrator` (v8.10.0), `orchestrator-script` (v3.10.0), Claude Code orchestrator injection (v1.4.0): the skills-path workaround is removed, now that Claude Code subagents can invoke skills
- **Utility agents:** `subagent-creator` (v3.6.0), `workflow-creator` (v2.5.0), `injections-helper` (v1.3.0), `mosaic-architect` (v1.5.1), `mosaic-helper` (v1.2.1): the architect and helper point to the `workflow-build` and `workflow-audit` workflows as an alternative to the creators
- **Skills:** `git-read-commands` (v1.1.0), `pr-scope-filtering` (v1.1.0); new: `mosaic-subagent-authoring` (v1.0.1), `mosaic-workflow-design` (v1.0.1)
- **Standalone agents:** new `skill-creator` (v1.0.0)

# 0.8.1 (2026-11-24)

## Tools

### Runner v1.17.0
#### Bugfixes
- **Fatal failures and panics are no longer silent.** The message stays on screen, a TUI waits for Enter, and a failure file is written next to the executable.

### Deploy v1.14.0
#### Changes
- **Promoted agents in a non-default catalog layer get an id of at least 1000** (the larger of 1000 and the highest id + 1), in CLI and TUI promote. The default catalog keeps highest id + 1, and replaced agents keep their ids. Agents promoted earlier keep their ids too: give any below 1000 an id of 1000 or more yourself, because a later default catalog agent can take the same id and Deploy then refuses to load the stack
#### Bugfixes
- **Fatal failures and panics are no longer silent.** The message stays on screen, a TUI waits for Enter, and a failure file is written next to the executable.

### LogAnalyzer v1.7.0
#### Bugfixes
- **Fatal failures and panics are no longer silent.** The message stays on screen, a TUI waits for Enter, and a failure file is written into the global folder.
- A TUI that cannot run is reported instead of exiting silently

### AgentTest v1.3.2
#### Changes
- Rebuilt with the updated shared harness package; no change in behaviour

## Catalog
- **Restored** the workflows `implementation-only` and `brownfield-research-only`, removed in 0.8.0 but reported as in use by users. Workspaces that kept their deployed copies can select them again and get catalog updates
- **implementation-only** (v4.1): test-runner reads `Plan.md`, so it no longer asks for its scope on every run.

# 0.8.0 (2026-11-22)

> **To upgrade:**
> - Run `Update workspace` to get the updated agents, workflows, orchestrators and `mosaic-logger` hook.
> - Five unused workflows and two agents were removed (see Catalog). `Update workspace` keeps your deployed copies and warns about each.
> - External harness modules must use module protocol `2.0`.

## Tools

### Runner v1.16.0
#### Changes
- **Codex and OpenCode V2 are Runner harnesses (experimental).** Experimental harnesses are marked in the TUI pickers, and the CLI warns about them at start and resume.
  - Codex runs only through `mosaic-run`; native orchestration inside Codex is not supported. Codex runs have no per-invocation MOSAIC log, so LogAnalyzer cannot analyse them
- **No-output watchdog for OpenCode V2.** An invocation without human-in-the-loop that writes no output for 10 minutes ends as a harness error. Set the limit with `--no-output-timeout` (`0` disables) or in the TUI run configuration
- **The Runner log shows subagent output live**, and a killed invocation leaves its stdout, stderr and the reason it ended there
- **The progress-screen step list scrolls** (Up/Down, PgUp/PgDn, Home/End)
- **The seed input screen marks a required seed** and asks for confirmation before starting without it
- **Esc cancels an in-run manual dispatch request** (`m`)
#### Bugfixes
- After a resume, a reviewer's loop-back to a creator includes the reviewer's report, and a creator sent back to revise receives its own earlier output
- Resuming no longer overwrites the start of the Runner log
- The activity panel stays visible on long runs
- The help bar shows `x force-stop` while standing guidance is active

### Deploy v1.13.0
#### Changes
- **Codex and OpenCode V2 are Deploy harnesses (experimental).** Experimental harnesses are marked in the pickers, and every writing command prints why they are experimental.
- **A workspace holds either OpenCode or OpenCode V2**, not both. `Transform harness` moves a workspace between them in either direction
- **The TUI starts at the mode screen**, and Esc goes back one screen. Update workspace, Change workflows and Transform harness offer only the harnesses the workspace holds
- **Batch promote in the TUI.** Select several agents from a folder. Questions shared by the batch are asked once, an agent already in the catalog can be replaced or skipped, and one failing agent does not stop the batch. The CLI `promote` stays single-file
- **Promote keeps project regions**, including nested ones. The TUI asks whether to keep or empty them; the CLI has `--empty-project-regions`. Custom regions are removed and reported
- **The custom tool question takes a comma-separated list** of `server` and `server/tool` entries, and offers to save the answer to `tool_destinations` in `user-config.yaml`
- **Claude Code subagents no longer get `AskUserQuestion`**, which Claude Code does not support for subagents. One you add by hand is kept
- "Update workflows" is renamed "Change workflows" in the TUI; the CLI command is still `workflows`
- Missing `user-config.yaml` and `tool-config.yaml` are created from the templates
- External harness modules must use module protocol `2.0`
#### Bugfixes
- Redeploying over an existing agent keeps your edited regions
- Promote no longer writes empty tier, tier rationale and required skills
- `promote --overwrite` keeps the replaced agent's numeric id and no longer leaves two agents with the same key
- A custom tool you gave a server name is no longer reported as unmapped
- Saving `user-config.yaml` keeps your comments and indentation
- Long lists no longer overflow the TUI
- With `--output json`, stdout holds only the JSON document

### LogAnalyzer v1.6.0
#### Changes
- **OpenCode V2 is a LogAnalyzer harness (experimental)**
- **The runs list has a summary head** with run count, period, total cost and tokens, and per-run average and median cost and duration plus p90 cost. A new `started` column shows when each run started
- **New findings overlay (`f`)** lists every kind of finding with its severity, count and effect on the figures; `e` exports them. New findings report log-integrity problems, such as invocations that cannot be tied to a dispatch
- **`*.digest.json` files in the working directory are loaded by default**, together with `OrchestrationLogs/`
- **"Cache hit" is redefined** as cache reads over the previous call's context, so perfect caching reads 100 %. Figures differ from earlier versions
- **Tool context growth counts only the tool result** and is titled "result growth"
#### Bugfixes
- Per-actor figures no longer mix sessions; a smaller context in a new session is no longer counted as a compaction

### AgentTest v1.3.1
#### Changes
- **OpenCode V2 is supported (experimental)**
#### Bugfixes
- `diag.log` shows the subject's output live and keeps the output of a killed subject

## Hooks

### mosaic-logger v1.12.0
#### Changes
- **OpenCode V2 plugin (experimental).**
#### Bugfixes
- Claude Code, GHCP CLI and VS Code GHCP log each agent invocation under its own instance id, so parallel dispatches are no longer mixed up
- An invocation that cannot be matched to a dispatch gets its own folder instead of a shared `unknown-agent` folder
- Usage is no longer logged twice when an agent's lifecycle fires again
- Logs already written are not repaired

## Catalog
- **Removed** the unused workflows `quick-fix`, `implementation-only`, `brownfield-research-only`, `kb-verification-human` and `kb-correction`, and the agents `verification-questions-preparer` and `verification-answer-validator`.
- **kb-generation-branched** (v0.2, experimental, new): generates a KB with its top-level branches in parallel and merges duplicates across branches afterwards. Not runnable by the Runner
- **kb-generation** (v2.2) and **hw-schema-kb-generation** (v1.1): iterations run one at a time, because parallel iterations lost writes to shared artifacts. Not runnable by the Runner's auto modes. Corrections found in the correction pass are now recorded instead of lost
- **knowledge-base-duplicate-merger** (v1.0.2, new): merges KB documents that different branches wrote on the same topic
- **knowledge-base-generator** (v4.1.0), **knowledge-base-flag-sorter** (v3.5.0) and **knowledge-base-index-assembler** (v2.3.0): support branched generation
- **TDD scaffolding is done reliably at RED phase.** **test-writer-tdd** (v5.4.0) creates behavior-free scaffolding for everything its tests reference, so the tests compile; scaffolding never returns default values that could give a false green. **implementation-tdd** (v4.2.2) fills the scaffolded bodies. Also **lean-tdd** skill (v1.3.0), **planner-tdd-soft** (v7.7.0) and **plan-review** (v5.6.0)
- **Project templates can no longer break core mechanisms.** Sections and IDs that other agents and the orchestrator depend on are always written, whatever `OutputArtifactTemplate` says: **contracts-designer** (v4.5.0), **contracts-review** (v4.6.0), **planner-tdd-soft** (v7.7.0), **plan-review** (v5.6.0), **planner-audit** (v5.4.0), **test-case-review** (v1.2.0) and **requirements-testability-review** (v1.2.0). planner-tdd-soft also writes new stages with `HITL` `FALSE`; only you set `TRUE`
- **requirements-refinement** (v3.5.0): asks for the depth first and words its questions for whoever decides at that depth
- **orchestrator** (v8.5.0): picks up iterations added to a block while it runs, dispatches only agents of its workflow, asks the user when the run log does not explain an error, and edits `Orchestration.md` only with its file tools
- **orchestrator-script** (v3.5.1): writes its Workflow Notes row with the file edit tool
- **workflow-creator** (v2.2.0): dispatches only the subagent creator
- **test-runner** (v3.3.1): runs the whole test suite unless the task names specific tests. Failures you accept, in the requirements or the new `AcceptedFailures` region, are reported separately and don't count as findings. New `TestCommands` project region
- **brownfield-tdd** (v4.1): test-runner reads `Requirements.md` and `Plan.md`; requirements-refinement's open questions go back to codebase-research
- **brownfield-tdd-build-verified** (v3.1): requirements-refinement's open questions go back to codebase-research
- **brownfield-pr-fix** (v1.3): contracts design phase added, as in brownfield-tdd; test-runner reads `Requirements.md` and `Plan.md`

# 0.7.5 (2026-11-11)

> **To upgrade:**
> - Run `Update workspace`. Runner v1.12.0 needs the matching `orchestrator-script` to repair a damaged run.
> - Deploy v1.7.0 writes manifest schema 2, which older Deploy builds refuse. Use v1.7.0 or newer on every machine that touches the workspace. The old manifest is converted on the first run. That first run may ask about some conflicts once, and may report manifest entries it dropped.
> - Claude Code works in the Runner again. Every agent the Runner runs must declare a `model:`, and on Claude Code its `name:` must match the agent id. Otherwise the run is refused at start.

## Tools

### Runner v1.12.0
#### Changes
- **Claude Code is enabled again.** Agents run by name (`claude -p --agent <name>`), so their own `model:` and `tools:` apply. Before, they ran on your default Claude Code model with every built-in tool. The run-scoped copy `.claude/agents-runner-{run_id}/` is gone; a leftover one is safe to delete
- At run start, an agent without a `model:` is refused on every harness. On Claude Code, an agent whose `name:` differs from its id is also refused
- Agent files are not frozen during a run. An edit takes effect at the agent's next invocation, as in native orchestration
- A damaged `Orchestration.md` is detected on every read (broken tables, bad `Seq` or `Agent` cells, a `last_agent` with no log row) and is never written back. The orchestrator repairs it in a routing consultation. The Runner checks the repair, allows at most 2 attempts, and otherwise stops the run
- A last-good copy of the artifact is kept in `RunnerLogs/{run_id}/`. A damaged run stays listed and resumable, marked damaged; damaged frontmatter is recovered from the last-good copy

### Deploy v1.7.0
#### Changes
- One manifest holds several harnesses (schema 2): every entry names its harness, and each harness has its own section under `harnesses:`, identified by `harness_id`. The single `harness_id` at the top of the file is gone
- Every action first removes entries whose files are gone and lists them in the plan, the dry-run output and the transform output
- Hook files are recorded one by one. An edited hook file, or an edit outside the project and custom regions of an agent, is shown as an update and backed up before it is overwritten
- The plan lists every reason for an action and says when a file is backed up
- GHCP agents recorded as `X.md` move to `X.agent.md`, with backups, during normal deploys and updates
- MCP tools are written in the target harness's own naming, including when you enter a custom tool's server name. `Transform harness` converts them to the new harness, keeps tool denies where the target supports them, and asks you which server a tool belongs to when an OpenCode name is ambiguous
- On update, built-in tools follow the catalog and tools you added are kept
#### Bugfixes
- Deploying one harness no longer changes the entries of another harness in the same workspace
- Local edits to hooks and to agent content that Deploy manages are no longer overwritten without a backup

### AgentTest v1.2.2
#### Changes
- Every subject is launched by name. A test file with `subject.invocation_kind` is rejected
- A subject whose definition is not in the harness's agents directory, or whose `name:` differs from its id, is reported as a setup error

## Catalog
- **mosaic-test-creator** (v1.1.1): test templates no longer write `invocation_kind`

# 0.7.4 (2026-11-08)

> **To upgrade:** run `Update workspace` to get the updated `orchestrator-script` and `mosaic-logger` hook. Runner v1.11.1 needs `orchestrator-script` v3.5.0.

## Tools

### Deploy v1.6.1
#### Changes
- `--version` prints the tool version
- `Update workspace` and `Update workflows` keep deployed custom workflows that the catalog does not supply, instead of removing them. They are not updated or validated, and the run warns about each one. In `Update workflows` they appear unchecked as `not in catalog; deployed only`; tick the ones to keep, or name them with `--workflows`
- An orchestrator file with extra content on a workflow tag line now fails its update without writing anything

### Runner v1.11.1
#### Changes
- `--version` prints the tool version
- Human-in-the-loop dispatches have their own timeout, `--hitl-timeout` (default 4h); `--timeout` (default 30m) covers the rest
- The progress screen shows the live activity of the running invocation (`l` toggles it): model, context size, current tool or quiet time, and at the end elapsed time and cost (Claude Code and OpenCode)
- `x` force-stops the running invocation. Timeouts and force stops kill its whole process tree (AgentTest timeouts too)
- The manual routing dialogue can hand the decision to the orchestrator, with an optional one-off message
- An invocation without a usable response (timeout, crash, unparseable output, GHCP session errors) is recorded as `HARNESS_ERROR` instead of `BLOCKED`/`E501`, and a missing infrastructure agent as `CONFIG_ERROR`. `HARNESS_ERROR` is retried up to 3 times in auto modes before the orchestrator is consulted, and a resume re-runs it
#### Bugfixes
- Resuming re-dispatches an interrupted or force-stopped attempt instead of routing on its recorded status

#### Known issues
- Runner does not pick correct model for Claude Code (it never did, same issue applies to all previous versions as well). Will be fixed in next version very soon. Claude Code is disabled in this version.

### LogAnalyzer v1.2.2
#### Changes
- `--version` prints the tool version
- The Runs screen title shows the version

### AgentTest v1.2.1
#### Changes
- `--version` prints the tool version

## Hooks

### mosaic-logger v1.11.1
#### Bugfixes
- Claude Code under Runner now logs subagent prompts, and orchestrator sessions log user turns

## Catalog
- **orchestrator-script** (v3.5.0): supports `HARNESS_ERROR`, `CONFIG_ERROR` and the user message from the routing dialogue; asks the user instead of stopping when it cannot decide and an ask tool is available

# 0.7.3 (2026-11-02)

> **To upgrade:** run `Update workspace` to get the new orchestrator region, the updated agents and the updated `mosaic-logger` hook.
>
> - `brownfield-pr-fix` needs the new `pr_details_read` tool mapped, or it stops at retrieval.
> - `Transform harness` now works on a whole workspace (`--workspace` on the CLI). Single agent files and folders of agent files are no longer accepted.

## Tools

### Deploy v1.5.1
#### Changes
- `Transform harness` now moves a whole deployment (agents, skills and hooks) to another harness. The plan is shown and you confirm it before anything is written, and existing files are skipped by default (`--overwrite` on the CLI replaces them)
- `Transform harness` keeps your customizations and the deployed agent versions as they are, and never upgrades anything; use `Update workspace` for that. Tool names and harness-specific content come from the target harness. An agent whose model cannot be resolved is reported so you can set one
- `Transform harness` between the two GHCP targets replaces the source deployment. The plan lists what is removed or replaced, those files are backed up under `.mosaic/backups/`, and a failure leaves the workspace unchanged
- The two GHCP targets are now named "GHCP CLI / VS Code GHCP Copilot" (`ghcp-cli`) and "VS Code GHCP Local" (`vscode-ghcp`) everywhere; the IDs are unchanged. The docs explain which one to choose, that Local is being retired, and that subagents on the GHCP CLI / VS Code GHCP Copilot target have no built-in ask tool (human-in-the-loop for them needs an MCP ask tool you supply)
- A workspace holds one GHCP target at a time. Deploy modes refuse the other target without changing anything and point to `Transform harness`; a workspace that holds both must be cleaned up by hand
- Both GHCP targets write agents as `.github/agents/X.agent.md`. Agents still named `X.md` are migrated by the next `Deploy workspace`, `Deploy agents`, `Update workspace` or `Update workflows` for their target. Your customizations, model and workflow set are kept, and each old file is backed up under `.mosaic/backups/`
- Orchestrator-only harness rules now deploy in their own region, `OrchestratorHarnessConstraints`, with their own version
- Harness injection versions now come only from the injection files. The descriptor field `injections_version` is ignored, and an injection file without a `version` fails loading
#### Bugfixes
- `Update workspace` now refreshes agents and orchestrators when a harness injection file changes
- `Deploy workspace` and `Deploy agents` no longer lose project and custom regions and tool choices when run over an out-of-date agent. The deployed model is kept unless you give a new one, and `Deploy workspace` keeps infrastructure declarations when no infrastructure is selected
- Agents deployed by recent versions are recognised as MOSAIC agents again. Before, `Transform harness` skipped them, `Promote to generic` refused them, and `Update workspace` left them out of its harness-only refresh. No migration is needed
- VS Code GHCP Local hooks are now deployed to `.github/hooks/` and log to the workspace root
- `Transform harness` uses the catalog stack of the selected workspace
- `Transform harness` maps tool lists correctly for OpenCode
- `Update workflows` now gives a deployed `orchestrator-script` the same workflow set as `orchestrator`
- The TODO file now lists each missing model and each unmapped tool once per agent
- Text inputs in the interactive screens handle wide text and pasted text better
- CLI only: usage errors such as unknown flags print the error and exit 3 instead of failing silently; an unknown hook id exits 1; `--dry-run` shows the plan on every write command without needing `--auto-confirm`; `update` and `workflows` refuse a workspace path that does not exist instead of creating it; the `--conflict` help now says it covers files the tool cannot confirm as its own

### Runner v1.9.0
#### Changes
- The loop guard can be switched off for a session with `g` on the progress screen, or when resuming after a guard stop
- Pre-consultation guidance is saved with the run, can be reviewed and edited (also during a run with `e`), and is reused on resume
- Resuming needs no settings flags and asks only what belongs to the session, then shows a summary of the recorded settings
- Infrastructure failures are visible on the progress screen and listed at the end of the run
- GHCP CLI runs log usage and compactions from the CLI session transcript, with no setup
- The script orchestrator may be named `orchestrator-script.md` or `orchestrator-script.agent.md`; a folder holding both is refused with a clear error
- Orchestration files are parsed more tolerantly
#### Bugfixes
- Requests no longer send `null` instead of an empty artifact list
- Row numbers are now consistently 1-based in logs and messages
- The progress screen and text inputs handle long text better

### LogAnalyzer v1.2.1
#### Changes
- New Session screen (`enter` on a row in Dispatches, By type or Context) with the actor's head, cost split, findings, per-call tools and context growth, and tools. It replaces the Context drill-down
- The Tools view and the JSON report show how much the context grew after each tool (measured on calls that requested a single tool)
- Compactions are counted per actor, and the Overview shows context rewrites with their cost and cause
- New `analysis.yaml` settings file, at global and project level, for tool lists, compaction detection and the default cache-write tier. `mosaic-log-analyzer settings path` and `pricing path` print where the configuration files are
- `pricing.yaml` takes a `currency` key (`USD` or `EUR`, no conversion)
- New `ingest-otel` command recovers VS Code GHCP Local token usage from the OpenTelemetry file into a run's logs
- Views show usage that is not tied to an agent as unattributed, and flag runs whose usage is not fully ingested
- If a GHCP CLI update changes its session transcript so that token usage can no longer be read, the run shows a warning instead of a usage of zero
- Tables are aligned and stacked, instance names stay visible, column titles wrap or show in full, and shares show their percent next to the bar. The `type` column is gone from the Context, Dispatches and Timeline lists, and the Context view has a compaction column group and `API calls` as title
- The `?` overlay lists the columns of the current view, replacing the notes under the Context table
- The Timeline shades only `waiting on the user` and `between sessions`, with a legend, and collapses idle stretches over 10 minutes with nobody working into a length marker
#### Bugfixes
- Text entry overlays no longer overflow the screen with long text

### AgentTest v1.2.0
#### Changes
- Reading a run's orchestration state is more tolerant, and a malformed orchestration file now gives a clear error
#### Bugfixes
- Text entry screens no longer break when the text is wider than the screen or is pasted

## Hooks

### mosaic-logger v1.11.0
#### Changes
- GHCP CLI logs token usage and compactions from its session transcript, in native and Runner mode, with no setup
- VS Code GHCP Local logs token usage from the Copilot OpenTelemetry file. This needs some setup, see the LogAnalyzer Guide. Copilot cost needs `github-copilot` entries in `pricing.yaml`
- Every usage record lists the tools the call requested, on all four harnesses; VS Code GHCP Local needs OpenTelemetry content capture for it
- `hook.yaml` is no longer deployed; a leftover copy in an existing workspace is harmless
#### Bugfixes
- Claude Code and OpenCode usage timestamps now mean the start of the call, so per-call times in LogAnalyzer are correct. Runs logged before this are not repaired
- Claude Code no longer re-writes usage records in bulk when several hooks fire at the same time
- On all four harnesses a session no longer joins a run just because a message mentions the run id, and a run's orchestrator transcript is no longer replaced by another session's. Runs logged before this are not repaired

## Catalog
- **orchestrator** (v8.3.0) and **orchestrator-script** (v3.4.0): the orchestrator carries a second harness region, `OrchestratorHarnessConstraints`, for orchestrator-only harness rules
- **Claude Code injections**: `HarnessInjections.md` v1.4.0 and `HarnessInjectionsOrchestrator.md` v1.3.0. The orchestrator rules now deploy in their own region, and agents are told not to use heredocs or stdin scripts, overriding Claude Code's own guidance
- **commit-manager-git** (v2.5.0) / **checkpoint-restore-git** (v2.3.0): commits and rollback reverts now leave out everything MOSAIC deploys or creates during runs: the files listed in `.mosaic/manifest.yaml`, `.mosaic/` itself and the Runner's temporary agent copies
- **brownfield-pr-fix** (v1.1): PR scope is pinned in a new `PullRequestContext.md`, so agents can tell PR code from pre-existing code; `Requirements.md` needs only the PR ID; Tests-Only stages now write replies
- **pull-request-comment-interface** (v2.3.0): resolves PR refs and adds participants to `pr_context`
- **fix-to-pr-response** (v1.1.0): reports threads its stage plan names but the work did not fix, and sends them back for a fix

## Documentation
- New LogAnalyzer Guide: views, configuration, pricing and sharing runs
- Getting Started: logging setup per harness and how to see what runs cost
- Deployment Guide: the GHCP targets, the reworked `Transform harness`
- Runner Guide: progress-screen keys, saved guidance and resuming without flags

# 0.7.2 (2026-10-25)

## Tools

### LogAnalyzer v1.1.0
#### Changes
- New ways to look at runs: an overview, a timeline, breakdowns by agent, status and tool use, and a side-by-side comparison of several runs
- More accurate cost estimates for Claude models
- Runs can be saved to a small summary file and opened again later, without keeping the original logs

### AgentTest v1.1.0
#### Changes
- Several new safeguards to ensure that tests run at selected model.
- Test results show which model actually ran. Runs where that can't be confirmed are flagged and left out of the pass rate
- Cost is no longer shown in summaries

### Runner v1.7.1
#### Bugfixes
- Fix commits at the end of an iteration failing in some runs

## Catalog
- **mosaic-logger** hook: logs now also capture reasoning tokens, reasoning effort and the model provider, for Claude Code and OpenCode
- **orchestrator** (v8.2.2) / **commit-manager-git** (v2.4.0): the commit dispatch at an iteration end names the run's recorded commit branch, so the commit agent can check it instead of always blocking
- **commit-manager-git** (v2.4.0) / **checkpoint-restore-git** (v2.2.3): commits and rollback reverts also leave out MOSAIC's log folders (`OrchestrationLogs/`, `RunnerLogs/`), and no longer fail when those folders are gitignored

## Known Issues
- **VS Code GHCP and GHCP CLI logs don't include the new details yet.** LogAnalyzer works for these harnesses, but without the new information from this release. An update is planned within 2-3 days

# 0.7.1 (2026-10-20)

## Tools

### Runner v1.7.0
#### Changes
- The progress screen lets you step into a running run: `m` requests manual dispatch at the next routing decision, `h` runs the next agent with HITL on. Both are one-shot and pressing the key again cancels them
- Orchestrator consultations show as a temporary row on the progress screen while they run
- The progress screen shows the same rows during a run as after resuming it
- Claude Haiku 5.5 added to the model list of every harness
#### Bugfixes
- GHCP CLI model IDs corrected (for example `claude-opus-5.5` instead of `claude-opus-5-5`)

### Deploy v1.2.0
#### Changes
- **Catalog stacks:** deploy from several catalogs layered on top of each other (`--catalog-folder`, `--include-default-catalog`), in every subcommand and the TUI. A higher layer replaces agents, workflows, skills, hooks and the Communication Protocol of the layers below it. Every catalog needs a `catalog-identity.yaml`
- `update` reuses the catalog stack saved with the workspace, and compares protocol versions against the protocol the stack supplies
- `promote` asks which layer receives a new agent when the stack has more than one layer
- Claude Haiku 5.5 added to the model list of every harness
#### Bugfixes
- GHCP CLI model IDs corrected

## Catalog
- The Communication Protocol moves into the catalog (`Catalog/CommunicationProtocol.md`), so a catalog layer can supply its own. The Runner still expects the default status and error codes
- **planner-tdd-soft** (v7.5.0) / **plan-review** (v5.4.0): plans no longer decide interface or data design. Plan review goes stage by stage and records its progress in a ledger, so a revised plan only gets its changed stages re-read. The planner can decline review findings with a reason
- **contracts-designer** (v4.4.0) / **contracts-review** (v4.5.0): designs define only the public surface, not internals. The design keeps a Revision Log, and review goes section by section with a ledger, re-reading only sections a revision changed. The designer can decline findings with a reason
- **subagent-creator** (v3.1.2): reads the protocol from its new catalog location

## Documentation
- Deployment Guide: Catalog Stacks section
- Runner Guide (Design): progress-screen controls, in-run requests and consultation rows

# 0.7.0 (2026-10-13)

> **Breaking: the workflow format is finalized, and the new orchestrators accept nothing else.** The format is close to what 0.6.2 workflows already used. It is now fully specified, and "stages" are generalized into "blocks" and "iterations". Workflow logic is unchanged and all catalog workflows have been migrated. The new `orchestrator` (v8), `orchestrator-script` (v3) and Runner (v1.6) refuse workflows in the old format and cannot resume runs started with earlier versions.
>
> **To upgrade:** redeploy the orchestrator and workflows together, and finish any runs still in progress before upgrading. To migrate a custom workflow, use `workflow-creator`. The logic carries over as is, so every workflow is expected to migrate without problems.

## Tools

### Runner v1.6.1
#### Changes
- Accepts only the finalized workflow format. Requires `orchestrator-script` v3.3.0
- Workflows with parallel branches (forks and joins) run only in Mode 1, one branch at a time
- GHCP CLI: clear errors when GHCP runs its default agent instead of the requested one, or when the session fails (for example an exhausted quota)
#### Bugfixes
- Fix finished work being repeated after a route-back in Modes 2 and 3

### Deploy v1.1.5
#### Changes
- `subagent-creator` and `workflow-creator` are no longer offered by default when deploying a workspace. They ship ready to use in the MOSAIC repository root, so run them there
#### Bugfixes
- VS Code GHCP model list is fixed and now offers the same models as GHCP CLI

## Catalog
- **orchestrator** (v8.2.1) / **orchestrator-script** (v3.3.0): finalized workflow format only. Stage-based wording becomes iterations, including the infrastructure trigger `STAGE_END`, renamed `ITERATION_END`
- All catalog workflows migrated to the finalized format
- **product-comparison** (v2.0): a new **comparison-planner** agent plans the products, research topics and comparison dimensions up front
- **workflow-creator** (v2.1.0): authors workflows in the finalized format
- **commit-manager-git** (v2.3.1): commits once per finished iteration. The `Mosaic-Stage` commit trailer is replaced by `Mosaic-Iteration`
- Infrastructure, planning and research agents updated for the finalized format

## Documentation
- Workflow format fully specified in `Development/Designs/WorkflowFormat.md`
- Getting Started and Deployment Guide: creator agents are run from the MOSAIC repository root
- Orchestration and Runner guides use iteration terminology

# 0.6.2 (2026-10-10)

## Tools

### Runner v1.5.0
#### Changes
- Requires `orchestrator-script` v2.3.0 (dispatch replies now name the workflow row)
- Malformed orchestrator replies are retried instead of stopping the run
- Auto modes retry `PARTIALLY_DONE` and `E501` without consulting the orchestrator
- With manual resolution enabled, you pick the next step yourself when an orchestrator consultation fails, instead of the run ending
- Stopped runs can be continued, retried or manually dispatched without leaving the Runner
#### Bugfixes
- Fix crash when continuing a run
- Fix prompt delivery to OpenCode and GHCP CLI on Windows
- Fix resumed runs continuing from the wrong step
- Fix orchestration artifact tables not rendering in Markdown viewers
- Input fields handle multi-line paste

### Deploy v1.1.4
#### Bugfixes
- Input fields handle multi-line paste

### AgentTest v1.0.3
#### Bugfixes
- Input fields handle multi-line paste

### LogAnalyzer v1.0.2
#### Bugfixes
- Input fields handle multi-line paste

## Catalog
- **Orchestrator** (v7.7.0) / **orchestrator-script** (v2.3.0): orchestration artifact tables render properly, review loop limit resets after the reviewer's `SUCCESS`; `orchestrator-script` names the workflow row in its dispatches (required by Runner v1.5.0)

## Documentation
- Runner Guide: automatic retries, manual routing, resuming from the TUI

# 0.6.1 (2026-10-05)

## Tools

### Deploy v1.1.3
#### Changes
- `Update workspace` updates deployed hooks as well

# 0.6.0 (2026-10-05)

## Tools

### Runner v1.4.0
#### Changes
- Writes MOSAIC logs for runs, covering orchestrator turns and subagent invocations.
- Workflow `On Findings` routing now runs in auto modes without help from the orchestrator.
- New `--review-loop-limit` option (run config and Mode 3 auto-routing)
- Runner settings (mode, pre-consultation, manual resolution) and gated-agent selections persist across resume
- Warns when the working directory is not a trusted folder for GHCP CLI
#### Bugfixes
- Fix incorrect dispatch on route-backs in auto-review mode
- `STAGE_END` / `PHASE_END` triggers fire only after HITL-accepted `SUCCESS`

### Deploy v1.1.2
#### Changes
- `Deploy agents` mode adds infrastructure agent declarations to an existing orchestrator. `update` now refreshes already-declared catalog infrastructure agents whose version, class, triggers or on-failure changed (previously the region was kept as-is)
- Rebuilt workflow tables get a `Row` column (1..N), which the Runner uses
- More tolerant of source file formatting
- Model lists updated (Opus 5.5, Sonnet 5.5, Fable 5.1, GPT-6 family, etc.)

### AgentTest v1.0.2
- Adapted to Claude Code's new subagent hand-back mechanism (2.1.271+, auto mode)

### LogAnalyzer v1.0.1
- Recognizes Runner-produced log shapes

## Orchestration System
- **Communication Protocol v1.13** (from v1.11): subagents should now always choose their status code based only on the outcome of their own task, not on what they think should happen next in the workflow, which makes status codes more deterministic. Stricter artifact access rules, a fuller HITL review request that lists every changed artifact.
- **Deployed Sections Bundle v2.0.0**: managed instruction sections were rewritten to work better across model families, not only Claude. `ProtocolConstraints` was removed because it repeated the protocol.

## Hooks
- **mosaic-logger** (v1.5.1): captures subagent results via Claude Code's `SubagentHandback`, supports Runner mode on all harnesses, and fixes session export on OpenCode

## Catalog
- **Orchestrator** (v7.6.1) / **orchestrator-script** (v2.2.1): updated for protocol v1.13, with improved subagent invocation records in the orchestration log
- **Requirements pair reworked**: **requirements-refinement** (v3.4.1) produces typed requirements at a depth the user declares, with explicit Delegated and Accepted Unknowns sections. **requirements-review** (v5.0.4) reviews against that declared depth and leaves delegated decisions alone, which cuts down on review spirals.
- **build-review** (v4.0.0): tightened instructions on its responsibilities: import, build and deploy, record deployment metadata, and never run tests
- **tests-review-tdd** (v3.4.1), **lean-tdd** skill (v1.2.0): RED-phase verification is now about discriminability (whether the failing tests tell correct and incorrect implementations apart)
- All subagents: status-code guidance aligned with protocol v1.13, plus small fixes (patch/minor bumps across Research, Planning, Validation, Creation, Interface, Audit)
- New model-family-agnostic creators: **subagent-creator** (utility, v3.0.0) and **agent-creator** (standalone, v1.0.0), alongside the existing `anthropic-*` variants
- Workflows bumped for the updated agents: `brownfield-tdd`, `brownfield-tdd-build-verified`, `brownfield-design`, `brownfield-pr-fix`, `kb-correction`

## Documentation
- Deployment Guide: orchestrator declaration refresh, infrastructure injection in `agents` mode, workflow `Row` column
- Runner Guide: workflow rows, `WorkflowRow`, On Findings targeting, and version drift on resume
- New `docs/CODING-GUIDELINES.md`

## Known Issues
- **Runner with GHCP CLI is unreliable.** With recent GHCP CLI versions (observed on 1.0.91), GHCP CLI sometimes ignores the requested `--agent` in prompt mode and runs its default agent instead, so Runner invocations fail with protocol or parsing errors. The failures are intermittent and the cause is not yet confirmed. In limited testing GHCP CLI 1.0.87 did not show the problem, so pinning it may help, but this is not verified. Claude Code and OpenCode are not affected.

# 0.5.0 (2026-09-23)

## Tools

### Runner v1.1.0
#### Changes
- Automated test framework (dev mode): `test` subcommand and TUI test flow for selecting and running orchestration test suites, with test catalog discovery, fixture management, expected-result validation, and multi-mode support (auto, auto-review, orchestrated)
- Reworked agent snapshot mechanism for OpenCode and GHCP CLI: agents are now transformed in-place with automatic backup and crash recovery, instead of requiring a separate runner directory
- Less rigid response parsing from LLMs with automatic retry on non-compliant subagent responses (no user consultation needed)

#### Bugfixes
- Fix delayed infrastructure triggers

### Deploy v1.0.2
#### Changes
- New `--infrastructure` flag on `deploy` subcommand for pre-answering infrastructure agent selection in CI/scripted deployments

## Catalog
- **Planner** (v7.3.0): Reworked stage definition and sizing — stages are now the unit the orchestrator dispatches, with explicit guidance on bounded context, uniform approach, internal coherence, and clean checkpoints. Task sizing reframed as progress checkpoints within execution groups, not session boundaries.
- **Plan Review** (v5.3.0): New stage sizing assessment section validates that execution groups fit in a single agent session. PARTIALLY_DONE guidance improved for large inputs.
- **Contracts Designer** (v4.3.0): Now explicitly scoped to comply with the plan rather than silently overriding plan decisions. Tighter boundary between contract specification and implementation detail — private methods, algorithms, and pseudocode excluded to prevent review spirals.
- **Contracts Review** (v4.4.0): Flags overspecification (implementation detail in contracts) for removal. Aggregates all findings before returning to reduce review-creator round-trips.
- Removed option to skip DESIGN phase in relevant workflows, it was doing more harm than good.

## Documentation
- GettingStarted guide: clarified how to add workflows to an existing deployment (Update workflows mode)
- Deployment Guide: documented Update workflows, Deploy agents, and Deploy hooks modes; removed stale Utility-infra section
- Runner Guide: updated snapshot strategy and crash recovery documentation

# 0.4.0 (2026-09-13)

All tools now carry their own version number, displayed in TUI headers and embedded in logs/reports.

## Tools

### Deploy v1.0.1
#### Changes
- Unused tool mappings are now removed from agents frontmatter on deploy
- Harness constraints injection version is now added even when empty for a given harness
#### Bugfixes
- Fix MCP server deployment for Claude Code harness
- Fix `orchestrator-scripted` not being updated properly during deploy
- Fix `s`/`S` key collision on TUI screen
- Fix some incorrect TODOs at deployment

### Runner v1.0.0
#### Changes
- Improved logging
#### Bugfixes
- Fix graceful stop not working

### AgentTest v1.0.0
#### Changes
- Summary split into user-facing and internal reports
- Scheduling adjusted to leverage Anthropic cross-process prompt caching (cost reduction)
- Improved cost accuracy, infra errors excluded from summary problem areas and cost calculations

### LogAnalyzer v1.0.0
No changes.

## Orchestration System
- Communication protocol updated to prevent routing around HITL
- Orchestrator instructions updated to prevent routing around HITL

## Catalog
- New standalone agents: `spearhead` (exploration), `presentation-creator`
- `CatalogFilesFormat.md` renamed and updated

## Orchestration Test Results
- Completed remaining test suites for Claude Code with Opus 5
- Added results for Sonnet 5, Haiku 4.5, Fable 5

## Harness Knowledge
- First harness issues capture and evaluation completed for all supported harnesses
- System prompt captures created for each harness

## Documentation
- `CONTRIBUTING.md`, `SECURITY.md` created, README updated with Getting Started section

# 0.3.0 (2026-09-01)
## Tools
### Changes
#### Deploy
- No change to tools field in agents on Update anymore, to preserve user customization of them
- `user-invocable` field added to VS code agents deploy
- Multi-level multi-selection screens now show the active selection.

#### Runner
- At start of new run, tool creates own snapshots directory - copy of agents - enabling it to modify agents as needed for execution via CLI without touching user agents.

### Bugfixes
#### Deploy
- Stop detecting changes in user managed instruction regions as local changes, triggering overwrite dialogs. Tool should now show true changes on update.
- Dialogs for TIER model are now triggered only for TIERs used by deployed agents. 

#### Runner
- Engine will not enter loop anymore at dispatches with HITL true and output artifacts with wildcard. Added general anti-loop mechanism as well.
- At create-review pairs, on route back from review to create, add its original output artifacts to its input, to prevent agent overwriting its previous work without realizing.
- Fix hard crash in some scenarios.
- Give agents correct safe tool permissions matching agents tools frontmatter. For GHCP, it is still possible to switch to yolo mode in TUI dialog.

## Catalog
- Removed all Unicode characters from Catalog, all should be ASCII only now.
- Updated Deployed sections bundle version (subagents HITL execution improved, ASCII only constraints to artifacts)

## Notes
- MOSAIC root contains mosaic-helper agent deployed for all harnesses. Agent aims to provide user help with any questions regarding MOSAIC.
- Finished test tool to check orchestrator behavior in various workflow scenarios. Incomplete results in OrchestrationTestResults, will be completed asap.
- Roadmap created in MOSAIC root.

# 0.2.0 (2026-08-21)
## Tools
- Critical: Orchestrator instructions mess fixed
- Many fixes in deploy tool, higlights:
1. Deploy all skill files
2. Fix OpenCode and GHCP CLI value of mode/user-invocable field
3. `Update workspace` does not create orchestrator anymore
4. `version` field changed to `mosaic_version`, harness injection versioning moved from frontmatter to XML tag
5. Preserve user custom tools and infrastructure agents in orchestrator on agents update

## Catalog
- Two new workflows: `Brownfield PR Fix Workflow` and `Product Comparison Workflow`