---
version: "1.0"
name: "Workflow Audit Workflow"
description: "Audit an existing MOSAIC workflow and every subagent it routes to against MOSAIC's standard and, where supplied, its past runs, and turn the reviewed, human-approved findings into a Requirements.md for a workflow-build run."
hint: "The read-only audit half of an audit-and-fix pair: you start workflow-build by hand with the Requirements.md it writes. Needs no file to start; the first agent asks you for everything. Costs one audit-and-review loop per subagent or group of related subagents, plus one for the workflow file."
author: MOSAIC
id: workflow-audit
referenced_agents:
  - workflow-audit-scope
  - workflow-audit-planner
  - workflow-file-audit
  - workflow-audit-review
  - subagent-file-audit
  - workflow-audit-merger
  - approval-presenter
  - workflow-audit-seed-writer
artifacts:
  - AuditScope.md
  - AuditPlan.md
  - Audit-*/AuditPlan.md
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

<Workflow type="core" name="workflow-audit" version="1.0">
## Workflow Audit Workflow

**Use when:** Auditing an existing MOSAIC workflow together with every subagent it routes to, against MOSAIC's standard and optionally against material from its past runs, to produce human-approved findings and a Requirements.md from which a workflow-build run fixes them.

| Phase | Subagent | HITL | On Success | On Findings | Input | Output |
|-------|----------|:----:|------------|-------------|-------|--------|
| RESEARCH | workflow-audit-scope | TRUE | NEXT | - | - | AuditScope.md |
| PLANNING | workflow-audit-planner | FALSE | [Audit] | - | AuditScope.md | AuditPlan.md, Audit-*/AuditPlan.md |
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
    SC["workflow-audit-scope [HITL]<br/>AuditScope.md: root, target, subagents, evidence paths, focus, trigger"] --> PL["workflow-audit-planner<br/>AuditPlan.md: one unit for the workflow file, units of subagents;<br/>a plan per unit carrying that unit's scope"]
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
    PL --> WA & SAA
    WR & SR --> MG["workflow-audit-merger<br/>AuditReport.md: findings, standard problems apart"]
    MG --> AP["approval-presenter [HITL]"]
    AP -. re-audit requests: planner adds re-audit units .-> PL
    AP --> SW["workflow-audit-seed-writer<br/>Requirements.md for workflow-build"]
    SW --> DONE(["Approved report and a Requirements.md for workflow-build"])
```

---

## Design Rationale

**Why this workflow exists.** `workflow-build` designs and fixes workflows well once it knows what to change; nothing in the catalog finds what is wrong with a workflow that already exists. This workflow is that front end: it audits one workflow and every subagent its table routes to, and hands the approved findings to `workflow-build` as its `Requirements.md`. It does not fix anything itself. A combined audit-and-fix workflow would duplicate every row of `workflow-build`. The user starts the fix run by hand, because a workflow cannot start another workflow. The pair follows the `brownfield-pr-audit` / `brownfield-pr-fix` split.

**Read-only, and the standard stays outside.** No agent of this workflow writes anything but its own run artifacts. The audit measures against the design documents under `Development/Designs/`, the `mosaic-workflow-design` and `mosaic-subagent-authoring` skills, and the target's own goal and Design Rationale. A suspected problem in that standard is reported in its own section of the report for the user, never put into the requirements for the fix run: the standard is human-owned, and a fix run told to change it would let the standard drift with the thing measured against it. The utility agents are neither the standard nor touched.

**No file to start; everything in dialogue.** The run has no seed. `workflow-audit-scope` asks the user for the MOSAIC root, the target workflow, the focus, the reason for auditing now and any past-run material, reads the target's table to list the subagents it routes to, and its gate is where the user confirms all of it before any audit work is spent. A seed file would have to be either required, which forces a file for a few answers, or a wildcard the table shows as an input although it may match nothing, which reads as mandatory.

**Past-run material by path.** Past runs make the audit sharper, and they are optional. Agents may not read any `Orchestration-*` folder but their own run's, and a file in the run's own folder reaches an agent only when the table lists it as an Input, which reads as mandatory for material that may not exist. So the user copies the artifacts and logs they want audited into a folder outside every `Orchestration-*` folder, and gives its path in the scope dialogue; the scope agent explains this when it asks. The paths are recorded in `AuditScope.md`, the planner points each unit at the material relevant to it, and the auditors and the reviewer read only that. Supplying none is valid: the audit then has no run evidence.

**One planner decides the units.** `workflow-audit-planner` writes the block schedule: exactly one `Workflow` unit for the workflow file, and `Subagent` units that each cover one subagent, or a few that share a contract (a creator and its reviewer, a schedule's producer and its consumers) when together they fit one auditor's window. Auditing related agents together lets the auditor check the contract between them from both sides. The planner is a separate row from the scope dialogue because it runs without the user, and because a re-audit request comes back to it.

**Each agent gets its context from the plan before it, and only that.** Only the planner reads `AuditScope.md`. It writes into each unit's plan what that unit's auditor and reviewer need: the MOSAIC root, the target, the unit's parts and related files, the scope notes and run evidence that concern them, the focus and the trigger context. It heads the block schedule with the run's scope for the merger, whose report header in turn gives the requirements writer the root and the target. No agent after the planner receives the whole scope, and every agent reads its scope from the one artifact it works from. Where the planner is unsure whether run evidence or a part of the focus concerns a unit, it gives it to the unit: a file left out of a unit plan is one no later agent of that unit can see. The `Workflow` unit, which audits the whole workflow's behaviour, receives all run evidence.

**Two auditors, one reviewer.** Judging a workflow table and judging an agent file need different guidance: the format's validity rules, shapes, gates and fix targets on one side; the template architecture, the protocol and authoring craft on the other. So there are two auditors, `workflow-file-audit` and `subagent-file-audit`, picked per unit by group, each using both skills, since each judges the fit with the other side. The existing reviewers (`workflow-review`, `subagent-review`, `workflow-verification`) judge fresh work against a creator's spec, and `audit-review` is built for code, so all are left untouched and the audit has dedicated agents. One new reviewer, `workflow-audit-review`, checks every audit for evidence accuracy, false positives and severity calibration, and checks the suspected standard problems in the same pass. Its name carries the `workflow-audit-` prefix of this workflow's other dedicated agents and says what it reviews, the audits of a workflow and its subagents, so it is not mistaken for a generic file reviewer; its two rows carry the auditor's kind as qualifier, so each review artifact names what it reviewed. Its findings go to the auditor that wrote the audit, which revises or defends each finding.

**Severity is one method in three agents.** The user's standing problem with earlier reviews was unstable severity. Both auditors and the reviewer rate by trigger, likelihood and consequence, the method of `workflow-requirements-review` and `subagent-review`, from one shared table, so a breakage that practically never happens cannot come out CRITICAL, and the reviewer judges a rating by the same table the auditor used.

**Merge, gate, then write the requirements.** The merger consolidates every unit's reviewed findings and standard problems into `AuditReport.md`, keeping the two apart, removing duplicates across units, and accounting for every unit finding by ID so that nothing disappears unseen. The human approves that report once, at the only gate after the start; there is no gate per unit or per review round. The requirements for the fix run are written only after approval, by their own row: writing them before would put material at the gate that the user did not want to judge there (which findings to fix is decided in `workflow-build`'s requirements dialogue), and a re-audit would throw them away. The merged report has no agent review of its own: every finding in it was reviewed in its unit, and the merger's accounting is visible at the gate.

**Re-audit returns to the planner.** At the gate the user approves or names parts or findings to re-audit, with a reason. `approval-presenter` records that as objections, and its fix target is the planner, which adds re-audit units carrying the user's reason and the contested findings, together with every finding the merger merged into a contested one; completed units are frozen and never run again. The block is entered again, runs only the new units, the merger rebuilds the report with each re-audit's results replacing the findings it re-examined, and the report returns to the gate. Every objection becomes a re-audit, the only answer besides approval that the gate offers: an objection to how a finding is worded is a re-audit of that finding, whose auditor rewrites it under review, and an objection to a merge is a re-audit of the findings concerned, whose results the merger never merges with another item. The merger itself never rewords a finding or takes instructions from the gate.

**The output is the fix run's `Requirements.md`.** It is named as `workflow-build` expects its seed, so the user hands it over unchanged. It is the one `Requirements.md` an agent writes, a deliberate exception to the convention that requirements are user-authored: its content is the findings the user approved at the gate, no row of this run reads it, and in the fix run `workflow-requirements` challenges it with the user before anything is built. It is self-contained, because the fix run cannot read this run's folder: repository locations as pointers, run evidence quoted. Each finding becomes an outcome to reach, with any suggested fix marked as a non-binding hint, so that `workflow-build`'s design step decides how to fix.

**No run-event work.** When to audit (after a workflow's first real runs, after a skill or design document its agents depend on changed) is the user's call when starting a run; the trigger context collected at the start carries why, and the auditors check the target against that change.

---

## Changelog

| Version | Date | Author | Summary |
|---------|------|--------|---------|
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
