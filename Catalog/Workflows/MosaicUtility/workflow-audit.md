---
version: "2.0"
name: "Workflow Audit Workflow"
description: "Audit an existing workflow in MOSAIC's catalog or another target catalog, and every subagent it routes to, against MOSAIC's standard and, where supplied, its past runs, and turn the reviewed, human-approved findings into a Requirements.md for a workflow-build run."
hint: "The read-only audit half of an audit-and-fix pair: you start workflow-build by hand with the Requirements.md it writes. Reads the standard from a MOSAIC repository and audits a workflow in the target catalog you name (MOSAIC's own catalog by default), judging each agent in the conformance mode its catalog has. Needs no file to start; the first agent asks you for everything. Costs one plan review per planning round, and one audit-and-review loop per subagent or group of related subagents, plus one for the workflow file."
author: MOSAIC
id: workflow-audit
referenced_agents:
  - workflow-audit-scope
  - workflow-audit-planner
  - workflow-audit-plan-review
  - workflow-file-audit
  - workflow-audit-review
  - subagent-file-audit
  - workflow-audit-merger
  - approval-presenter
  - workflow-audit-seed-writer
artifacts:
  - AuditScope.md
  - AuditPlan.md
  - AuditGateRounds.md
  - Audit-*/AuditPlan.md
  - workflow-audit-plan-review.md
  - Audit-{Audit}/AuditPlan.md
  - Audit-{Audit}/WorkflowAudit.md
  - Audit-{Audit}/workflow-audit-review-workflow.md
  - Audit-{Audit}/SubagentAudit.md
  - Audit-{Audit}/workflow-audit-review-subagent.md
  - Audit-*/WorkflowAudit.md
  - Audit-*/SubagentAudit.md
  - Audit-*/workflow-audit-review-workflow.md
  - Audit-*/workflow-audit-review-subagent.md
  - AuditReport.md
  - approval-presenter.md
  - Requirements.md
---

<Workflow type="core" name="workflow-audit" version="2.0">
## Workflow Audit Workflow

**Use when:** Auditing an existing workflow in MOSAIC's catalog or another target catalog, together with every subagent it routes to, against MOSAIC's standard and optionally against material from its past runs, to produce human-approved findings and a Requirements.md from which a workflow-build run fixes them.

| Phase | Subagent | HITL | On Success | On Findings | Input | Output |
|-------|----------|:----:|------------|-------------|-------|--------|
| RESEARCH | workflow-audit-scope | TRUE | NEXT | - | - | AuditScope.md |
| PLANNING | workflow-audit-planner | FALSE | NEXT | - | AuditScope.md | AuditPlan.md, AuditGateRounds.md, Audit-*/AuditPlan.md |
| PLANNING | workflow-audit-plan-review | FALSE | [Audit] | workflow-audit-planner | AuditScope.md, AuditPlan.md, AuditGateRounds.md, Audit-*/AuditPlan.md | workflow-audit-plan-review.md |
| EXECUTION.[Audit].Workflow | workflow-file-audit | FALSE | NEXT | - | Audit-{Audit}/AuditPlan.md | Audit-{Audit}/WorkflowAudit.md |
| EXECUTION.[Audit].Workflow | workflow-audit-review(workflow) | FALSE | COMPLETE | workflow-file-audit | Audit-{Audit}/AuditPlan.md, Audit-{Audit}/WorkflowAudit.md | Audit-{Audit}/workflow-audit-review-workflow.md |
| EXECUTION.[Audit].Subagent | subagent-file-audit | FALSE | NEXT | - | Audit-{Audit}/AuditPlan.md | Audit-{Audit}/SubagentAudit.md |
| EXECUTION.[Audit].Subagent | workflow-audit-review(subagent) | FALSE | COMPLETE | subagent-file-audit | Audit-{Audit}/AuditPlan.md, Audit-{Audit}/SubagentAudit.md | Audit-{Audit}/workflow-audit-review-subagent.md |
| REVIEW | workflow-audit-merger | FALSE | NEXT | - | AuditPlan.md, Audit-*/AuditPlan.md, Audit-*/WorkflowAudit.md, Audit-*/SubagentAudit.md, Audit-*/workflow-audit-review-workflow.md, Audit-*/workflow-audit-review-subagent.md | AuditReport.md |
| REVIEW | approval-presenter | TRUE | NEXT | workflow-audit-planner | AuditReport.md | AuditReport.md, approval-presenter.md |
| COMPLETION | workflow-audit-seed-writer | FALSE | COMPLETE | - | AuditReport.md | Requirements.md |

**Blocks:**

| Block | Source | Section |
|-------|--------|---------|
| Audit | AuditPlan.md | Audits |

**Groups:**

| Block | Approach | Groups |
|-------|----------|--------|
| Audit | Workflow | Workflow |
| Audit | Subagent | Subagent |
</Workflow>

---

## Flow

Solid arrows: the happy path (`On Success`). Dotted arrows: where findings usually go (`On Findings`). `[HITL]`: a human stop. Every audit unit runs exactly one group, picked by its `Approach`; all units run in parallel.

```mermaid
flowchart TD
    SC["workflow-audit-scope [HITL]<br/>AuditScope.md: MOSAIC root, target catalog, target workflow,<br/>agents with their conformance mode, evidence entries, focus, trigger"] --> PL["workflow-audit-planner<br/>AuditPlan.md: units, Plan Coverage;<br/>AuditGateRounds.md: each gate round's objections and report items;<br/>a plan per unit carrying that unit's scope"]
    PL --> PR["workflow-audit-plan-review"]
    PR -. findings .-> PL
    subgraph AUDIT["Audit block: one iteration per audit unit, Approach picks the group"]
        subgraph WF["Workflow group"]
            WA["workflow-file-audit"] --> WR["workflow-audit-review(workflow)"]
            WR -. findings .-> WA
        end
        subgraph SA["Subagent group"]
            SAA["subagent-file-audit"] --> SR["workflow-audit-review(subagent)"]
            SR -. findings .-> SAA
        end
    end
    PR --> WA & SAA
    WR & SR --> MG["workflow-audit-merger<br/>AuditReport.md: findings, standard problems apart,<br/>plan coverage, evidence basis per unit"]
    MG --> AP["approval-presenter [HITL]"]
    AP -. re-audit requests: planner adds re-audit units .-> PL
    AP --> SW["workflow-audit-seed-writer<br/>Requirements.md for workflow-build"]
    SW --> DONE(["Approved report and a Requirements.md for workflow-build"])
```

---

## Design Rationale

**Why this workflow exists.** `workflow-build` designs and fixes workflows well once it knows what to change; nothing in the catalog finds what is wrong with a workflow that already exists. This workflow is that front end: it audits one workflow and every subagent its table routes to, and hands the approved findings to `workflow-build` as its `Requirements.md`. It does not fix anything itself. A combined audit-and-fix workflow would duplicate every row of `workflow-build`. The user starts the fix run by hand, because a workflow cannot start another workflow. The pair follows the `brownfield-pr-audit` / `brownfield-pr-fix` split.

**Standard from MOSAIC, target from any catalog.** `workflow-build` builds into MOSAIC's own catalog or another target catalog, so its front end audits either. The scope dialogue settles two places: the MOSAIC root, from which every agent reads the standard, and the target catalog, MOSAIC's own `Catalog/` folder by default, in which the target workflow and its agents are resolved through that catalog's index and registries. A workflow in another catalog may route to MOSAIC's agents, which are deployed alongside, so an agent the target catalog's registries do not list is resolved through MOSAIC's. Each agent is judged in the conformance mode `AgentTemplateArchitecture.md` §9.2 gives its catalog: strict for MOSAIC's own agents, lenient for anyone else's. The scope records the mode with each agent, so the auditor and the reviewer apply the same one. Both places travel in every header down to the fix run's `Requirements.md`, in the form its requirements step reads. A file under the MOSAIC root is named by its path under the root, any other by its absolute path, so an audit of MOSAIC's own catalog reads as it always did.

**Read-only, and the standard stays outside.** No agent of this workflow writes anything but its own run artifacts. The audit measures against the design documents under `Development/Designs/`, the `mosaic-workflow-design` and `mosaic-subagent-authoring` skills, and the target's own goal and Design Rationale. A suspected problem in that standard is reported in its own section of the report for the user, never put into the requirements for the fix run: the standard is human-owned, and a fix run told to change it would let the standard drift with the thing measured against it. The utility agents are neither the standard nor touched.

**No file to start; everything in dialogue.** The run has no seed. `workflow-audit-scope` asks the user for the MOSAIC root, the target catalog, the target workflow, the focus, the reason for auditing now and any past-run material, reads the target's table to list every subagent it routes to (an agent the table routes to but `referenced_agents` omits is in scope too, with the disagreement recorded), and has the user confirm all of it before any audit work is spent. Its row is gated, so the review of its output is the confirmation; the agent itself makes sure of the confirmation even on a dispatch that carries no review. A seed file would have to be either required, which forces a file for a few answers, or a wildcard the table shows as an input although it may match nothing, which reads as mandatory.

**Past-run material by path, recorded as entries.** Past runs make the audit sharper, and they are optional. Agents may not read any `Orchestration-*` folder but their own run's, and a file in the run's own folder reaches an agent only when the table lists it as an Input, which reads as mandatory for material that may not exist. So the user copies the artifacts and logs they want audited into a folder outside every `Orchestration-*` folder, and gives its path in the scope dialogue. A run's logs hold hundreds of files, so the scope records evidence as entries - a file, or a folder with its file count and what it holds - which the user confirms in one question; every file under an accepted path is covered by exactly one entry, or left out by the user's explicit decision. The plans carry entries in the same form, and an auditor lists the files inside a folder entry itself. Supplying none is valid: the audit then has no run evidence.

**One planner decides the units, and a reviewer checks the plans.** `workflow-audit-planner` writes the block schedule: exactly one `Workflow` unit for the workflow file, and `Subagent` units that each cover one subagent, or a few that share a contract (a creator and its reviewer, a schedule's producer and its consumers) when together they fit one auditor's window. Auditing related agents together lets the auditor check the contract between them from both sides; a contract between a part and a neighbour in another unit is listed for checking too. Every later row works only from the plans, so the planner's open-ended work - grouping agents, choosing which evidence a `Subagent` unit receives, and on a re-audit mapping the user's free-text objections to findings and units - is checked before any audit runs, by `workflow-audit-plan-review`, a reviewer whose findings go back to the planner. The mechanical part is made visible as well: the plan carries a coverage table naming, for every agent, the workflow file, every evidence entry, and on a re-audit every objection and every re-examined finding, the units that carry it; the merger copies that table into the report, so the user sees at the gate what each unit received. On a re-audit neither the reviewer nor the planner, when the reviewer sends its plans back, can read the report or the approval record: they are written after both rows, and a send-back carries only the reviewer's findings and the planner's own earlier outputs. The planner therefore copies, for each gate round, the objections verbatim, any answer it used to map one, and the report's findings, standard problems and merges verbatim into its own artifact `AuditGateRounds.md`. The reviewer judges the mapping and every contested item a re-audit unit carries against that copy, and the planner fixes a re-audit unit from it. What no row checks is the planner's copy of the report itself; it is a wholesale mechanical copy, and that residual risk is accepted. No human stop sits on the plan: the user confirmed the scope already, and the coverage reaches them in the report.

**Each agent gets its context from the plan before it, and only that.** Only the planner and its reviewer read `AuditScope.md`. The planner writes into each unit's plan what that unit's auditor and reviewer need: the MOSAIC root, the target catalog, the target, the unit's parts with their conformance mode, related files and contracts, the scope notes and run evidence that concern them, the focus and the trigger context. It heads the block schedule with the run's scope for the merger, whose report header in turn gives the requirements writer the root, the target catalog and the target. No agent after the planner receives the whole scope, and every agent reads its scope from the one artifact it works from. The planner judges which evidence concerns a unit from the confirmed descriptions, paths and names, opening a file only where those leave it unclear, and checks that each entry exists rather than reading it; where it is unsure, it gives the entry to the unit. The `Workflow` unit, which audits the whole workflow's behaviour, receives every evidence entry.

**Two auditors, one reviewer.** Judging a workflow table and judging an agent file need different guidance: the format's validity rules, shapes, gates and fix targets on one side; the template architecture, the protocol and authoring craft on the other. So there are two auditors, `workflow-file-audit` and `subagent-file-audit`, picked per unit by group, each using both skills, since each judges the fit with the other side. The existing reviewers (`workflow-review`, `subagent-review`, `workflow-verification`) judge fresh work against a creator's spec, and `audit-review` is built for code, so all are left untouched and the audit has dedicated agents. One reviewer, `workflow-audit-review`, checks every audit for evidence accuracy, false positives and severity calibration, and checks the suspected standard problems in the same pass. Its two rows carry the auditor's kind as qualifier, so each review artifact names what it reviewed. Its findings go to the auditor that wrote the audit, which revises or defends each finding.

**The auditors meet the reviewer's bar before writing.** Most revision rounds of the first run were spent on claims and counts the quoted evidence did not show. Each auditor therefore checks every claim and count an item states against its quoted evidence, re-read at its location, by the same test the reviewer's Evidence Wrong verdict applies, and a revision checks the text it adds as well as what a verdict named. Every change to an item between rounds is logged, verdict or not, so the reviewer re-checks what changed and keeps an earlier Confirmed verdict only on an item the log shows unchanged. The two auditors carry these rules in the same words, because they share the reviewer.

**Evidence read by a stated rule, and Complete says what it rests on.** A unit's evidence can be far larger than one window, and the `Workflow` unit, whose one part is the whole workflow, receives all of it. So being given to a unit is never by itself a reason to read a file in full. An auditor reads in full the run's execution record and each file that the plan's note, a search hit or a file already read ties to a specific matter it checks; it searches every other file for its parts and the matters under check, and skips only what it cannot search, saying why. Its Coverage always names what it read in full, searched or skipped, so `Complete` means every criterion was checked on the evidence that Coverage states. For a re-audit that names findings, `Complete` means those findings were re-examined, and Coverage says so. The merger carries each unit's evidence basis into the report.

**Severity is one method in three agents.** The user's standing problem with earlier reviews was unstable severity. Both auditors and the reviewer rate by trigger, likelihood and consequence, the method of `workflow-requirements-review` and `subagent-review`, from one shared table, so a breakage that practically never happens cannot come out CRITICAL, and the reviewer judges a rating by the same table the auditor used.

**Merge, gate, then write the requirements.** The merger consolidates every unit's reviewed findings and standard problems into `AuditReport.md`, keeping the two apart, removing duplicates across units, and accounting for every unit finding by ID so that nothing disappears unseen. The human approves that report once, at the only gate after the scope; there is no gate per unit or per review round. The requirements for the fix run are written only after approval, by their own row: writing them before would put material at the gate that the user did not want to judge there (which findings to fix is decided in `workflow-build`'s requirements dialogue), and a re-audit would throw them away. The merged report has no agent review of its own: every finding in it was reviewed in its unit, and the merger's accounting is visible at the gate.

**Re-audit returns to the planner.** At the gate the user approves or names parts or findings to re-audit, with a reason. `approval-presenter` records that as objections, and its fix target is the planner, which adds re-audit units carrying the user's reason and the contested findings, together with every finding the merger merged into a contested one; completed units are frozen and never run again. The plan review runs again on the new units, the block is entered again and runs only them, the merger rebuilds the report with each re-audit's results replacing the findings it re-examined, and the report returns to the gate. Every objection becomes a re-audit, the only answer besides approval that the gate offers: an objection to how a finding is worded is a re-audit of that finding, whose auditor rewrites it under review, and an objection to a merge is a re-audit of the findings concerned, whose results the merger never merges with another item. The merger itself never rewords a finding or takes instructions from the gate.

**What the user writes into the report at the gate travels as an objection.** The report is the gate row's output, so a user can edit it while it is presented. `approval-presenter` re-reads what it presented before it stamps; when the user has changed it, it tells the user and records the change in the user's words in the approval record, as an objection or, where the user says it asks for no change, a remark - unless the user explicitly approves the report as it now stands. An objection reaches the re-audit verbatim through the planner, so a note the user wrote reaches the auditor. The edited file itself is not kept: the merger rebuilds the report from the unit audits and takes no input from the gate. This is `approval-presenter`'s general rule for an artifact changed during its gate, the same in every workflow that uses it; this workflow adds no gate behaviour of its own.

**The output is the fix run's `Requirements.md`.** It is named as `workflow-build` expects its seed, so the user hands it over unchanged. It is the one `Requirements.md` an agent writes, a deliberate exception to the convention that requirements are user-authored: its content is the findings the user approved at the gate, no row of this run reads it, and in the fix run `workflow-requirements` challenges it with the user before anything is built. Its header names the MOSAIC root, the target catalog and the change in the form `workflow-requirements` reads. It is self-contained, because the fix run cannot read this run's folder: repository locations as pointers, run evidence quoted with a label that identifies the file, and the focus and trigger context of the approved report carried verbatim as background, since findings refer to them. Each finding becomes an outcome to reach, with any suggested fix marked as a non-binding hint, so that `workflow-build`'s design step decides how to fix.

**No run-event work.** When to audit (after a workflow's first real runs, after a skill or design document its agents depend on changed) is the user's call when starting a run; the trigger context collected at the start carries why, and the auditors check the target against that change.

---

## Changelog

| Version | Date | Author | Summary |
|---------|------|--------|---------|
| 2.0 | 2026-12-09 | MOSAIC | Fixes from the `workflow-audit` run on itself. Audits a workflow in any target catalog (MOSAIC's own by default), reading the standard from the MOSAIC root and judging each agent in its catalog's conformance mode; the target catalog travels through every header into the fix run's `Requirements.md`. New `workflow-audit-plan-review` row checks the audit plans before the block; the plan carries a coverage table that the report shows at the gate, and the planner's new `AuditGateRounds.md` copies each gate round's objections and report items for the re-audit planning and its review. Run evidence recorded and planned as file or folder entries; auditors read it by a stated rule and say in Coverage what they read, searched or skipped. Auditors check their items to the reviewer's evidence bar and log every changed item; findings re-audits complete on their own scope. A user's edit to the report at the gate is carried as an objection. Changes to `approval-presenter` (shared with `workflow-build` and `requirements-to-test-cases`): an artifact changed during the gate is not stamped unseen, artifacts are presented by path, `E503` only under the review flag. |
| 1.0 | 2026-12-06 | MOSAIC | Initial version |

---

## Open Ideas / Dead Ends

**Ideas under consideration:**
- (none yet)

**Dead ends (tried and rejected):**
- **Combined audit-and-fix workflow** - rejected; it would duplicate `workflow-build`'s rows. See Design Rationale.
- **Reusing `workflow-review`, `subagent-review`, `workflow-verification` or `audit-review`** - rejected; see Design Rationale.
- **Requirements written with the merged findings, before the gate** - rejected; see Design Rationale.
- **Past-run material as a wildcard seed (`RunEvidence-*`) copied into the run folder** - rejected; listed as the first row's input it read as mandatory although it may match nothing, and it made the user follow file-naming rules. The scope dialogue takes paths instead.
- **Gate requests the merger applies when it rebuilds** - rejected; a third gate outcome besides approval and re-audit, and a request to reword a finding is one the merger may not apply. Every objection becomes a re-audit instead.
- **`AuditScope.md` as an input of every row after the scope dialogue** - rejected; it gave every auditor, reviewer and later row the whole scope when each needs only its part. The planner carries what each needs into the plans. See Design Rationale.
- **The reviewer named `file-audit-review`** - rejected; it paired the name with the `*-file-audit` auditors but read as a generic reviewer of any file, not a specialist for MOSAIC workflow and subagent audits.
- **The output named `WorkflowBuildSeed.md`** - rejected; the user had to rename it to `Requirements.md` to start `workflow-build`.
- **Audit plans checked only by a coverage table shown at the gate** - considered in 2.0; it shows a mechanical omission, but not a mis-grouped unit or a mis-mapped objection, which then costs a whole re-audit round. Kept together with the plan review instead.
- **A human approval of the audit plan** - rejected in 2.0; the user confirmed the scope already, the plan is bookkeeping the user would mostly approve unread, and its coverage reaches the user in the report.
- **The merger keeping text the user wrote into the report across a rebuild** - rejected in 2.0; the merger would take input from the gate. The edit is carried as the user's objection instead. See Design Rationale.
- **Recording every evidence file by absolute path in the scope** - the 1.0 rule; a run's logs make it a several-hundred-line table and confirmation question, and models departed from it in different ways. Replaced by file or folder entries in 2.0.
