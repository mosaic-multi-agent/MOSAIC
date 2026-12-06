---
version: "4.6"
name: "Brownfield PR Audit Workflow"
description: "Audit quality of existing code for PR review — multi-pass research, plan-driven staged audits with 4 types, a per-audit PR comment transform, cross-audit deduplication of the merged comment queue, a final human-gated review, and post."
hint: "Lets AI take part as a reviewer on a live pull request. The audit stages are field-used against real PRs; the comment pipeline after them (merged-queue dedup, neutral paths, read-back and head check on posting) is new in 4.1–4.6 and not yet field-proven. Seed: a user-written Requirements.md with the PR ID. The PR's source branch must be checked out at its pushed head and left there until the comments are posted."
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

<Workflow type="core" name="brownfield-pr-audit" version="4.6">
## Brownfield PR Audit Workflow

**Use when:** Audit quality of **existing code** for PR review — multi-pass research, plan-driven staged audits of 4 types running in parallel, a per-audit PR comment transform, cross-audit deduplication of the merged comment queue with a final human-gated review that drops redundant comments, and post.

| Phase | Subagent | HITL | On Success | On Findings | Input | Output |
|-------|----------|:----:|------------|-------------|-------|--------|
| RESEARCH | pull-request-comment-interface(retrieve) | FALSE | NEXT | - | Requirements.md | PullRequestComments.md, PullRequestResponses.md, PullRequestContext.md |
| RESEARCH | pr-requirements-analyzer | TRUE | NEXT | - | Requirements.md, PullRequestComments.md, PullRequestContext.md | Requirements.md |
| RESEARCH | codebase-research | FALSE | NEXT | - | Requirements.md | Research.md |
| PLANNING | planner-audit | TRUE | NEXT | - | Requirements.md, Research.md | AuditPlan.md, Stage-*/AuditPlan.md, Stage-*/AuditProgress.md |
| RESEARCH | codebase-research(architecture) | FALSE | NEXT | - | Requirements.md, Research.md, AuditPlan.md, Stage-*/AuditPlan.md | ResearchArchitecture.md |
| RESEARCH | codebase-research(contracts) | FALSE | [Stage] | - | Requirements.md, Research.md, AuditPlan.md, Stage-*/AuditPlan.md, ResearchArchitecture.md | ResearchContracts.md |
| EXECUTION.[Stage].Tests | tests-audit | FALSE | NEXT | - | Requirements.md, Research.md, Stage-{Stage}/AuditPlan.md, Stage-{Stage}/AuditProgress.md | Stage-{Stage}/TestsAudit.md, Stage-{Stage}/AuditProgress.md |
| EXECUTION.[Stage].Tests | audit-to-pull-request(tests) | FALSE | COMPLETE | - | Requirements.md, PullRequestContext.md, PullRequestResponses.md, Stage-{Stage}/TestsAudit.md | Stage-{Stage}/PullRequestResponses.md, Stage-{Stage}/TransformReport.md |
| EXECUTION.[Stage].Implementation | implementation-audit | FALSE | NEXT | - | Requirements.md, Research.md, Stage-{Stage}/AuditPlan.md, Stage-{Stage}/AuditProgress.md | Stage-{Stage}/ImplementationAudit.md, Stage-{Stage}/AuditProgress.md |
| EXECUTION.[Stage].Implementation | audit-to-pull-request(impl) | FALSE | COMPLETE | - | Requirements.md, PullRequestContext.md, PullRequestResponses.md, Stage-{Stage}/ImplementationAudit.md | Stage-{Stage}/PullRequestResponses.md, Stage-{Stage}/TransformReport.md |
| EXECUTION.[Stage].Architecture | architecture-audit | FALSE | NEXT | - | Requirements.md, Research.md, ResearchArchitecture.md, Stage-{Stage}/AuditPlan.md, Stage-{Stage}/AuditProgress.md | Stage-{Stage}/ArchitectureAudit.md, Stage-{Stage}/AuditProgress.md |
| EXECUTION.[Stage].Architecture | audit-review(architecture) | FALSE | NEXT | architecture-audit | Requirements.md, Research.md, ResearchArchitecture.md, Stage-{Stage}/ArchitectureAudit.md | Stage-{Stage}/audit-review-architecture.md |
| EXECUTION.[Stage].Architecture | audit-to-pull-request(architecture) | FALSE | COMPLETE | - | Requirements.md, PullRequestContext.md, PullRequestResponses.md, Stage-{Stage}/ArchitectureAudit.md, Stage-{Stage}/audit-review-architecture.md | Stage-{Stage}/PullRequestResponses.md, Stage-{Stage}/TransformReport.md |
| EXECUTION.[Stage].Contracts | contracts-audit | FALSE | NEXT | - | Requirements.md, Research.md, ResearchContracts.md, Stage-{Stage}/AuditPlan.md, Stage-{Stage}/AuditProgress.md | Stage-{Stage}/ContractsAudit.md, Stage-{Stage}/AuditProgress.md |
| EXECUTION.[Stage].Contracts | audit-review(contracts) | FALSE | NEXT | contracts-audit | Requirements.md, Research.md, ResearchContracts.md, Stage-{Stage}/ContractsAudit.md | Stage-{Stage}/audit-review-contracts.md |
| EXECUTION.[Stage].Contracts | audit-to-pull-request(contracts) | FALSE | COMPLETE | - | Requirements.md, PullRequestContext.md, PullRequestResponses.md, Stage-{Stage}/ContractsAudit.md, Stage-{Stage}/audit-review-contracts.md | Stage-{Stage}/PullRequestResponses.md, Stage-{Stage}/TransformReport.md |
| REVIEW | audit-response-merger | FALSE | NEXT | - | PullRequestResponses.md, Stage-*/PullRequestResponses.md, Stage-*/TransformReport.md | PullRequestResponses.md, AuditTransformReport.md |
| REVIEW | pr-response-dedup | TRUE | NEXT | - | PullRequestResponses.md, PullRequestComments.md | PullRequestResponses.md, PullRequestResponsesDedupLog.md |
| COMPLETION | pull-request-comment-interface(post) | FALSE | COMPLETE | - | PullRequestResponses.md, PullRequestContext.md | PullRequestResponses.md, PullRequestComments.md |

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
    TAP & IAP & AAP & CAP --> MRG["audit-response-merger<br/>consolidate partial queues, sort by file and line"]
    MRG --> DED["pr-response-dedup [HITL]<br/>whole-queue dedup and open-thread check"]
    DED --> POST["pull-request-comment-interface(post)<br/>stops if the PR head moved"]
    POST --> DONE(["Audit comments posted on the PR"])
```

---

## Design Rationale

The purpose is simple: let AI take part as a reviewer on a live pull request, posting real PR comments. The rest of the workflow exists to serve that one integration point: bringing the PR's existing threads in, and posting audit findings back out as comments that stay attributed to the audit that wrote them. How each agent does its part is in the agent; this section records why the workflow is shaped as it is.

**Field status.** The audit stages have been used against real PRs with sufficient quality. The comment pipeline after them was rebuilt in 4.1–4.6 and has not yet had a field run.

**Seed.** `Requirements.md` is user-written and needs only the PR ID. Branches and pinned commits come from the platform via the retrieve row. Audit scope, focus areas and a specification path are optional; the user confirms or adjusts the scope at the analyzer's gate, after seeing the PR's changed files and existing threads. That gate is the only place exclusions are decided: every later agent reads them from the requirements' `## Audit Scope`, so a scope decided anywhere else would not reach them. The planner's gate settles only files whose audit only the user can decide.

**Workspace.** The audits read the working tree, while comment line numbers come from the diff between the pinned commits. The PR's source branch must therefore be checked out at the pinned head and left there until posting. The analyzer checks this at the first gate. A file the plan lists that has disappeared stops its stage with `NEEDS_CLARIFICATION`, because it means the checkout changed during the run.

**PR scope is pinned.** The retrieve row records the PR's base and head commits once, and every later diff uses them. Diffing the live branches in each row would let a push during the run give the planner and the transforms different file lists, and would have parallel transforms fetching in one checkout. A push during the run is not picked up: the run audits the state it started from, which is what its comments' line numbers refer to. Before posting anything, the poster compares the PR's current head with the pinned one; when they differ it posts nothing and stops with `NEEDS_CLARIFICATION`, so comments never land on shifted lines. The run still assumes the branch is untouched; the check makes that assumption cheap to verify instead of trusted. The poster checks only when its row lists `PullRequestContext.md`; `brownfield-pr-fix` deliberately does not, because there the head is expected to move.

**Every audit is a stage (4.0).** WorkflowFormat forbids entering a block while a fork is open, so the earlier fixed whole-PR tracks became stages: the planner always adds one whole-PR `Architecture` and one whole-PR `Contracts` stage beside its file stages, and adds focused `Architecture` and `Contracts` stages for clusters that warrant them, so several stages write a same-named `ArchitectureAudit.md` or `ContractsAudit.md`, told apart by their stage folder. The whole-PR audits could be plain rows before or after the block, which the format allows; they are stages because stages run in parallel with the file stages, and because the planner can then add focused stages where they are warranted. The whole-PR stages list every file the planner is to plan, so they are complete even when planning stops part-way; a file the user leaves out at the planner gate is removed from every stage. All audits run in parallel inside one block, with one group per audit type picked by the stage's `Approach`. Stage size is bounded by `planner-audit`'s `StageSizeLimit` project region; the whole-PR stages are exempt because their audit is high-level, and a single file above the limit forms its own stage. An agent that runs out of room returns `PARTIALLY_DONE` with a record of what it has done, and the next invocation continues from that record; the Architecture and Contracts auditors also record their component and dependency map there, so files audited later are still judged against the whole structure. The record is required: the orchestrator counts `PARTIALLY_DONE` toward no limit, so without it oversized work would start over every time.

**Human gates early, then unattended.** The user approves the PR analysis and the audit plan up front. The focused research and every audit then run without intervention until the comment queue is presented for approval before posting. The focused research passes read the plan, so they see the stages they research for and the scope the user approved; that is why they run after planning. Contracts research reads the architecture research, so the two run in sequence, before the block.

**Auditors read whole files.** No auditor row reads the PR scope or the diff, by decision. An auditor judges the code as it stands, without having to tell new lines from old; the transform, which holds the hunks, decides afterwards which findings touch the PR's change and holds back the rest. This costs some auditor effort on unchanged code and is the price of keeping every auditor's judgment about code quality only.

**Reviewed groups.** The Architecture and Contracts groups carry an `audit-review` step whose fix target is the audit in the same group, so their findings are verified before they become comments. The Tests and Implementation groups have no review step, by decision: reviewing every one of their stages is expensive, and their audits rarely err. Their findings are checked only at the dedup gate. Each review artifact is named after its reviewer row, so the two never share a name.

**Review verdicts reach the transform.** Normally the review is clean before the transform runs. When the run goes on with a verdict still open, for example after a human continues past the review loop limit, a `False Positive` finding is held back rather than posted. Every other verdict changes nothing, because only the auditor revises a finding.

**The user's guidance is binding.** Beyond the PR ID, `Requirements.md` is the user's free channel into the run. Its content cannot be known when the agents are written, so they have rules for kinds of guidance, not for expected content. Every auditor, reviewer and transform reads it. The transform is the last agent that applies it before the queue.

**One owner for every "already said" decision.** Several audit types read the same files, so one issue often reaches the queue several times. A field run posted 105 comments of which 12–15 were duplicates. Every removal of a comment because another comment or an open PR thread already makes its point is made by `pr-response-dedup`. It reads the whole consolidated queue and the threads in one window (about 105 entries fit comfortably), and logs each removal in full at the one human gate. Splitting this judgment across the merger, the dedup and the transform, as before 4.5, duplicated its rules in three agents and left some removals out of the reviewer's sight. The transform holds back only findings outside the PR's scope, `False Positive` findings and findings the user excluded, and lists them in its report; the merger consolidates these reports into `AuditTransformReport.md`. Hold-backs are recorded there but deliberately not shown at the human gate: if the transform's classification proves untrustworthy, the remedy is a review step for the transform, not a larger gate. The merger only consolidates and sorts, with scripts, so it scales to dozens of partial files. Duplicates are removed as whole entries, the best kept verbatim, so every posted sentence stays attributed to its audit. When unsure, both entries stay: a repeat left in can be removed at the gate, a wrong removal is invisible.

**One point per comment, one comment per file.** The transform writes one entry per point per in-scope file, so every comment can be read, answered and resolved on its own, at its code. For the same reason no entry is ever removed because of an entry on another file: an issue found in several files keeps a comment in each. Removing such comments was tried and rejected (Dead Ends). Cross-file repeats are flagged in the dedup log for the human instead.

**Component-level findings become PR-level comments.** Some architecture findings are about a component, not a line. Forcing a line anchor would misplace them, and dropping them would lose the whole-PR stages' highest-level output. They are posted as PR-level comments when the PR changes a file under the component.

**Paths are neutral; the platform lives at the boundary.** Every artifact holds repository-relative paths and `open`/`resolved` statuses. Only `pull-request-comment-interface` talks to the platform and converts, guided by its `PlatformConventions` project region, empty in the catalog. Some platforms accept a wrong path silently and post the comment detached from its file; Azure DevOps, for example, needs a leading `/`. A posted comment stays on the PR until a person deletes it, so the poster reads every inline comment back and stops at the first one it cannot confirm is attached. At most one comment lands misplaced before the run stops for a human. On a platform whose responses do not show a comment's position, the deployment fills `PlatformConventions` with how to confirm it.

**One human gate before posting.** Approving a raw queue of 100+ comments is not a practical review. Approving a short dedup log plus the pruned queue is. The poster is unattended because it posts exactly the queue the human just approved. When the poster stops, on a moved head or on a comment it cannot confirm, the orchestrator escalates, because the post row has no fix target. The same holds when the merger finds a transform output it cannot consolidate, such as a half-written or unpaired one: its findings concern block rows, which a row after the block cannot target.

**Comments on the same file sit together.** The merger sorts the queue by file and line, so the gate reviews it file by file and the PR's activity list shows comments on one file together. The order is a convenience, not a contract; no agent checks it.

**The root queue has several writers.** `PullRequestResponses.md` is written empty by retrieval, consolidated by the merger, pruned by the dedup and drained by the poster. The transforms read it only for its schema and PR context, never its entries. If the merger rebuilds the queue, for example after a stage added by a fix, the dedup reads its log and re-applies the user's earlier decisions; its own automatic removals may be judged again. A rebuild is rare and is followed by the gate again, so this costs a second look, not a lost decision. No row after the block has a fix target, so a rebuild happens only when a human directs it.

**The poster refreshes the comments artifact.** After posting, it re-fetches the PR's threads into `PullRequestComments.md`. An agent writes only the artifacts its row lists, so the post row lists it as an output.

### Pattern: script-mediated context scaling via schema-conformant JSON artifacts

`audit-response-merger` consolidates the partial queues and transform reports of every parallel `audit-to-pull-request` instance. That can be 30+ files with hundreds of entries, too many to read into one context. The pattern has two parts:

1. **Producers write JSON embedded in markdown, conforming to a schema they read from a template artifact.** The transform reads the queue schema from the template retrieval writes, and writes its report with the same keys in every instance.
2. **The consumer learns the shape from one sample, then scripts the rest.** The merger reads one partial of each type and processes every file with scripts. Semantic judgment is left to an agent that can hold the result in one window: here the dedup, after consolidation.

The dependency this creates is that every producer instance writes the same shape; otherwise the consumer is back to reading each file. The pattern applies whenever a fan-out produces more partial output than a merging agent could read.

### Agent behaviour this workflow relies on

The behaviour described above holds from these agent versions on. Earlier versions lack parts of it; their history is in the agents' own records and the release changelog, not here.

| Agent | Minimum version |
|---|---|
| `pull-request-comment-interface` | 3.3.0 |
| `pr-requirements-analyzer` | 3.2.1 |
| `codebase-research` | 4.7.1 |
| `planner-audit` | 6.3.1 |
| `tests-audit`, `implementation-audit` | 4.8.2 |
| `architecture-audit`, `contracts-audit` | 4.3.2 |
| `audit-review` | 3.10.2 |
| `audit-to-pull-request` | 6.3.0 |
| `audit-response-merger` | 5.1.2 |
| `pr-response-dedup` | 4.3.0 |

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
| 4.4 | 2026-12-05 | MOSAIC | The two review artifacts are named after the producing reviewer (`Stage-{Stage}/audit-review-architecture.md`, `Stage-{Stage}/audit-review-contracts.md`, `OrchestrationSemantics.md` R6); `audit-review` no longer hard-codes either name. No routing change. Design Rationale reduced to current behaviour and its reasons; per-agent version history replaced by the "Agent behaviour this workflow relies on" list. Agent changes this version relies on are listed there: neutral repository-relative paths with platform conversion only in the comment interface (`PlatformConventions` project region), PR-level comments for component-level findings, binding user guidance with a User-excluded transform class, severity scales in the auditors' `SeverityDefinitions` regions, written into each architecture and contracts audit and judged against by `audit-review`, a `Duplicate` review verdict, and Ungrouped files settled at the planner's gate. Added later, without a version change because the region is unchanged (review round of 2026-12-05): the minimum versions rise to those in the list. `pr-response-dedup` 3.1.0 edits the queue with a checked script, writes its log before the edit, re-applies the gate's decisions after the merger rebuilds the queue and can restore what the merger removed (`audit-response-merger` 4.2.0 keeps the content of each merged entry); `pull-request-comment-interface` 2.5.0 reads posted inline comments back and stops after a first comment that landed detached from its file; `pr-requirements-analyzer` 2.7.0 makes `## Audit Scope` authoritative over the user's original text, and `planner-audit` 5.8.0 reads exclusions from it; audit finding titles are unique, and `audit-review` 3.7.0 names a verdict for every check. Design Rationale updated to match; one Open Idea added and one revised. Added later still, without a version change (second review round of 2026-12-05): the seed needs only the PR ID; minimum versions raised for `pr-requirements-analyzer` (marker-bounded enrichment), the architecture and contracts auditors (resumable revisions), `audit-review` (out-of-domain findings kept) and `pr-response-dedup` (gate decisions survive a rebuild, per-pass counts). |
| 4.5 | 2026-12-05 | MOSAIC | Simplification pass: all twelve agents rewritten around their goals, the contracts between them and the user-protecting invariants, at about half their former length. `pr-response-dedup` alone now judges same-point comments and open-thread coverage, so its row no longer reads `AuditTransformReport.md` and the four `audit-to-pull-request` rows no longer read `PullRequestComments.md`; the merger only consolidates and sorts. No routing change. Description and **Use when:** corrected; hint shortened; Design Rationale reduced to the workflow's reasons. Minimum versions raised. |
| 4.6 | 2026-12-05 | MOSAIC | Fix round on the review. The post row reads `PullRequestContext.md`, so the poster stops before posting when the PR head has moved (former Open Idea). The focused research rows read `AuditPlan.md` and `Stage-*/AuditPlan.md`, so they concentrate on the Architecture and Contracts stages. The merger row lists the root queue as an Input. No routing change. Design Rationale now records: transform hold-backs are deliberately not gated; Tests and Implementation stay unreviewed by decision (former Open Idea); focused stages, and why the whole-PR audits are stages; a queue rebuild is only human-directed. The 4.4 row's severity-scale wording corrected. Minimum versions raised for every agent changed in the round. Added later, without a version change because the region is unchanged (review of 2026-12-05, approved fixes): minimum versions raised for `pr-requirements-analyzer` 3.2.0 (owns the requirements file and preserves the user's original text in a closing section, so the protocol's approval stamp no longer conflicts with its constraints), `planner-audit` 6.3.0 (a file the user leaves out that a started or completed stage already covers is put to the user, not resolved alone), `audit-to-pull-request` 6.2.1 (typed transform report fields) and `pr-response-dedup` 4.2.0 (removal by position, one copy per decision; a same-point entry that adds something is kept as undecided; numbered review list and whole-set requests). Added later, without a version change (review of 2026-12-06): minimum versions raised for all twelve agents — file-level comments for findings on a file without lines, exclusions read from `## Audit Scope`, PR-level/file same-point pairs flagged, undecided pairs numbered per entry at the gate, superseded removal records after a queue rebuild, refusal vs. tool failure on posting. |

---

## Open Ideas / Dead Ends

Capture ideas that were explored but not adopted, and future improvements worth considering. This prevents the same dead ends from being revisited unknowingly.

**Ideas under consideration:**
- **Untested changed code is never audited.** `planner-audit` creates a Tests stage only for a cluster that has test files, and `tests-audit` audits test files, so a PR that adds code without tests cannot get a "no tests" comment. Options: (a) the planner also creates a Tests stage for an implementation-only cluster, listing its implementation files, and `tests-audit` reports missing tests for code in scope; (b) `implementation-audit` gets a coverage-absence area; (c) declare missing tests out of scope by decision. Raised in the review of 2026-12-05 (WF-1).

**Dead ends (tried and rejected):**
- **Fixed tracks alongside the stage block (≤ 3.2).** A fork running whole-PR audits in parallel with the planner's stage block. Not expressible since WorkflowFormat 2.7 (no block entered while a fork is open); replaced by whole-PR stages in 4.0.
- **Cross-file systemic collapse (4.1 to 4.3).** Removing per-file comments when another audit's entry named their file as sharing the issue. Removed because it could lose the last comment on an issue (see "One point per comment, one comment per file") and saved few comments; such pairs are flagged for the human at the gate instead. Tighter automatic rules were considered and rejected: the model must still tell "`b.py` has the same issue" from a mere mention of `b.py`, and a wrong call loses `b.py`'s comment.
- **One comment per line range with numbered blocks (considered for 4.2).** Combining several problems on the same file and lines into one comment, each block labelled `Fix 1` to `Fix n`, or labelling separate comments `Fix k of n`. Dropped: one comment per problem stays, so each can be answered and resolved on its own, and sorting the queue already puts those comments next to each other.
- **Deduplication split across three agents (4.1 to 4.4).** The merger judged script-linked candidate groups, the transform dropped findings covered by open threads, and the dedup judged the whole queue. Each carried its own copy of the same-point rules, the copies drifted, and the transform's and merger's removals were hard or impossible for the human to see at the gate. Replaced in 4.5 by one owner, `pr-response-dedup`.
