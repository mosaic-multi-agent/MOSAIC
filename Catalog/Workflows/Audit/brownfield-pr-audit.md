---
version: "4.4"
name: "Brownfield PR Audit Workflow"
description: "Audit quality of existing code for PR review — multi-pass research, plan-driven staged audits with 4 types, per-audit PR comment transform with cross-audit deduplication, a final human-gated review of the consolidated comment queue, and post."
hint: "Proven, not just theoretical — field-used a few times against real PRs with sufficient quality. Its purpose is straightforward (let AI participate as a reviewer on a live pull request) but the machinery underneath is the most elaborate in the catalog — 4 audit types running as parallel stages, per-stage PR comment transforms, cross-audit dedup, and a whole-queue dedup pass before the single human approval of the comments. Requirements.md must be user-authored with the PR ID before starting (the branches and commits are taken from the PR itself), and the PR's source branch must be checked out at its pushed head and left there until the comments are posted; audit scope, focus areas and a specification path are optional."
author: MOSAIC
id: brownfield-pr-audit
referenced_agents:
  - pull-request-comment-interface
  - pr-requirements-analyzer
  - codebase-research
  - planner-audit
  - tests-audit
  - audit-to-pull-request
  - implementation-audit
  - architecture-audit
  - audit-review
  - contracts-audit
  - audit-response-merger
  - pr-response-dedup
artifacts:
  - Requirements.md
  - PullRequestComments.md
  - PullRequestResponses.md
  - PullRequestContext.md
  - Research.md
  - AuditPlan.md
  - Stage-*/AuditPlan.md
  - Stage-*/AuditProgress.md
  - ResearchArchitecture.md
  - ResearchContracts.md
  - Stage-{Stage}/AuditPlan.md
  - Stage-{Stage}/AuditProgress.md
  - Stage-{Stage}/TestsAudit.md
  - Stage-{Stage}/ImplementationAudit.md
  - Stage-{Stage}/ArchitectureAudit.md
  - Stage-{Stage}/audit-review-architecture.md
  - Stage-{Stage}/ContractsAudit.md
  - Stage-{Stage}/audit-review-contracts.md
  - Stage-{Stage}/PullRequestResponses.md
  - Stage-{Stage}/TransformReport.md
  - Stage-*/PullRequestResponses.md
  - Stage-*/TransformReport.md
  - AuditTransformReport.md
  - PullRequestResponsesDedupLog.md
---

<Workflow type="core" name="brownfield-pr-audit" version="4.4">
## Brownfield PR Audit Workflow

**Use when:** Audit quality of **existing code** for PR review — multi-pass research, plan-driven staged audits of 4 types running in parallel, per-audit PR comment transform with cross-audit deduplication, a final human-gated review of the consolidated comment queue that drops redundant comments, and post.

| Phase | Subagent | HITL | On Success | On Findings | Input | Output |
|-------|----------|:----:|------------|-------------|-------|--------|
| RESEARCH | pull-request-comment-interface(retrieve) | FALSE | NEXT | - | Requirements.md | PullRequestComments.md, PullRequestResponses.md, PullRequestContext.md |
| RESEARCH | pr-requirements-analyzer | TRUE | NEXT | - | Requirements.md, PullRequestComments.md, PullRequestContext.md | Requirements.md |
| RESEARCH | codebase-research | FALSE | NEXT | - | Requirements.md | Research.md |
| PLANNING | planner-audit | TRUE | NEXT | - | Requirements.md, Research.md | AuditPlan.md, Stage-*/AuditPlan.md, Stage-*/AuditProgress.md |
| RESEARCH | codebase-research(architecture) | FALSE | NEXT | - | Requirements.md, Research.md | ResearchArchitecture.md |
| RESEARCH | codebase-research(contracts) | FALSE | [Stage] | - | Requirements.md, Research.md, ResearchArchitecture.md | ResearchContracts.md |
| EXECUTION.[Stage].Tests | tests-audit | FALSE | NEXT | - | Requirements.md, Research.md, Stage-{Stage}/AuditPlan.md, Stage-{Stage}/AuditProgress.md | Stage-{Stage}/TestsAudit.md, Stage-{Stage}/AuditProgress.md |
| EXECUTION.[Stage].Tests | audit-to-pull-request(tests) | FALSE | COMPLETE | - | Requirements.md, PullRequestContext.md, PullRequestComments.md, PullRequestResponses.md, Stage-{Stage}/TestsAudit.md | Stage-{Stage}/PullRequestResponses.md, Stage-{Stage}/TransformReport.md |
| EXECUTION.[Stage].Implementation | implementation-audit | FALSE | NEXT | - | Requirements.md, Research.md, Stage-{Stage}/AuditPlan.md, Stage-{Stage}/AuditProgress.md | Stage-{Stage}/ImplementationAudit.md, Stage-{Stage}/AuditProgress.md |
| EXECUTION.[Stage].Implementation | audit-to-pull-request(impl) | FALSE | COMPLETE | - | Requirements.md, PullRequestContext.md, PullRequestComments.md, PullRequestResponses.md, Stage-{Stage}/ImplementationAudit.md | Stage-{Stage}/PullRequestResponses.md, Stage-{Stage}/TransformReport.md |
| EXECUTION.[Stage].Architecture | architecture-audit | FALSE | NEXT | - | Requirements.md, Research.md, ResearchArchitecture.md, Stage-{Stage}/AuditPlan.md, Stage-{Stage}/AuditProgress.md | Stage-{Stage}/ArchitectureAudit.md, Stage-{Stage}/AuditProgress.md |
| EXECUTION.[Stage].Architecture | audit-review(architecture) | FALSE | NEXT | architecture-audit | Requirements.md, Research.md, ResearchArchitecture.md, Stage-{Stage}/ArchitectureAudit.md | Stage-{Stage}/audit-review-architecture.md |
| EXECUTION.[Stage].Architecture | audit-to-pull-request(architecture) | FALSE | COMPLETE | - | Requirements.md, PullRequestContext.md, PullRequestComments.md, PullRequestResponses.md, Stage-{Stage}/ArchitectureAudit.md, Stage-{Stage}/audit-review-architecture.md | Stage-{Stage}/PullRequestResponses.md, Stage-{Stage}/TransformReport.md |
| EXECUTION.[Stage].Contracts | contracts-audit | FALSE | NEXT | - | Requirements.md, Research.md, ResearchContracts.md, Stage-{Stage}/AuditPlan.md, Stage-{Stage}/AuditProgress.md | Stage-{Stage}/ContractsAudit.md, Stage-{Stage}/AuditProgress.md |
| EXECUTION.[Stage].Contracts | audit-review(contracts) | FALSE | NEXT | contracts-audit | Requirements.md, Research.md, ResearchContracts.md, Stage-{Stage}/ContractsAudit.md | Stage-{Stage}/audit-review-contracts.md |
| EXECUTION.[Stage].Contracts | audit-to-pull-request(contracts) | FALSE | COMPLETE | - | Requirements.md, PullRequestContext.md, PullRequestComments.md, PullRequestResponses.md, Stage-{Stage}/ContractsAudit.md, Stage-{Stage}/audit-review-contracts.md | Stage-{Stage}/PullRequestResponses.md, Stage-{Stage}/TransformReport.md |
| REVIEW | audit-response-merger | FALSE | NEXT | - | Stage-*/PullRequestResponses.md, Stage-*/TransformReport.md | PullRequestResponses.md, AuditTransformReport.md |
| REVIEW | pr-response-dedup | TRUE | NEXT | - | PullRequestResponses.md, AuditTransformReport.md, PullRequestComments.md | PullRequestResponses.md, PullRequestResponsesDedupLog.md |
| COMPLETION | pull-request-comment-interface(post) | FALSE | COMPLETE | - | PullRequestResponses.md | PullRequestResponses.md, PullRequestComments.md |

**Blocks:**

| Block | Source | Section |
|-------|--------|---------|
| Stage | AuditPlan.md | Stages |

**Groups:**

| Block | Approach | Groups |
|-------|----------|--------|
| Stage | Tests | Tests |
| Stage | Implementation | Implementation |
| Stage | Architecture | Architecture |
| Stage | Contracts | Contracts |
</Workflow>

---

## Flow

Solid arrows: the happy path (`On Success`). Dotted arrows: where findings usually go (`On Findings`). `[HITL]`: a human stop. Every stage runs exactly one group, picked by its `Approach`; all stages run in parallel.

```mermaid
flowchart TD
    subgraph RESEARCH
        RET["pull-request-comment-interface(retrieve)<br/>PullRequestContext.md: pinned PR commits"] --> PRA["pr-requirements-analyzer [HITL]"]
        PRA --> CR["codebase-research"]
    end
    subgraph PLANNING
        PA["planner-audit [HITL]<br/>AuditPlan.md: file stages + whole-PR Architecture and Contracts stages"]
    end
    subgraph FOCUSED["RESEARCH: focused passes"]
        CRA["codebase-research(architecture)"] --> CRC["codebase-research(contracts)"]
    end
    subgraph STAGE["Stage block: one iteration per audit stage, Approach picks the group"]
        subgraph TESTS["Tests group"]
            TA["tests-audit"] --> TAP["audit-to-pull-request(tests)"]
        end
        subgraph IMPL["Implementation group"]
            IA["implementation-audit"] --> IAP["audit-to-pull-request(impl)"]
        end
        subgraph ARCH["Architecture group"]
            AA["architecture-audit"] --> AR["audit-review(architecture)"]
            AR -. findings .-> AA
            AR --> AAP["audit-to-pull-request(architecture)"]
        end
        subgraph CONTR["Contracts group"]
            CA["contracts-audit"] --> CAR["audit-review(contracts)"]
            CAR -. findings .-> CA
            CAR --> CAP["audit-to-pull-request(contracts)"]
        end
    end
    CR --> PA
    PA --> CRA
    CRC --> TA & IA & AA & CA
    TAP & IAP & AAP & CAP --> MRG["audit-response-merger<br/>cross-audit dedup, queue sorted by file and line"]
    MRG --> DED["pr-response-dedup [HITL]<br/>whole-queue dedup"]
    DED --> POST["pull-request-comment-interface(post)"]
    POST --> DONE(["Audit comments posted on the PR"])
```

---

## Design Rationale

Purpose is simple: let AI participate as a reviewer on a live pull request, posting real PR comments. Everything else in the workflow's complexity exists in service of that one integration point — pulling existing PR comments in, and posting audit findings back out as comments, without losing track of which finding came from which audit.

Field-used a few times against real PRs, with sufficient quality to call it proven rather than theoretical — worth trusting for real PR review work, not just a design exercise.

**Seed.** `Requirements.md` is user-created and must contain the PR ID; nothing else is required. The PR's source and target branches and its pinned commits come from the platform: the retrieve row writes them to `PullRequestContext.md`, and `pr-requirements-analyzer` takes the branches from there and reports any branch names in `Requirements.md` that differ from the PR's own, as `brownfield-pr-fix` does with its PR-ID-only seed. Audit scope and focus areas are optional: `pr-requirements-analyzer` shows the PR's changed files and existing comment threads, and the user confirms or adjusts the scope at that first gate. The scope question is part of the review of the analyzer's output, not a separate question before it, so the first gate is one exchange. Exclusions confirmed there take effect in the plan: `planner-audit` leaves excluded files out of every stage, the whole-PR stages included. Files the planner cannot place without a decision only the user can make (audit at all, or which audit type) are put to the user at the planner's own gate, so the second gate settles them rather than a later round. Audit category recommendations in `Requirements.md` are advisory: the planner decides which audit stages to create. An explicit file path to a specification is optional too. When one is given, the audits also check the code against it and record on each finding that rests on it whether it breaks a requirement or differs from a design part (`**Spec basis:**`); `audit-to-pull-request` carries that level into the comment as a `[Requirement]` or `[Design]` tag, and the reviewed groups verify the citation.

**Workspace.** The audits read files from the working tree, while PR scope and comment line numbers come from the diff between the commits pinned in `PullRequestContext.md`. The workspace therefore needs the PR's source branch checked out at the pinned head commit — its pushed head when the run starts — and left there until the comments are posted; on any other checkout, findings are mapped to lines the PR does not have. `pr-requirements-analyzer` compares the checked-out commit with the pinned head and reports a difference at the first gate, so a wrong checkout is caught before any audit runs. Nothing checks it again later.

**PR scope is pinned.** The retrieve row records the PR's base commit and head commit in `PullRequestContext.md` once, and `pr-requirements-analyzer` and every `audit-to-pull-request` instance diff between those commits instead of between the remote branches. Diffing the branches separately in each row would let a push during the run give the planner and the transforms different file lists and hunks, and would have dozens of parallel transforms run `git fetch` in one checkout at once. Pinned commits need no fetch, and give every row the same PR state. The artifact is the one `brownfield-pr-fix` already uses, written by the same retriever, and holds refs only, so it widens no agent's task. A push during the run is still not picked up: the audits read the working tree, so the run audits the state it started from, which is what the line numbers of its comments refer to. The poster does not check that the PR is still at that commit (Open Ideas).

**Every audit is a stage (4.0).** Up to 3.2 the workflow ran two kinds of audit side by side: fixed whole-PR architecture and contracts tracks (a fork) and the planner's file stages (a block). WorkflowFormat 2.x forbids entering a block while a fork is open (B3), so the two can no longer overlap. Rather than serialise them, the fixed tracks became stages: `planner-audit` always adds one whole-PR `Architecture` stage and one whole-PR `Contracts` stage alongside its Implementation and Tests stages and any focused Architecture/Contracts deep-dives. All audits now run in parallel inside one block, one group per audit type chosen by the stage's `Approach`. The whole-PR stages are exempt from the planner's stage size limit — their audit is high-level; an agent that runs out of room returns `PARTIALLY_DONE` and is re-dispatched. The re-dispatched auditor continues the stage and keeps the findings already written; a transform that stops part-way is continued the same way.

**Human gates early, then unattended.** The user approves the PR analysis and the audit plan up front; the focused research passes and every audit then run without intervention until the reviewed PR comments are presented for approval before posting. The architecture and contracts research run after the plan, sequentially (contracts research reads the architecture research), and before the block, because the Architecture and Contracts groups read them.

**Reviewed groups.** The Architecture and Contracts groups carry an `audit-review` step whose suggested fix target is the audit in the same group; this applies to the whole-PR stages and to focused deep-dive stages alike. The loop needs both ends: the orchestrator hands the review to the auditor on the way back, and `architecture-audit` and `contracts-audit` then revise the existing audit instead of auditing again. They re-read the cited code, apply the actions they agree with, keep a finding they disagree with by adding evidence, keep finding titles, which are unique within an audit (the transform matches verdicts to findings by title, the severity tag excluded, and by title and location where two titles still match) and add no new findings, so each round gives the reviewer less to object to. A revision that runs short of context returns `PARTIALLY_DONE` with a `## Revision Progress` section, which the re-dispatched auditor completes and removes. A finding outside the group's audit domain is judged on its merits, not marked `False Positive`: that verdict would hold a real issue back, and the dedup passes remove repeats across audits. A finding that repeats another finding of the same audit gets the verdict `Duplicate`, and the auditor retracts it. Severity is judged against the scale the auditor applied, which every auditor writes into its audit artifact (`## Severity Scale`) from its own `SeverityDefinitions` project region: a project may tune each audit type's scale, and the reviewer never judges against a second copy that could drift. An audit without findings passes the review: `audit-review` writes a review with no verdicts and returns `SUCCESS`. This is a routine case here, because the whole-PR Contracts stage of a PR that changes no interface is often clean. A review that stops part-way marks the findings still to review, and its continuation keeps the verdicts already written. The Tests and Implementation groups have no review step, so their findings reach the transform as the audit wrote them — including their `**Spec basis:**` specification citations, which therefore reach the PR without the citation check `audit-review` applies in the reviewed groups.

**Review verdicts reach the transform.** The `audit-to-pull-request` rows of the reviewed groups read the review artifact beside the audit. Normally the review is clean by then, because the audit is fixed and reviewed again until the reviewer returns `SUCCESS`. When the run goes on with a verdict still open, for example after a human decides to continue past the review loop limit, a finding with the verdict `False Positive` is held back from the queue and listed in the transform report. Other verdicts change nothing: only the auditor revises a finding.

**The user's guidance is binding.** Beyond the PR ID, `Requirements.md` is the user's free channel into the run: focus areas, "do not raise X — it is known", a specification path. Its content cannot be known when the agents are written, so the agents have rules for kinds of guidance, not for expected content. The auditors do not report what the user says is known or accepted and weigh stated focus areas; `audit-review` marks a finding that contradicts the guidance `False Positive`; and the transform, the last agent that reads the requirements before the queue, classifies a finding that slipped through as User-excluded and lists it in the transform report with the requirement quoted. That is why every auditor, reviewer and transform row receives `Requirements.md`. Focus Areas the analyzer asks about at its gate also shape the plan: one that names a part of the code (a module, directory or files) gets focused Architecture and/or Contracts deep-dive stages, whichever its files call for, on top of their normal coverage; a topic-style focus ("security") creates no stage and is weighed by every auditor instead. Focus Areas never remove files; only Exclusions do. Changes the user makes at the analyzer's gate go into the requirements' `## Audit Scope` section, which wins over the user's original text where the two differ; a reversed exclusion or "do not raise X" is recorded there with the overridden statement quoted, so no later agent acts on guidance the user has withdrawn. The analyzer writes its additions between two marker comments and on later invocations replaces only that block, keeping the items its `## Audit Scope` already records; text outside the markers is never modified.

**Two-pass deduplication before posting.** Several audit types read the same files, so one issue often reaches the queue several times: at disjoint line ranges, or at the same lines in different wording. A field run posted 105 comments of which 12-15 were such duplicates. Each queued comment states one point, so both passes deduplicate whole entries: the best version of a duplicate is kept verbatim and the others are removed, never combined or edited, which keeps every posted sentence attributable to the audit that wrote it; comments that overlap only partially are different points and both stay. The two passes split the work by what each can see. `audit-response-merger` stays script-driven, because it must scale to dozens of partial files: it judges only candidate groups its scripts link (entries in the same file from different audits sharing a line range or identifiers) and records the pairs it could not decide. `pr-response-dedup` then reads the whole consolidated queue in one window (about 105 entries fit comfortably) and judges every pair in a file, including same-audit pairs at different lines and pairs only the wording connects. Both keep both entries when uncertain: a duplicate left in can be seen and removed, a false drop cannot be seen at all. The dedup agent copies the merger's merges and undecided pairs into `PullRequestResponsesDedupLog.md` beside its own decisions, so every merge applied to the queue is in front of the human at one gate. The transform report's `final_unique_in_pr_queue` counts the queue as the merger left it, before the dedup pass; the dedup log's after-count, minus any malformed entries the poster rejects, is the number of comments posted.

**One point per comment, one comment per file.** `audit-to-pull-request` splits a finding into one entry per point per in-scope file, and each entry describes only its own file. A finding with *k* points across *n* files therefore yields *k × n* comments, and the total comment count can rise even as duplicates fall. This is intended: every comment can be read, answered and resolved on its own, at the code it is about. For the same reason, neither pass ever removes an entry because of an entry in another file: per-file entries of one finding are not duplicates, and an issue found in several files keeps a comment in each, so a reviewer of any of those files sees it there. An entry may still name another file when that file is part of its point (for example "`a_copy.py` duplicates `a.py`"); no agent acts on the name. Removing per-file comments because another entry names their file was tried and rejected (Dead Ends: it could lose the last comment on an issue). Cross-file duplicates stay visible instead: `pr-response-dedup` lists a pair in its log's `undecided` section, both comments kept, when a comment from one audit says another file has the same issue that a different audit's comment on that file states. The human at the gate, who reviews the log anyway, removes one with a single request when they agree. Same-file duplicates — the kind the field run was reported to have (same issue at different line ranges or in different wording) — are still removed automatically.

**Component-level findings become PR-level comments.** An architecture finding is not always about a line: a missing boundary or a module's overall shape is about a component. The auditor cites line ranges wherever the evidence sits on lines (the import or registration that introduces a dependency), and locates a finding by a component path only when no line carries it. Such a finding is in scope when the PR changes a file under that component, and the transform writes it as a `pr_level` entry instead of dropping it: forcing an artificial line anchor would misplace the comment, and filtering it would lose the whole-PR stages' most high-level output where nobody looks. `pr_level` entries are deduplicated only among themselves, by both passes, and are posted before the file comments. A component the PR does not touch stays out of scope.

**Paths are neutral; the platform lives at the boundary.** The queue, the transform report and the comments artifact hold repository-relative paths exactly as `git diff` prints them, and thread statuses are only `open` and `resolved`. Only `pull-request-comment-interface` talks to the platform, so only it converts paths and statuses, in both directions: when it reads threads in and when it posts comments out. What a given platform requires lives in that agent's `PlatformConventions` project region, empty in the catalog. A deployment fills it for its platform; Azure DevOps, for example, needs a leading `/` on inline comment paths and does not reject a comment without one, it posts it detached from its file. Because a deployment may leave the region empty, and nobody knows which platforms accept a bad path silently, the poster does not rely on the region alone: it posts the first inline comment as a probe, reads it back and stops if it landed detached, then reads every further inline comment back and reports any detached one. At most one comment lands detached before the run stops for a human. Every other agent compares paths in the neutral form, so the "already covered by an open thread" checks match whatever the platform.

**One human gate before posting.** The gate moved from the merger (now HITL FALSE) to `pr-response-dedup`: approving a queue of 100+ comments is not a practical review, approving a short decision log plus the pruned queue is. The poster runs HITL FALSE because it posts exactly the queue the human just approved; a second approval of the same queue adds a step, not a check. `On Findings` is `-` on the dedup row because the agent repairs the queue itself; its only action-requiring outcome is malformed entries, which go to the human.

**Comments on the same code are posted together.** PR platforms list comment threads in the order they were created, so a queue in merge order would scatter comments on one file, or even one line, across the PR's comment history. The order is fixed where it is cheapest and most reliable: `audit-response-merger` sorts the consolidated queue in its assembly script — PR-level entries first, then by file, start line and end line. `pr-response-dedup` only deletes entries, so the order survives it, and the human at the gate reviews a queue in which neighbours are comments on the same code. The poster posts one item at a time in queue order. Sorting in the dedup agent was rejected: its script only removes the entries it decided on and checks that every kept entry is byte-identical and in the same order, so one sort in the merger's assembly script is the single place the order is made.

**The merger reads only the partial artifacts.** Scope filtering and deduplication against existing comments happen upstream, and the PR context it keeps comes from its own output queue, so the merger row lists no requirements, comments or plan. Unused inputs cost context and invite the agent to act on them.

**The root queue has several writers.** `PullRequestResponses.md` is written empty by retrieval, consolidated by the merger, pruned by the dedup pass and drained by the poster. The transform rows read it only for its schema and `pr_context`, never its entries, so a transform that runs after the merger — for example in a stage added after a fix — does not re-queue what is already there. The merger then rebuilds the queue from every partial, which brings back what the dedup pass and the human removed and drops what the human restored from the merger's merges. The dedup log keeps those decisions, and `pr-response-dedup` re-applies them on its next pass: the human's removals and restores always (the latest decision on an entry wins), its own earlier drops while their reason still holds (the kept entry is still queued, the covering thread still open). A rebuild therefore does not undo the gate.

**Changes at the review gate.** The human at the dedup gate can ask `pr-response-dedup` to remove a comment or to restore one that it or the merger dropped; both are applied as whole entries and logged. The dedup writes its log before it edits the queue, so an interrupted pass leaves a record of every removal it was making. Requests to reword a comment are declined, because every posted sentence stays attributed to the audit that wrote it.

**The poster refreshes the comments artifact.** After posting, `pull-request-comment-interface` re-fetches the PR's threads into `PullRequestComments.md`. An agent may write only the artifacts its row lists, so the post row lists that artifact as an output.

### Pattern: script-mediated context scaling via schema-conformant JSON artifacts

This workflow is the clearest demonstration in the catalog of a pattern worth naming explicitly, visible in how `audit-to-pull-request` and `audit-response-merger` interact.

The problem: `audit-response-merger` consolidates the partial PR-response-queue and transform-report artifacts written by every parallel `audit-to-pull-request` instance. With many parallel audit stages, that can mean 30+ partial files with hundreds of entries — reading them into context manually (find, open, extract, merge by hand) is not just expensive, it's not reliably possible; the agent runs out of context or loops.

The fix has two parts, and both matter:

1. **Producers write structured JSON embedded in markdown, conforming to a schema they read from a template artifact** — `audit-to-pull-request` doesn't invent its own output shape; it reads the response-queue schema from the template retrieval writes and writes to it exactly.
2. **The consumer discovers the shared format from one sample, then writes scripts to process the rest.** `audit-response-merger` does not read the template: it reads one partial file of each type — the largest, so the sample is not an empty one — to learn the field names and structure, then authors and runs scripts that parse, extract, group, and merge every remaining file. LLM reasoning is reserved for the one step that's genuinely semantic — judging whether two candidate findings describe the same underlying issue — everything mechanical (parsing, linking candidates by line position and shared identifiers, counting, assembling output) is scripted.

The critical dependency this creates: **every producer instance must write the same format**, so that one sample tells the consumer the shape of every file and its scripts can run immediately against real data instead of needing a discovery phase against every file. That's why the producers conform to a template artifact rather than writing whatever shape each happens to choose; the queue entry fields fixed by that schema are the ones the consumer's scripts may use by name. Skipping this — letting producers freelance their output shape — would force the consumer back into per-file manual reading, defeating the entire pattern.

This is a reusable pattern beyond this workflow specifically: whenever a workflow fans out to many parallel instances that need to be reconsolidated, and the volume of partial output would overwhelm a merging agent's context if read manually, the answer is the same — schema-conformant JSON-in-markdown artifacts plus a script-driven consumer that only spends LLM reasoning on genuinely semantic judgment calls.

### Agent behaviour this workflow relies on

The behaviour described above holds from these agent versions on. Earlier versions lack parts of it; their history is in the agents' own records and the release changelog, not here.

| Agent | Minimum version |
|---|---|
| `pull-request-comment-interface` | 2.5.0 |
| `pr-requirements-analyzer` | 2.9.0 |
| `codebase-research` | 4.4.0 |
| `planner-audit` | 5.8.0 |
| `tests-audit`, `implementation-audit` | 4.6.0 |
| `architecture-audit`, `contracts-audit` | 4.1.0 |
| `audit-review` | 3.8.0 |
| `audit-to-pull-request` | 5.8.0 |
| `audit-response-merger` | 4.2.0 |
| `pr-response-dedup` | 3.2.0 |

---

## Changelog

| Version | Date | Author | Summary |
|---------|------|--------|---------|
| 3.1 | 2026-08-17 | MOSAIC | Changelog tracking begins here; earlier revisions predate this record. |
| 3.2 | 2026-08-26 | MOSAIC | Replace Unicode emoji with ASCII tokens in HITL column (TRUE/FALSE). |
| 4.0 | 2026-10-10 | MOSAIC | Migrated to WorkflowFormat 2.16 and restructured: the fixed architecture/contracts tracks (a fork) and the planner's stages (a block) could no longer run side by side (B3), so the fixed tracks became whole-PR `Architecture` and `Contracts` stages that `planner-audit` always creates. One declared `[Stage]` block (`AuditPlan.md`, `Stages`) with one group per audit type selected by `Approach`; `(staged)` duplicate rows, the fork and the `Waits For` column removed. Focused research now runs after planning and before the block. Legacy `*` targets, the in-region version line and the notes removed (seed note moved to Design Rationale). |
| 4.1 | 2026-11-04 | MOSAIC | Added `pr-response-dedup` (REVIEW, HITL TRUE) between `audit-response-merger` and the poster: a whole-queue pass over one-point comments that drops comments stating the same point as another (keeping the best verbatim), per-file copies of systemic findings and comments covered by open PR threads, and writes `PullRequestResponsesDedupLog.md`, which also reports the merger's merges. The single human gate moved to this row; the merger and the poster are now HITL FALSE. |
| 4.2 | 2026-11-30 | MOSAIC | The post row lists `PullRequestComments.md` as an output, so the poster may refresh it after posting. The merger row no longer lists `Requirements.md`, `PullRequestComments.md` and `AuditPlan.md`, which it never used. No routing change. Agent changes this version relies on: `audit-response-merger` 3.1.0 sorts the consolidated queue by file and line range so comments on the same code are posted one after another, `pull-request-comment-interface` 2.3.1 posts in queue order, `audit-to-pull-request` 5.4.0 holds back findings the audit review marked `False Positive`, and `pr-response-dedup` 1.1.0 keeps every dropped comment in full in a log that accumulates across invocations, and applies the reviewer's remove and restore requests at the gate. Added without a version change, because the region is unchanged: `architecture-audit` and `contracts-audit` 3.5.0 revise their audit when a review of it is among their inputs, which the review loop of the Architecture and Contracts groups depends on. |
| 4.3 | 2026-11-30 | MOSAIC | PR scope is pinned: the retrieve row also writes `PullRequestContext.md` (base and head commit), and `pr-requirements-analyzer` and the four `audit-to-pull-request` rows read it. No routing change. Agent changes this version relies on: `pr-requirements-analyzer` 2.3.0 and `audit-to-pull-request` 5.5.0 diff between the pinned commits and do not fetch; `planner-audit` 5.5.0 leaves files the PR deletes out of the plan instead of listing them as Ungrouped, which stopped the planner with `COMPLETED_NEEDS_ACTION`; `audit-review` 3.5.0 passes an audit without findings instead of reporting it as incomplete, and continues an unfinished review; `tests-audit` and `implementation-audit` 4.3.1 keep the findings of an unfinished stage when they continue it; `audit-response-merger` 3.1.1 learns the partial formats from the largest partial of each type, not from a possibly empty one. Added without a version change, because the region is unchanged: `architecture-audit` and `contracts-audit` 3.5.1 and `audit-to-pull-request` 5.5.1 continue work that an earlier invocation left unfinished instead of starting it again, which the size-exempt whole-PR stages depend on; `pr-requirements-analyzer` 2.4.0 compares the checked-out commit with the pinned PR head commit and reports a difference at its gate. Added later, again without a version change: `pr-requirements-analyzer` 2.5.0 writes its output first and asks for the scope confirmation in the review of that output, where before it asked once before writing and the gate asked again after; `planner-audit` 5.6.0 leaves files the requirements exclude out of the plan; `audit-to-pull-request` 5.5.2 replaces a partial queue left by a finished earlier run instead of adding to it; `audit-response-merger` 3.2.0 deletes its scripts before returning; `tests-audit` and `implementation-audit` 4.4.0 and `architecture-audit` and `contracts-audit` 3.6.0 write the parts of the audit artifact that the transform and the review read (`AgentId`, `Model`, finding title, severity, location) whatever a project's template says. Added later still, without a version change: `audit-response-merger` 4.0.0 and `pr-response-dedup` 2.0.0 no longer remove an entry because of an entry in another file (the merger's `cross_file` merges and the dedup's systemic case are gone), the merger checks that no entry kept by one duplicate group is removed by another, writes indented JSON, breaks the last best-version tie by merge order and compares each partial's `entries_written` with its queue; `pr-response-dedup` 2.1.0 flags cross-file pairs for the reviewer instead, and since 2.0.0 runs no dedup pass when re-dispatched only to complete its review, keeps the log's record of the transform report and threads when they are not listed, never drops a comment the user restored, and makes no edit rather than retyping the queue when it cannot match an entry uniquely; `audit-to-pull-request` 5.6.0 and `pr-response-dedup` 2.0.0 share one rule for when an open thread covers a comment (a higher severity is new substance; a PR-level thread counts when it names the file or code), and the transform anchors a finding with several ranges in one file at its first in-scope range and may name another file when it is part of the point. |
| 4.4 | 2026-12-05 | MOSAIC | The two review artifacts are named after the producing reviewer (`Stage-{Stage}/audit-review-architecture.md`, `Stage-{Stage}/audit-review-contracts.md`, `OrchestrationSemantics.md` R6); `audit-review` no longer hard-codes either name. No routing change. Design Rationale reduced to current behaviour and its reasons; per-agent version history replaced by the "Agent behaviour this workflow relies on" list. Agent changes this version relies on are listed there: neutral repository-relative paths with platform conversion only in the comment interface (`PlatformConventions` project region), PR-level comments for component-level findings, binding user guidance with a User-excluded transform class, severity scales in the auditors' `SeverityDefinitions` regions written into each audit and judged against by `audit-review`, a `Duplicate` review verdict, and Ungrouped files settled at the planner's gate. Added later, without a version change because the region is unchanged (review round of 2026-12-05): the minimum versions rise to those in the list. `pr-response-dedup` 3.1.0 edits the queue with a checked script, writes its log before the edit, re-applies the gate's decisions after the merger rebuilds the queue and can restore what the merger removed (`audit-response-merger` 4.2.0 keeps the content of each merged entry); `pull-request-comment-interface` 2.5.0 reads posted inline comments back and stops after a first comment that landed detached from its file; `pr-requirements-analyzer` 2.7.0 makes `## Audit Scope` authoritative over the user's original text, and `planner-audit` 5.8.0 reads exclusions from it; audit finding titles are unique, and `audit-review` 3.7.0 names a verdict for every check. Design Rationale updated to match; one Open Idea added and one revised. Added later still, without a version change (second review round of 2026-12-05): the seed needs only the PR ID; minimum versions raised for `pr-requirements-analyzer` (marker-bounded enrichment), the architecture and contracts auditors (resumable revisions), `audit-review` (out-of-domain findings kept) and `pr-response-dedup` (gate decisions survive a rebuild, per-pass counts). |

---

## Open Ideas / Dead Ends

Capture ideas that were explored but not adopted, and future improvements worth considering. This prevents the same dead ends from being revisited unknowingly.

**Ideas under consideration:**
- **Stop before posting when the PR head has moved.** The comments carry line numbers of the pinned head commit, but the post row does not read `PullRequestContext.md` and posts onto the PR's current state, so after a push during the run comments can land on shifted lines. The post row could read the artifact, compare the PR's current head with the pinned one, and ask before posting when they differ. Cost: a region change, and the last row, unattended today, becomes able to stop.
- **Check specification citations in the Tests and Implementation groups.** These groups have no review step, so a wrong `[Requirement]` or `[Design]` tag from their audits is posted as fact, and they probably produce the most findings. Options: a specification-only review step in those groups (more invocations per stage), or have the transform drop the tag when the group has no review artifact (cheap, but loses correct citations too).

**Dead ends (tried and rejected):**
- **Fixed tracks alongside the stage block (≤ 3.2).** A fork running whole-PR audits in parallel with the planner's stage block. Not expressible since WorkflowFormat 2.7 (no block entered while a fork is open); replaced by whole-PR stages in 4.0.
- **Cross-file systemic collapse (4.1 to 4.3, until merger 4.0.0 and dedup 2.0.0).** Removing per-file comments when another audit's entry named their file as sharing the issue (`cross_file` in the merger, case (b) in the dedup). Removed because it could lose the last comment on an issue (see "One point per comment, one comment per file") and saved few comments. Replaced by flagging such pairs for the human at the gate (`pr-response-dedup` 2.1.0). Keeping automatic drops with tighter rules (explicit file name, different audit, no entry kept by one group removed by another) was considered and rejected: the model must still tell "`b.py` has the same issue" from a mere mention of `b.py`, and a wrong call loses `b.py`'s comment.
- **One comment per line range with numbered blocks (considered for 4.2).** Combining several problems on the same file and lines into one comment, each block labelled `Fix 1` to `Fix n`, or labelling separate comments `Fix k of n`. Dropped: one comment per problem stays, so each can be answered and resolved on its own, and sorting the queue already puts those comments next to each other.
