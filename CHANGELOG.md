# Unreleased

## Tools

### Runner v1.17.1
#### Bugfixes
- **A pending in-run manual dispatch request (`m`) now takes over the next agent retry** (the re-dispatch after PARTIALLY_DONE, E501 or HARNESS_ERROR, including the raw-text bypass) instead of waiting until all retries have finished, and the routing dialogue opens in its place. Schedule-defect and HITL repair re-dispatches still run first, and the request waits for the decision after them. Esc at the dialogue's first step cancels the request and the retry runs as it would have. With no routing consultant configured, a harness error with a request pending opens the dialogue instead of ending the run. The debug log records that the request replaced an agent retry

### Deploy v1.15.1
#### Bugfixes
- **An agent whose id is claimed by more than one deployed file now skips only that agent instead of failing the run.** When two or more files that a MOSAIC deploy stamp or a manifest record corroborates declare the same agent id, `deploy`, `deploy agents`, `Update workspace` and workflow update (CLI and TUI) leave all of those files untouched, log the agent as skipped and add a "Skipped files" TODO entry that names the agent, the id, every conflicting file and how to resolve it (remove or rename the extra file, or give it its own id). The rest of the run continues and ends as `completed-with-skips` with no failure report
- **Skip reasons now say who or what decided the skip and what is wrong with the file.** The reason names the file problem (not written by MOSAIC, could not be read, locally modified, or no Deploy record of writing it) and the cause (you chose Skip or Skip all remaining, `--conflict skip` was given, the prompt was closed, the run could not ask because it was non-interactive and no `--conflict` was given, a dry run decides nothing, or Deploy skipped it itself). A skip is no longer reported as "the user chose to skip it" when nobody was asked. Each skipped file gets exactly one "Skipped files" TODO entry carrying that reason
- **Dry runs print the same warnings as the real run**, including the warning about kept custom workflows in `update --dry-run`, and region warnings for files a conflict decision would overwrite
#### Changes
- **The exit code for an ambiguous deployed agent id changes from 1 to 2.** This is intended: the case is now a skip (`completed-with-skips`), not a failure. Scripts that checked for exit code 1 in this case now see exit code 2

### Deploy v1.15.0
#### Bugfixes
- **Claude Code subagents that declare the `skill` tool can invoke skills.** Their deployed `tools:` list now includes `Skill`, which Claude Code requires for a subagent to invoke skills. Claude Code has supported skills in subagents since 2.1.133. Agents that do not declare `skill` still do not get it, and the orchestrators' tools are unchanged
- **`Update workspace` adds `Skill` to existing Claude Code deployments**, without waiting for a new catalog version of each agent. The changed tool mapping rewrites every deployed Claude Code agent once; for agents without `skill` only the version stamps change. Project regions are kept
- **`Transform harness` from Claude Code gives skill access on the target only to agents whose deployed tools include `Skill`.** An agent deployed with the old mapping no longer gets skill access when it is transformed; run `Update workspace` before transforming

### Deploy v1.14.3
#### Bugfixes
- **A file that merely shares an agent's numeric id no longer stands in for that agent.** A file counts as the agent's deployed copy only when a MOSAIC deploy stamp or a manifest record corroborates it. Other files are left alone, are not counted for the ambiguous-id error, and are warned about in `latest.log`, `history.log` and the TODO file when they share an id with an agent the run handles
- **A hand-made file at an agent's own file name is no longer overwritten without a prompt.** It now goes through the conflict question
- **Prompts and dry-run output now name the file that is actually on disk** instead of the planned path
- **Workflow update no longer drops a needed agent silently.** An agent the selected workflows reference that is not deployed gets a skipped/failed log line with the reason and a "Skipped files" TODO entry, and the run ends as `completed-with-skips` (exit code 2). Agents that are already current are logged as kept and not rewritten

### Deploy v1.14.2
#### Bugfixes
- **An edit inside a workflow kept as deployed is no longer reported as "Deploy-owned content was edited locally"** with a backup-and-replace message, in `Update workspace` and `Change workflows`. The workflow is no longer in the catalog stack, so the edit is yours to keep. Workspaces deployed with Deploy 1.14.0 or earlier may see this message once on the first update after upgrading
- **An "edited locally" reason now names the innermost changed region** (for a workflow, `Workflow:<id>`) instead of only the enclosing top-level region
- **A saved custom tool answer under `tool_destinations` in `MosaicDeploy/config/user-config.yaml` now writes `names` as a block list** (one `- name` line per name) on every save path, and the commented examples in the shipped config templates and the docs use the same form. Existing files with flow-style `names` still load
- **The "Which MCP server provides X?" transform question now says which part of each option is the MCP server and which is the tool.** The answer is unchanged

### LogAnalyzer v1.7.1
#### Bugfixes
- **`missing_model` and `missing_token_usage` findings are no longer raised when the agent instance's model and token usage are logged in its `usage_record` events** (e.g. OpenCode runs driven by the Runner). Real gaps are still reported, and costs and totals are unchanged

## Catalog
- **brownfield-pr-audit** (v4.6): a new **pr-response-dedup** step reads the consolidated PR comment queue as a whole before the single human gate, and is now the only agent that removes a comment because another comment or an open PR thread already makes its point; `audit-response-merger` only consolidates and sorts, and the merger and the poster run without a gate. PR scope is pinned: the retrieve step records the PR's base and head commit in `PullRequestContext.md`, and later steps diff between those commits, so a push during the run no longer gives them different diffs. The two review artifacts are named after the reviewer that writes them. The comment transforms no longer read `PullRequestComments.md`, and the dedup row no longer reads `AuditTransformReport.md`. All twelve agents were rewritten around their goals, their contracts and the invariants that protect the user, at about half their former length. The poster reads `PullRequestContext.md` and posts nothing when the PR head has moved since the run started. The focused architecture and contracts research reads the audit plan. Inline comments are anchored on the lines the PR changed
- **Release note — new project regions:** `planner-audit` gains `StageSizeLimit` (default about 4,000 lines per stage) and `audit-to-pull-request` gains `CommentStyle` (comment tone, language and audience; default is the previous wording). A deployment that already has a custom region of either name in that agent must rename it before updating
- **Release note — template defaults:** changed defaults in project regions do not reach existing deployments: the audits' Impact line no longer carries a High/Medium/Low level, em-dashes are gone from the audit templates, the finding-heading placeholder in the four audit templates is `[Critical|Major|Minor]` instead of `[SEVERITY]`, and `audit-response-merger`'s `ContextLimits` no longer mentions `PARTIALLY_DONE` and holds only the budget. Edit the deployed regions to take them
- **brownfield-pr-fix** (v1.5): comments deliberately not fixed now get replies. A new **pr-thread-closure** step, with a human gate, runs after the test run and before the replies are merged: it replies to comments that refinement, planning or the contracts design decided not to fix, giving the reason, and lists every thread that would stay open so the user decides whether each is done, missing or left open. A thread nothing fixed and nothing declined goes back to the planner. The poster no longer has a human gate, because that gate could only run after the comments were public; approving the merged replies now posts them, so approve once your fixes are pushed. The poster may refresh `PullRequestComments.md` after posting. Thread paths are now matched to changed files in one neutral form, so the strongest matching signal no longer misses on platforms whose thread paths start with `/`
- **pr-thread-closure** (v1.0.0, new): accounts for every open PR thread after the fixes. Judges each thread part by part as done (an unresolved stage reply says so), declined by a recorded decision, owned outside the PR, or unexplained. Resolves a thread with a reply giving the reasons only when nothing is left for anyone, writing it as a follow-up to the stage's reply; reports threads no stage answered and no decision explains. Its review request lists every thread that would stay open, and records the user's decisions so a rerun applies them again
- **Release note — Azure DevOps deployments:** file paths in every PR artifact are now repository-relative as `git diff` prints them, and only `pull-request-comment-interface` converts them to the platform's form. The Azure DevOps rule (a leading `/` on inline comment paths) is no longer in the catalog: fill the poster's new `PlatformConventions` region in the same update, for example from a prepared injection text. Azure DevOps does not reject a comment with a wrong path; it posts it detached from its file. A deployment that already has a custom region named `PlatformConventions` in `pull-request-comment-interface` must rename it before updating
- **Release note — `SeverityDefinitions`:** the four audit agents gain a `SeverityDefinitions` project region. A deployment that already has a custom region of that name in one of them must rename it before updating
- **pr-response-dedup** (v4.2.0, new): removes whole comments that repeat another comment's point in the same file (PR-level comments among themselves), or whose issue an open PR thread on the same file (a PR-level thread, for a PR-level comment) already raises, keeping the strongest verbatim; a repeat that adds a defect, impact or fix the kept comment lacks is not removed but flagged for the reviewer. Never removes a comment because of one on another file, flagging such pairs for the reviewer instead. Writes its log, which keeps every removed comment in full, before it edits the queue with a checked script that removes one occurrence per decision, so identical comments are never all removed together. The reviewer at the gate can have comments removed or restored, by number or as a whole set, and those decisions are applied again if the queue is rebuilt. An unfinished pass is continued from its log. Its review request states the removal counts and lists each removal and each pair awaiting the reviewer's decision on its own numbered line. Scripts are written to `temp/` at the workspace root and deleted before it returns
- **audit-response-merger** (v5.1.1): consolidates the partial queues and transform reports with scripts, learning their shape from one sample, sorts the queue PR-level first then by file and line, and checks each partial's entry count. It no longer deduplicates: that judgment is `pr-response-dedup`'s alone. Transform report fields `cross_audit_*` and `final_unique_in_pr_queue` are removed. Takes entries only from each partial's `pending` block, and reports an unfinished transform, a queue or report without its partner, or summary counts that do not add up, instead of merging a short queue silently. Re-reads the files it wrote and checks that they parse and that the queue holds every partial entry, since a shell's default JSON depth or encoding can corrupt output without an error. Scripts are written to `temp/` at the workspace root and deleted before it returns
- **audit-to-pull-request** (v6.2.1): one point per comment, in a Context/Problem/Suggestion layout whose tone and language are set in the new `CommentStyle` region, one comment per in-scope file. A comment is anchored on the lines the PR changed within the finding's range (the hunk's context lines when only those overlap), all comments of one finding in one file share that anchor, and the finding's full range is mentioned when wider, so platforms that accept only diff lines do not reject it. A component-level finding becomes a PR-level comment only when it has no in-scope file location. File paths are written unquoted and unescaped, even where git prints them quoted. Holds back only findings outside the PR's scope, findings an audit review marked `False Positive`, and findings the user excluded, each listed in its transform report with the same fields. No longer compares findings with existing PR threads (now `pr-response-dedup`'s job) and no longer reads `PullRequestComments.md`. Matches review verdicts by finding title alone. Diffs between the pinned PR commits and continues an unfinished transform from a `remaining` list in its report. A finding counts as user-excluded only when at least one of its locations is in the PR's scope; scope rules come from the `pr-scope-filtering` skill alone. In the transform report, `processing_notes` holds plain strings and line fields are integers or `null`, so the merger's scripts can rely on the shape
- **pull-request-comment-interface** (v3.2.0): posts the queue one item at a time in queue order and refreshes `PullRequestComments.md` after posting. An item the platform refuses stays queued unchanged and posting continues. Before the first post it checks that the PR tools can read a posted comment's position back, and posts nothing when they cannot. Reads every posted inline comment back, and stops posting at the first one it cannot confirm is attached to its file and lines, reporting it, so a missing or wrong `PlatformConventions` region costs at most one misplaced comment. An entry is valid when it matches the queue's Response Schema. Converts paths and thread statuses between the platform and the artifacts' neutral form (repository-relative paths, `open`/`resolved`) in both directions, guided by a new, empty `PlatformConventions` project region. The `participants` field is removed from the PR context. When given the PR context, it compares the PR's current head with the pinned head before posting and posts nothing when they differ. The input must name the PR: there is no fallback to the workspace's active PR. Line numbers of new comments refer to the file at the PR head. The AI signature is the ASCII marker `**[AI]**` instead of an emoji. Recommended tier raised to LOW-MEDIUM
- **fix-to-pr-response** (v1.2.0): compares thread paths and changed-file paths in one normalised form, and loads the `git-read-commands` skill
- **response-merger** (v1.2.0): finds the partial queues from its inputs instead of searching the run folder
- **architecture-audit** (v4.3.1), **contracts-audit** (v4.3.1), **implementation-audit** (v4.8.1), **tests-audit** (v4.8.1): when `Requirements.md` gives a path to a specification, audits also check the code against it and mark findings that rest on it with a `Spec basis` line citing the specification's path. The parts of the audit artifact other agents read (`AgentId`, `Model`, a unique finding title, severity, location, spec basis) are written whatever a project's template says, stated in one block that is identical in all four. User guidance about what not to raise is binding. A stopped audit is continued from its record. Severity scales live in a `SeverityDefinitions` project region; the architecture and contracts auditors write the applied scale into a `## Severity Scale` section and revise their audit after a review, keeping each issue in exactly one finding and changing only what the review shows to be wrong; a revision that stops part-way is continued from its `## Revision Progress` section whatever the inputs. Checklists no longer assume static typing, layered architecture, dependency injection or object orientation. A finding may name several locations. Findings are written file by file as the audit goes. A listed file that no longer exists stops the audit with a question; a file with nothing to audit counts as examined. Impact is a plain statement of consequence, so severity is the only graded scale. The architecture and contracts auditors read whatever code their files depend on, and carry a component and dependency map across invocations when they stop part-way
- **audit-review** (v3.10.1): gives each reviewed finding, named by its title alone, exactly one verdict; verifies `Spec basis` citations; judges severity against the audit's stated scale, or by impact when there is none. New `Duplicate` verdict, given to one finding of a pair only; `Needs Evidence` may ask to retract only the unsupported part, such as a citation. `False Positive` only when the code shows the finding wrong or the user's guidance rules it out. An audit with no findings passes. A Review Ledger in the review artifact records each finding's last verdict: an unfinished review is continued from it, and a revised audit is judged again only for findings that were not `Confirmed`, so the review-revision loop converges; an audit not revised since the last complete round is not reviewed again. Which verdicts require rework is set in a new `VerdictThresholds` project region, by default every verdict other than `Confirmed`. A deployment that already has a custom region named `VerdictThresholds` in audit-review must rename it before updating
- **pr-requirements-analyzer** (v3.2.0): owns `Requirements.md`: on its first write it moves the user's text verbatim to an `## Original Requirements` section at the end of the file, under the line `<!-- pr-requirements-analyzer: original requirements -->`, and never alters it afterwards; its own sections go above it. The earlier start/end markers are gone, and the protocol's `human_approved` stamp no longer conflicts with the agent's constraints, so its gate can complete. Its `## Audit Scope` states the scope as the user confirmed it at review and wins over the original text; statements the user withdraws are quoted under `### Withdrawn`, marked not to be acted on. Diffs between the pinned PR commits, records them in the block, and every review request reports whether the checkout is at the PR head commit with no uncommitted changes. The `## Git Commands` section is removed. A run must start from the user's own requirements. Exclusions may name kinds of issue not to raise, as well as files and areas
- **planner-audit** (v6.3.0): leaves files the PR deletes and files the requirements exclude out of the plan, and uses a renamed file's new path; a file with no changed lines goes only into the whole-PR stages. A changed file that is not deleted but missing from the checkout stops the planner with a question. Exclusions are decided only in the requirements; at its own gate the planner settles only files whose audit only the user can decide, such as generated, vendored or lock files, which go to Ungrouped unless the requirements settle them. A Focus Area that names part of the code gets focused Architecture and/or Contracts stages. A PR with nothing left to audit gives an empty stage table. A single file above the stage size limit gets its own stage instead of stopping the planner, which no longer returns `CAPABILITY_EXCEEDED`. Non-code text files join their cluster's Implementation stage, and binaries go only into the whole-PR stages. The whole-PR stages list every file to plan from the first write. A file the user leaves out at review is removed from every stage that has not started; when a started or completed stage already covers it, the planner tells the user in the same review which stages cover it and which have completed, and acts on their answer. Checked progress boxes are never reset, and the planner uses the research it is given
- **codebase-research** (v4.7.0): an unfinished research is continued from a `## Research Progress` section, which is removed once done. Earlier research that the current inputs contradict or put out of scope is corrected or removed instead of kept. Focused architecture and contracts passes say what each focus covers; earlier research among the inputs orients the agent, but each artifact states the facts its own readers need. The code knowledge base is looked up where the project says it is. Research stays on the code the task concerns, and a plan among its inputs focuses it. Risks are facts about exposure with file references, never verdicts
- **git-read-commands**, **pr-scope-filtering** skills (v1.1.0): the diff's base and head are what the caller gives, remote branch refs or pinned commit hashes; with pinned commits, nothing is fetched unless a commit is missing locally, so parallel agents in one checkout do not fetch. Shell-neutral instructions (no bash-only syntax), generic examples, and "fetch the full diff once and reuse that output" instead of "cache"
- **Claude Code orchestrator injection** (v1.4.0): removed the instruction to append a skills-path sentence to every `task_description`. The workaround covered a Claude Code limitation that Claude Code has since removed (2.1.133), and Deploy 1.15.0 now gives skill-declaring subagents the `Skill` tool. The HITL security-warning exception is unchanged
- **orchestrator** (v8.10.0), **orchestrator-script** (v3.10.0): the example of an environment fact appended to `task_description` is now an interpreter alias instead of a skills path. Environment facts may still be appended as before
- **subagent-creator** (v3.6.0), **workflow-creator** (v2.5.0): declare the `skill` tool and load their skills (`mosaic-subagent-authoring`, `mosaic-workflow-design`) by name instead of reading `SKILL.md` by file path. Both still run at the MOSAIC root
- **Release note — Claude Code skills:** run `Update workspace` with Deploy 1.15.0. Until a Claude Code workspace is updated, its subagents cannot invoke skills, and the updated orchestrators no longer tell them where the skills are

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