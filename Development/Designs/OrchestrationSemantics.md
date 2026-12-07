# Orchestration Semantics

> **Status:** Draft
> **Version:** 1.2
> **Created:** 2026-08-15
> **Last Updated:** 2026-12-07
> **Scope:** How orchestration works beyond the file formats: the controlled vocabulary (naming conventions for artifacts, naming patterns for agents, and what they tell readers), what an executor reads, and how an executor runs a workflow — status routing, sending work back and returning from it, the quality gate, approval gates, what a dispatch carries, limits and escalation. The execution part (§6) is the design source of the Routing Policy both orchestrators carry.

---

## Contents

- [1. Purpose](#1-purpose) — what this document is the source of truth for, and what lives elsewhere
  - [1.1 Why This Matters](#11-why-this-matters)
  - [1.2 Scope](#12-scope)
- [2. Artifact Naming Conventions](#2-artifact-naming-conventions) — what `Plan`, `Progress`, `Requirements`, `Research`, `Review` in a name tell a reader; none is reserved
  - [2.1 Artifact Names Do Not Route](#21-artifact-names-do-not-route) — what an executor routes on instead
  - [2.2 Keywords](#22-keywords)
  - [2.3 Keyword Conventions](#23-keyword-conventions) — R1–R6 (R3 retired)
- [3. Reserved Agent Naming Patterns](#3-reserved-agent-naming-patterns)
  - [3.1 Pattern Registry](#31-pattern-registry)
  - [3.2 The Reviewer Keyword](#32-the-reviewer-keyword-review) — the one name an executor reads; creator/reviewer pairs, ad-hoc pairing
  - [3.3 The Audit Pattern](#33-the-audit-pattern--audit) — audits are never the reviewer half
  - [3.4 The Research Pattern](#34-the-research-pattern--research)
- [4. Rules for New Names](#4-rules-for-new-names)
  - [4.1 Artifact Naming Rules](#41-artifact-naming-rules) — N1–N5 (N4 retired), CamelCase vs kebab-case
  - [4.2 Agent Naming Rules](#42-agent-naming-rules) — A1–A4; A1 binding
- [5. What the Executor Reads](#5-what-the-executor-reads) — which artifacts reach an executor and which stay with subagents
  - [5.1 Reads by Artifact Kind](#51-reads-by-artifact-kind)
  - [5.2 Plan/Progress Lifecycle](#52-planprogress-lifecycle)
  - [5.3 Creator/Reviewer Lifecycle](#53-creatorreviewer-lifecycle)
- [6. Execution](#6-execution) — the Routing Policy every executor shares: what happens off the happy path
  - [6.1 Who Decides What](#61-who-decides-what) — table, agent, executor; what reaches an executor and what never does
  - [6.2 Status Routing](#62-status-routing) — where each status code sends the run
  - [6.3 Sending Work Back](#63-sending-work-back) — fix targets, upstream targets, questions
  - [6.4 Returning From a Send-Back](#64-returning-from-a-send-back) — walking forward, rerunning finished rows, no direct return to the asker
  - [6.5 Quality Gate](#65-quality-gate) — when a reviewer runs again
  - [6.6 Approval Gates](#66-approval-gates) — effective HITL, the two approval shapes, when approval is needed again
  - [6.7 What a Dispatch Carries](#67-what-a-dispatch-carries) — task text, artifacts, how a fix target receives its review
  - [6.8 Limits and Errors](#68-limits-and-errors) — review loop limit, repeated failures, error tiers
  - [6.9 Escalation](#69-escalation)
  - [6.10 Where Executors Differ](#610-where-executors-differ) — native orchestrator, Runner engine, Runner-recorded statuses, ad-hoc runs
- [7. Compliance Checklist](#7-compliance-checklist) — for new artifacts, agents and workflows
- [8. Non-Goals](#8-non-goals)
- [9. Open Items](#9-open-items)
- [10. Changelog](#10-changelog)

---

## 1. Purpose

This document defines how a run behaves: what names mean, what an executor reads, and what it does with a workflow beyond the routes the table declares. Workflow designers, agent authors, reviewers and auditors read it to know what an executor guarantees, so they neither design around gaps that do not exist nor rely on behaviour no executor provides.

The orchestration system relies on naming conventions to convey meaning. Artifact keywords tell workflow authors and agents what an artifact is for; agent naming patterns signal structural relationships (creator/reviewer pairs). **No artifact name routes.** An executor routes on the workflow's routing table, on status codes, and on the block schedules the workflow declares (`WorkflowFormat.md` §9) — never on an artifact's name (§2.1). One agent-name keyword is read: `review` marks a reviewer, which the quality gate treats specially (§3.2, §6.5). Names still matter: authors choose Inputs and Outputs by what names say, and agents decide what an artifact is for by its name, so a misleading name produces a misbuilt workflow or a confused agent.

This document is the single source of truth for:
- Artifact naming conventions and what each keyword tells a reader
- Agent naming patterns that carry structural implications
- Rules for introducing new names without colliding with existing ones
- What an executor reads, and why artifact names are not part of it (§5)
- How an executor runs a workflow off and on its happy path — the shared Routing Policy (§6)

### 1.1 Why This Matters

Without a controlled vocabulary, the following failures occur:
- A new subagent uses `review` in its name, so executors gate it as a reviewer it is not, and a workflow author names an On Findings target with no creator behind it
- A new workflow names a scratch file `Progress.md`, and agents treat it as a task tracker they must keep current
- A workflow author names a deliverable `AuditPlan.md` that is not a plan, and downstream agents read it as defining their scope

### 1.2 Scope

This document covers:
- **Artifact naming** — Keywords in artifact names and what they tell readers
- **Agent naming patterns** — Naming conventions for agents that signal structural relationships
- **Compliance rules** — What workflow authors and agent creators must follow
- **Execution** — The routing behaviour every executor applies, and why (§6)

This document does NOT cover:
- Workflow file format, including how block schedules are declared (see `WorkflowFormat.md`)
- Artifact file format/schema (see `OrchestrationArtifactFormat.md`)
- Communication protocol — status and error code meanings, message shapes, the HITL gate procedure (see `CommunicationProtocol.md`)
- One executor's mechanics — run setup, infrastructure agents, the Runner's engine modes and consultation wire (see `orchestrator.md`, `InfrastructureAgentConcept.md`, `Tools/Runner/docs/Design.md`, `Tools/Runner/docs/ScriptOrchestratorContract.md`)

---

## 2. Artifact Naming Conventions

Keywords in artifact names tell workflow authors and agents what an artifact is for. They are conventions, not reservations: no executor reads an artifact because of its name, and nothing in routing breaks when a name departs from them. They still matter, because agents act on names: an agent handed `AuditPlan.md` treats it as defining its scope, and one handed `Research.md` treats it as context, not as instructions.

### 2.1 Artifact Names Do Not Route

What an executor routes on is declared, never inferred from a file name (`WorkflowFormat.md` §2, *Declared, not inferred*):

- **The routing table** — rows, targets, Inputs and Outputs.
- **Status codes** — `CommunicationProtocol.md`.
- **Block schedules** — each block's `Source` artifact and `Section`, declared in the workflow's `**Blocks:**` table (`WorkflowFormat.md` §9.1). The executor reads that section of that artifact and nothing else in it. The source may have any name: `Plan.md`, `AuditPlan.md`, `KBProgress.md` and `WorkflowDesign.md` are all schedule sources in catalog workflows, and an artifact named `*Plan.md` that no workflow declares is never read for routing.

An artifact name that misuses a keyword therefore does not break routing. It misleads the people and agents who read the name — which is still a defect, because they act on it.

Agent names differ in one respect: the `review` keyword in an agent id is read by executors (§3.2).

### 2.2 Keywords

| Keyword | What the name tells a reader | Convention | Examples |
|---------|------------------------------|------------|----------|
| **Plan** | The work to do — its parts, their order and scope | Usually a planner's output. A master plan often holds a block schedule, and per-iteration plans hold one iteration's task detail (R1). | `Plan.md`, `Stage-{Stage}/Plan.md`, `AuditPlan.md` |
| **Progress** | The state of work items, updated as work completes | Written by the agents doing the work, usually alongside a plan (R2). | `PlanProgress.md`, `AuditProgress.md`, `KBProgress.md` |
| **Requirements** | The run's scope as the user wants it | Starts from the user; agents refine it (R4). | `Requirements.md` |
| **Research** | Context gathered for later agents | An input to downstream agents; it does not define work (R5). | `Research.md`, `ResearchArchitecture.md` |
| **Review** | Quality-gate feedback from a reviewer | Kebab-case, named after the producing reviewer (R6). | `requirements-review.md`, `plan-review.md` |

### 2.3 Keyword Conventions

**R1: Plan describes the work to do.**
A plan states what to do, in what order and within what scope; agents read it for that. Where a plan holds a block schedule, an executor reads the declared section because the workflow declares it, not because of the name (§2.1). A per-iteration plan (`Stage-{Stage}/Plan.md`) holds one iteration's goal, tasks and success criteria, is read by subagents only, and is revised only when its iteration is reworked (`WorkflowFormat.md` §9.3). A schedule source that is not a plan keeps a name that says what it is: `WorkflowDesign.md`, not `Plan.md`.

**R2: Progress tracks the state of work.**
A progress artifact is mutable, written by the agents doing the work, and usually tracks what a plan describes. Where work items are discovered during execution rather than planned up front, one artifact may both list and track them (`KBProgress.md`, `HWResearchProgress.md`), and a workflow may declare it as a schedule source.

No executor reads a progress artifact, not even on resume. Where the run stands comes from the Execution Log (`OrchestrationArtifactFormat.md` §5, §9); an interrupted assignment is dispatched again, and the agent continuing it reads its own progress artifact. The only exception is a progress artifact a workflow declares as a schedule source, read in its declared section like any other.

**R3: Retired** (1.1). It required every Progress artifact to have a Plan. The pairing is a habit, not a rule anything depends on.

**R4: Requirements is the user's scope.**
`Requirements.md` starts from the user, typically as a seed (`WorkflowFormat.md` §6.7). Agents refine it in dialogue with the user. An agent may draft one for a later run (as `workflow-audit-seed-writer` does); the user of that run starts from it as their own. Downstream agents read it as what the user wants.

**R5: Research is context.**
Research artifacts are outputs of research agents and inputs to later agents. They inform but do not define the work. Focused variants use a suffix: `ResearchArchitecture.md`, `ResearchContracts.md`.

**R6: Review artifacts are named after their reviewer.**
A review artifact is named `{subagent-name}.md` in kebab-case (e.g., `requirements-review.md`, `plan-review.md`). When a workflow has more than one row of the same reviewer, each takes a qualifier naming what was reviewed: `{subagent-name}-{qualifier}.md` (e.g., `audit-review-architecture.md`, `audit-review-contracts.md`). The executor routes on the reviewer's status code, not on the artifact.

---

## 3. Reserved Agent Naming Patterns

Agent names are not arbitrary. Certain patterns signal structural relationships in the orchestration system. One of them, `review`, is also read by executors (§3.2); the others are conventions for authors and agents.

### 3.1 Pattern Registry

| Pattern | Semantic Signal | Structural Implication | Examples |
|---------|----------------|----------------------|----------|
| `review` as a whole word in the agent id: `*-review`, `*-review-*`, `review-*` | **Reviewer** (read by executors) | This agent validates work produced earlier in the run, usually a paired creator's output. Executors apply the quality gate to its rows (§6.5). | `plan-review`, `contracts-review`, `tests-review-tdd`, `build-review`, `implementation-review` |
| `*-audit` | **Quality assessment** | This agent assesses existing work quality. Findings are data, not failures. Never the reviewer half of a creator/reviewer pair; may be the creator half when a workflow reviews the audit (§3.3). | `architecture-audit`, `contracts-audit`, `tests-audit`, `implementation-audit` |
| `*-research` | **Information gathering** | This agent gathers context. May have focused variants via workflow suffix (parenthetical). | `codebase-research`, `hw-schema-research` |

### 3.2 The Reviewer Keyword (`review`)

`review` is the one name an executor reads. A row whose agent id contains `review` as a whole word between hyphens — `plan-review`, `tests-review-tdd`, `build-review(tests)` — is a **reviewer**, and the quality gate applies to it (§6.5). The match is on the word, not the suffix: `tests-review-tdd` is a reviewer, `code-reviewer` is not one and breaks A4.

Why a name and not the table. `On Findings` cannot mark a reviewer: many rows that are not reviewers return findings with a fix target (`test-runner` to the planner, `approval-presenter` to the creator, `workflow-verification` to the designer), and a question route uses the column too (`requirements-refinement` to `codebase-research`). The gate's rules — only the reviewer opens it, and it always runs again when what it reviewed changed — fit reviewers and would be wrong for those rows.

A reviewer signals that:

1. **It validates work produced earlier in the run.** Usually a paired creator's output; what it gates is the content it reviewed (§6.5).
2. **Its creator should be in the same workflow.** If a workflow includes a reviewer, the creator of what it reviews should appear in the same workflow (either directly before it, or reachable via the routing chain).
3. **The On Findings cell names the suggested fix target.** Usually the paired creator. It is a default, not a route: where findings actually go is the executor's decision (§6.3; `WorkflowFormat.md` §1, §6.5). It may name another row whose work is at fault, as `requirements-review` names `document-research` in `requirements-to-test-cases`. The gate does not depend on it.
4. **The pair shares an artifact.** The creator writes a primary artifact (CamelCase); the reviewer reads it and writes a review artifact (kebab-case named after itself).

**Current Creator/Reviewer Pairs (examples):**

| Creator Agent | Reviewer Agent | Shared Artifact |
|---------------|---------------|-----------------|
| `contracts-designer` | `contracts-review` | `ContractsDesign.md` |
| `test-writer-tdd` | `tests-review-tdd` | `Stage-{Stage}/PlanProgress.md` |

For table-backed runs, the full set of pairs is visible in workflow tables — a reviewer row's On Findings target records which creator it is paired with. This document does not maintain a complete registry to avoid maintenance burden; workflow tables are the source of truth for those runs, while the ad-hoc exception is defined below.

**Naming flexibility:** Creator and reviewer names do not need to match exactly (e.g., `test-writer-tdd` / `tests-review-tdd`). In a table-backed run, the pairing is established by the reviewer row's On Findings target, not by name matching; that the row is a reviewer at all is established by the `review` keyword.

**Ad-hoc orchestration (no governing workflow table):** The orchestrator may infer a reviewer's creator pairing from relevant rows in the available workflows and from the agent's stated review responsibility. It records the inferred pairing in Workflow Notes before relying on it. If more than one pairing remains plausible, it asks the user rather than choosing one silently.

### 3.3 The Audit Pattern (`*-audit`)

The `-audit` suffix exists primarily to distinguish assessment agents from reviewers. If an assessment agent were accidentally named with `review`, executors would gate it as a reviewer (§6.5) — re-running it whenever its inputs changed and holding the run until it passes — and workflow authors would expect a creator/reviewer correction loop that doesn't exist.

Key differences from `-review`:

- **Audits assess work not produced by a paired predecessor** — they evaluate existing code, architecture, or tests, not the output of a subagent that just ran before them
- **Audit findings are data** — the primary deliverable of an audit workflow IS the findings. This contrasts with review agents, where findings are a routing signal to loop back to the creator.
- **No correction loop** — audit findings may feed into downstream workflow steps (e.g., correction workflows, PR comments), but this is workflow-level routing, not the tight creator/reviewer correction loop that `-review` implies.

**An audit that is reviewed.** A workflow may validate an audit with a `-review` agent whose On Findings target is the auditor, as `brownfield-pr-audit` does with `audit-review` and `architecture-audit` / `contracts-audit`. The auditor is then the creator half of that pair and revises its audit from the review; the audit itself still assesses existing work, so the `-audit` name stays correct. What an `-audit` agent never is, is the reviewer half: it assesses work, it does not validate a creator's output.

Note: unlike `-review`, the `-audit` suffix carries no artifact-level semantics. Audit agents may name their output artifacts however makes sense for the workflow (e.g., `ArchitectureAudit.md`, `CodeAssessment.md`) — there is no reserved "Audit" artifact keyword that the orchestrator interprets.

### 3.4 The Research Pattern (`*-research`)

The `-research` suffix signals information-gathering agents:

- **Output is context, not structure** — research outputs inform but don't define execution
- **May have focused variants** — workflow tables use parenthetical suffixes for focused invocations: `codebase-research(architecture)`, `codebase-research(contracts)`. These invoke the same agent with different task descriptions.
- **Research artifacts use the Research keyword** — `Research.md`, `ResearchArchitecture.md`, etc.

---

## 4. Rules for New Names

When creating new agents, artifacts, or workflows, follow these rules to avoid semantic collisions.

### 4.1 Artifact Naming Rules

**N1: Use keywords for their meaning.**
An artifact whose name contains Plan, Progress, Requirements, Research or Review should be what §2.2 and §2.3 say it is, and an artifact that is one of those things should say so in its name. A misleading name does not change routing (§2.1), but it misleads authors wiring Inputs and Outputs and agents deciding what an artifact is for.

**N2: Declare what routes.**
An artifact the executor must read for iterations is declared in the workflow's `**Blocks:**` table (`WorkflowFormat.md` §9.1). Its name says what it is (R1); the declaration, not the name, makes it a schedule source.

**N3: CamelCase for deliverables, kebab-case for review output.**
- `CamelCase.md` = Primary deliverable — a work product created by a planning, design, or creation agent (e.g., `Plan.md`, `ContractsDesign.md`, `SystemDesign.md`)
- `kebab-case.md` = Review/validation output — quality-gate feedback named after the producing subagent, with a qualifier when the workflow has more than one row of that reviewer (R6) (e.g., `plan-review.md`, `contracts-review.md`, `audit-review-architecture.md`)

The distinction matters: CamelCase artifacts are what downstream agents consume to do their work. Kebab-case artifacts are feedback loops — they accompany correction routing, which runs on the reviewer's status code. No executor reads the content of kebab-case artifacts — it routes on the reviewer's status code — and the HITL gate check reads only frontmatter (§5.1). This naming split makes artifact purpose immediately recognizable.

**N4: Retired** (1.1), with R3.

**N5: Domain-specific prefixes for variant artifacts.**
When a workflow needs specialized variants of a standard artifact type, use a domain prefix: `AuditPlan.md` (not `Plan-Audit.md`), `ResearchArchitecture.md` (not `Architecture-Research.md`). The keyword should appear as a recognizable suffix or standalone word.

### 4.2 Agent Naming Rules

**A1: `review` is reserved for reviewers (binding).**
Use `review` as a word in an agent id only for an agent that validates work produced earlier in the run and should be gated as a reviewer (§6.5). Executors read the keyword, so a misnamed agent changes routing: its rows would be re-run whenever what they read changed, and would hold the run until they pass. For an assessment of existing work use `-audit`; for other checks use `-validator`, `-checker`, `-verification` or another word.

**A2: Reviewer fix targets must be explicit.**
When creating a new reviewer, ensure it appears in a workflow table with its On Findings cell naming its suggested fix target, usually its paired creator. That table is the source of truth for table-backed runs. An ad-hoc run may infer a pairing under §3.2, but must record the decision and ask the user when it is ambiguous.

**A3: `-audit` signals assessment without a correction loop.**
Use `-audit` when the agent assesses existing work (code, architecture, tests) that was not produced by a preceding subagent in the current workflow. The key behavioral difference from `-review`: audit findings may trigger downstream correction actions at the workflow level, but do not imply the tight creator/reviewer correction loop that `-review` does. A workflow may still review an audit; the auditor is then the creator half of that pair (§3.3).

**A4: New suffixes should not shadow reserved patterns.**
Avoid naming patterns that could be confused with reserved ones. For example, don't name an agent `code-reviewer` (shadows the `review` keyword without matching it, so no executor gates it) or `plan-auditor` (shadows `-audit` pattern). Use the exact reserved suffixes when applicable.

---

## 5. What the Executor Reads

Names carry no routing behavior (§2.1). This section summarizes what an executor reads, so authors know which artifacts reach it and which stay with subagents. The orchestrators' own instructions implement this.

### 5.1 Reads by Artifact Kind

| Artifact | Does the Executor Read It? | Why |
|----------|:--------------------------:|-----|
| **Schedule source** declared in `**Blocks:**` (usually a master Plan) | The declared section only | Iterations, ordering (`Depends On`), HITL, Approach (`WorkflowFormat.md` §9) |
| **Plan** (per-iteration) | No | Domain content for subagents — the executor protects its context window |
| **Progress** | No | Task state for subagents, including on resume: the agent continuing the work reads it. A progress artifact declared as a schedule source is read as one, in its declared section only |
| **Requirements** | No | Domain content — passes to subagents, doesn't interpret |
| **Research** | No | Domain content — information asymmetry by design |
| **Review** (kebab-case) | No | Routes on status code, not artifact content |

One read crosses every kind: after a HITL dispatch, whoever verifies the gate reads the **frontmatter only** of each output artifact, for the `human_approved` stamp (`CommunicationProtocol.md` §9.7). Nothing past the frontmatter.

This table binds every executor alike. An orchestrator routes on status codes, status messages, the orchestration artifact (Execution Log, Artifacts registry, Workflow Notes) and the declared schedule sections; when those do not settle a decision, it escalates rather than reading artifact content to fill the gap.

### 5.2 Plan/Progress Lifecycle

```
            +------------------------------------------------+
            |  Planner creates Plan.md (block schedule in    |
            |  the section the workflow declares)            |
            |  + Stage-{Stage}/Plan.md                       |
            |  + Stage-{Stage}/PlanProgress.md               |
            +-----------------------+------------------------+
                                    |
            +-----------------------v------------------------+
            |  Executor reads the declared section           |
            |  -> iterations, Depends On, HITL, Approach     |
            +-----------------------+------------------------+
                                    |
            +-----------------------v------------------------+
            |  Block: runs each iteration                    |
            |  1. Executor dispatches the iteration's rows   |
            |  2. Subagents update PlanProgress              |
            |     -> Check off completed items               |
            |  3. Executor routes on the status codes        |
            |     -> Iteration completes; dependents start   |
            +------------------------------------------------+
```

### 5.3 Creator/Reviewer Lifecycle

```
         +--------------------------+
         |  Creator produces        |
         |  CamelCase artifact      |
         |  (e.g., ContractsDesign) |
         |  -> Returns SUCCESS      |
         +------------+-------------+
                      | On Success
         +------------v-------------+
         |  Reviewer evaluates      |
         |  CamelCase artifact      |
         |  -> Writes kebab-case    |
         |    review artifact       |
         +------------+-------------+
                      |
            +---------+-----------+
            |                     |
  No action condition   Action condition met
      (SUCCESS)            (COMPLETED_NEEDS_ACTION)
            |                     |
      +-----v------+    +--------v-----------+
      | On Success |    | On Findings        |
      | -> Next    |    | -> Creator (fix)   |
      +------------+    +--------------------+
```

On Findings is the suggested fix target. Where the findings actually go is decided under §6.3, and how the run continues once they are fixed under §6.4 and §6.5.

---

## 6. Execution

This section is the design source of the **Routing Policy** that `orchestrator.md` and `orchestrator-script.md` carry word for word in their `### Routing Policy` subsections (`AgentTemplateArchitecture.md` §8). Those files implement it as instructions; this section states the behaviour and the reasons. When they disagree, this section states what is intended and the orchestrator files are corrected. The Runner's engine applies part of the policy without consulting an orchestrator (`Tools/Runner/docs/Design.md` §2); its outcomes must match this section, and any difference is documented there.

### 6.1 Who Decides What

| Party | Decides | Never |
|---|---|---|
| **Workflow table** | The happy path — where the run goes on `SUCCESS` — and, in `On Findings`, a suggested fix target (`WorkflowFormat.md` §1) | Off-path routing |
| **Agent** | What happened to its assignment, reported as a status code (`CommunicationProtocol.md`) | Where the run goes next |
| **Executor** | Everything off the happy path, under this section | Domain judgement: it routes on status codes and status messages, not on artifact content (§5) |

**What reaches the executor.** An executor sees the `<Workflow>` region, the run's orchestration artifact, the block schedules the workflow declares, and each agent's response. It does not see a workflow's Design Rationale or other prose after the region (`WorkflowFormat.md` §2), any agent's instructions, or artifact contents beyond the declared schedule sections and the approval stamp (§5.1). So a workflow cannot obtain off-path behaviour by writing it in its Rationale or into an agent's instructions: what it needs from an executor is either a route in its table or a rule in this section. Equally, a rule here cannot be suspended by a workflow; a workflow whose agents are told to bypass it is in conflict with its executor.

### 6.2 Status Routing

A status reports what the invocation did; it never names a target. Every target is a row of the workflow table.

| Status | Route |
|---|---|
| `SUCCESS` | The row's `On Success` entry. When it leads to a finished row, §6.4 decides |
| `COMPLETED_NEEDS_ACTION` | The row's `On Findings` target, or an upstream row under §6.3, within the review loop limit (§6.8) |
| `PARTIALLY_DONE` | A fresh invocation of the same assignment |
| `NEEDS_CLARIFICATION` | The row that can supply what is missing (§6.3) — often a different agent, such as a research agent for codebase facts or a designer for a design question. The same agent again, quoting the answer, once Workflow Notes records it. Escalate when only a human can answer |
| `CAPABILITY_EXCEEDED` | Escalate |
| `BLOCKED` | The tiered error strategy, by `error_code` (§6.8) |

### 6.3 Sending Work Back

A **send-back** is any dispatch off the happy path in response to a status — findings routed to a fix target, a question routed to the row that can answer it, a block row's report that its plan is wrong routed to the planner. It rewinds nothing: the Execution Log, completed iterations and files stay as they are, and the run's recorded phase and iteration follow the row that runs, as for any dispatch (`OrchestrationArtifactFormat.md` §4.1). Moving files back is a rollback, which only a human starts and which is defined with the executor that offers it.

- **Target.** The `On Findings` target when nothing in the status message places the problem elsewhere. When the message places it in earlier work — a reviewer finding the requirements incomplete, a block row reporting that the plan is wrong — the row whose work produces what is missing, inside or outside the current block. `On Findings` is a default, not a fixed route.
- **Iteration.** A target that is a row of the current block runs in the same iteration as the row that reported the problem.
- **Only table rows.** A send-back dispatches a row of the table. No agent is substituted, and the executor never does the work itself.
- **No single row.** When neither the table nor the status message yields exactly one row, escalate.

### 6.4 Returning From a Send-Back

A row is **finished** when the Execution Log has a `SUCCESS` for it at the iteration it would run in.

When a sent-back row returns `SUCCESS`, the run continues along **that row's** `On Success`, exactly as on the happy path. It does not jump back to the row that asked. For each finished row it reaches:

- **Run it again** when the work done since its `SUCCESS` changed what it depends on.
- **Otherwise** move on along its own `On Success`.

The first row not yet finished is dispatched; usually that is the row that asked, which then continues with the answer. Two kinds of finished row always run again when what they cover changed: a **reviewer** whose gated content changed (§6.5) and a **HITL row** whose approved content changed (§6.6).

- **Judging a change.** The executor judges from the status messages of the work done since and from the Artifacts registry, not by reading artifact content (§5). For a row that consumes an artifact, the question is whether the change touches what it relies on; a message stating that only another part changed is enough to move on. For a reviewer, any change to what it gates counts (§6.5); for a HITL row, any change to what it approved (§6.6). Both are read from the Artifacts registry: an artifact the row gates or approved whose recorded producer is a dispatch after the row's `SUCCESS` has changed.
- **Completed iterations stay completed.** Entering a block again runs only the iterations that have not completed. Further work on a completed iteration is a new iteration its schedule's producer adds (`WorkflowFormat.md` §9.3); an iteration not yet started, or started and not completed, is reworked in place.

**Why not return straight to the asker.** The answer to a question is often a change to upstream work: a designer answering an author amends the approved design. That change has passed none of the gates the original passed. Returning straight to the asker would build on content that no reviewer and no human has seen, while the review and the approval still appear to cover it. Walking forward from the changed row sends the change through every gate between it and the asker, and costs nothing where no gate's subject changed.

### 6.5 Quality Gate

A **reviewer** is a row whose agent id carries the `review` keyword (§3.2). What it **gates** is the content it reviewed: its Inputs that work in this run produced. Only the reviewer opens the gate: a fixing row's `SUCCESS` means corrections were applied, not that they are right.

After any change to what a reviewer gates — a fix by its paired creator, a fix by an upstream row, or an answer to a question that amended it — the reviewer runs again, and the run advances past it only once its last status is `SUCCESS`. The fixing agent may have introduced new problems or misread the findings; re-review is what catches that.

Rows that are not reviewers may also return `COMPLETED_NEEDS_ACTION` with an `On Findings` target — `test-runner`, `approval-presenter`, `workflow-verification`. Their findings are routed (§6.3) and capped (§6.8) like a reviewer's, and after the fix they run again under §6.4's ordinary rule, or §6.6 for a HITL row.

### 6.6 Approval Gates

**Effective HITL** for a workflow dispatch is the row's `HITL` value OR, for a block row, the block-schedule `HITL` value of every iteration it runs in, enclosing iterations included. It applies to send-backs as much as to the happy path. Only an explicit user waiver recorded in Workflow Notes reduces it. Infrastructure and out-of-band dispatches carry no HITL. The executor verifies the gate after each HITL dispatch from the `human_approved` stamp (`CommunicationProtocol.md` §9.6, §9.7).

**What a HITL row approved is its Outputs.** The human approves what the dispatch wrote, and the `human_approved` stamp sits on exactly those files (`CommunicationProtocol.md` §9.6). A send-back that rewrites one of them changes approved content, and the rewrite also resets the stamp (`CommunicationProtocol.md` §9.3). The row's Inputs are not approved content: a HITL row that only reads a changed artifact is a consumer like any other and runs again under §6.4's ordinary rule. No name and no row pattern identifies an approval gate; the HITL value and the Output column do. A separate gate row therefore lists the artifact it approves in its Output, as `approval-presenter` rows do (`WorkflowDesign.md`, `TestScenarios.md`, `AuditReport.md`); a gate row that only reads the artifact would never be re-armed by a change to it.

Workflows place approval in one of two shapes (`mosaic-workflow-design`, approval after convergence):

| Shape | Example | How a later change is re-approved |
|---|---|---|
| **The creator row is HITL** | `requirements-refinement`, `contracts-designer` | Every rework of the creator is itself gated, because its row's HITL applies to send-backs |
| **A separate gate row after the reviewer** | `approval-presenter` after `workflow-review` | The creator's rework is not gated. The gate row is reached again by §6.4 and always runs again, because the content it approved changed |

The second shape is the one a shortcut breaks: its creator is ungated by design, so the human sees a change only if the run walks forward through the gate row.

**Not a re-approval trigger:** a rewrite the table itself declares. A plan's `PlanProgress.md` updated by block rows, `KBProgress.md` updated by every generation iteration, a response queue rewritten by a posting row — these are the table's own flow after approval, which the human approved knowing it. An approval certifies content at the time of approval; it is not a lock on a file. Only a send-back that changes approved content re-arms the gate.

### 6.7 What a Dispatch Carries

- **Task.** One or two sentences stating what to accomplish, never how. Built from the table and the orchestration state only; never adds, narrows or reshapes scope from domain content. A mode qualifier's focus is stated in the task. Environment facts the executor's instructions state may be appended to the task; `constraints` carries only scope or deliverable restrictions.
- **Artifacts.** `input_artifacts` from the row's `Input`, `output_artifacts` from its `Output` (`WorkflowFormat.md` §6.7).
- **On a send-back, two additions to the target's inputs:** the reporting row's output artifact, so the target reads the findings or the question itself; and the target's own earlier outputs that already exist, so a creator revising its work receives it.

This is how a creator receives its review. A creator's row lists the inputs of its first run and never its reviewer's artifact — that artifact is written later, so listing it would break the format's artifact-flow rules (`WorkflowFormat.md` A13), and loops are not a table concern. Workflow authors and agent authors can rely on it: a fix target always receives what it is asked to fix.

### 6.8 Limits and Errors

- **Review loop limit.** `review_loop_limit` (`OrchestrationArtifactFormat.md` §4) caps how often one row may return `COMPLETED_NEEDS_ACTION` at one phase and iteration since its last `SUCCESS` there. It applies to every findings loop, a reviewer's or not (§6.5). At the limit the executor escalates instead of routing back, unless Workflow Notes records a user decision to continue that loop. Absent means no limit.
- **Repeated failures.** The same agent at the same row and iteration, failing with the same status and error code, gets at most three attempts since its last `SUCCESS` at that row and iteration; failures are `BLOCKED` and `NEEDS_CLARIFICATION`. A row that runs again after a send-back starts with a clean count, as the review loop limit does. Counted in the Execution Log, the only record that survives a restart. Review rounds fall under the loop limit instead.
- **Tiered error strategy.** `E501`: retry the same agent, within the repeated-failure cap — a tool outage is the one failure time can fix. `E101`, `E401`, or an exhausted retry: dispatch the row that produces the missing resource or prerequisite. `E100`: correct the invocation or routing the error names and dispatch again. `E502`: escalate. `E503`: escalate at once; HITL is dropped only on a recorded user waiver.

### 6.9 Escalation

Every failure path ends at the human when automated recovery is exhausted, and so does every routing question this section does not resolve to one row. Escalating means reporting phase, iteration, agent, status or error code and what was tried, and then applying the user's decision. The executor never substitutes an agent and never does an agent's work, to recover or otherwise.

### 6.10 Where Executors Differ

- **Dispatch and escalate.** What these mean for each orchestrator — dispatching a subagent itself, or returning a decision to the Runner — is defined in that orchestrator's Identity, not here.
- **Runner engine modes.** In the Runner's automatic modes the engine applies table routes and mechanical retries itself and consults the script orchestrator for the rest (`Tools/Runner/docs/Design.md` §2). Its differences from this section are documented there, and the orchestrator applies this section once consulted. The ones a workflow author should know: Mode 3 sends a reviewer's findings to its `On Findings` target without consulting, so a finding that belongs upstream (§6.3) reaches the right row only after that target reports it; the engine bounds consecutive `PARTIALLY_DONE` retries, which this section does not; and an anti-loop guard caps how often the orchestrator may dispatch the same agent at the same row in a row.
- **Runner-recorded statuses.** The Runner records two statuses no agent returns. `HARNESS_ERROR` — an invocation that ended without a usable response — is routed as `E501` is (§6.8), counted separately from `E501`. `CONFIG_ERROR` — an infrastructure agent whose definition cannot be resolved — is escalated: no retry or route can repair a deployment fault.
- **Context reads: no difference.** Both orchestrators read only what §5.1 allows, for the same reason: routing on artifact content makes a router a domain decision-maker. The script orchestrator starts fresh on every decision and sees earlier status messages only as the Execution Log's truncated `Summary` cells; it carries a conclusion across decisions in Workflow Notes, and escalates what that evidence cannot settle.
- **Ad-hoc runs.** With no governing table, the orchestrator resolves targets from the user's request, available-workflow precedent and recorded decisions, and infers creator/reviewer pairs under §3.2. Everything else in this section applies unchanged.

---

## 7. Compliance Checklist

Use this checklist when creating new workflows, agents, or artifacts.

### For New Artifacts
- [ ] Does the name say what the artifact is, using a keyword from §2.2 only for that keyword's meaning?
- [ ] Does it follow CamelCase (deliverable) or kebab-case (review output) convention?

### For New Agents
- [ ] Does the id contain `review` as a word? If so: does the agent validate work produced earlier in the run, and should executors gate it as a reviewer (§3.2, §6.5)? Otherwise rename it (A1).
- [ ] Does the name contain `-audit`? If so: does it assess existing work (not a predecessor subagent's output)?
- [ ] Does the name shadow a reserved pattern? (e.g., `-reviewer`, `-reviewing`, `-reviewed`)
- [ ] If it's a reviewer: is its fix target visible in a workflow table (its On Findings target)?

### For New Workflows
- [ ] Is every reviewer row (§3.2) one the workflow means to gate, and does each have the creator of what it reviews present (or reachable) in the workflow?
- [ ] Does every reviewer row name its suggested fix target in On Findings?
- [ ] Is every block schedule the workflow routes on declared in `**Blocks:**`, with its `Source` and `Section` (`WorkflowFormat.md` §9.1)?
- [ ] Does the workflow rely on any executor behaviour that is neither a route in its table nor a rule in §6? Rationale prose and agent instructions never reach an executor (§6.1).
- [ ] Do the workflow's agents, or its Rationale, tell an agent to work around a rule in §6 — for example, to change approved content without it passing review and approval again? That puts the workflow in conflict with its executor.
- [ ] Does every separate approval row list the artifact it approves in its Output (§6.6)?
- [ ] Creator rows list only the inputs of their first run; a fix target receives the reviewer's artifact and its own earlier outputs on a send-back (§6.7).

---

## 8. Non-Goals

- Artifact file format/schema — defined by `OrchestrationArtifactFormat.md`.
- Workflow file format — defined by `WorkflowFormat.md`.
- Communication protocol — status and error code meanings, message shapes, the HITL gate procedure — defined by `CommunicationProtocol.md`.
- Agent template structure — defined by `AgentTemplateArchitecture.md`; this document adds naming constraints on top of it.
- One executor's mechanics — run setup, state recovery, infrastructure agents, the Runner's engine and consultation wire — defined with that executor.

---

## 9. Open Items

- Whether the compliance checklist (§7) should be enforced by tooling or remain advisory.
- `orchestration-review` breaks A1: it carries `review` but is a post-run checker with no creator and appears in no workflow table, so no gate ever applies to it. To be renamed through subagent-creator (e.g. `orchestration-audit` or `orchestration-check`).

---

## 10. Changelog

| Version | Date | Summary |
|---------|------|---------|
| 1.2 | 2026-12-07 | **`review` is a reserved agent keyword, read by executors.** A row whose agent id contains `review` as a whole word is a reviewer (§3.2); what it gates is the content it reviewed, not its `On Findings` target (§6.5). `On Findings` marks no reviewer: about a third of catalog `On Findings` rows are not reviewer-to-creator pairs. §2.1 now says artifact names never route; A1 is binding; §3.1, §3.2, A2 and the checklist follow; `orchestration-review` recorded as an A1 violation (§9). **Review loop limit covers every findings loop** (§6.8), as the Runner's count already does. **Repeated failures count since the row's last `SUCCESS`** (§6.8), matching the Runner and the loop limit. **Executors read no artifact content** beyond the declared schedule sections and the approval stamp (§5.1, §6.1, N3); the script orchestrator's wider reads are withdrawn (§6.10). §6.6: what a HITL row approved is its Outputs, so approval gates are recognised from `HITL` and `Output` with no name or row pattern; a separate gate row lists the artifact it approves in its Output (checklist). §6.3: a send-back rewinds nothing; the recorded phase follows the row that runs (was "does not change the phase"). §6.10 lists the Runner engine's differences (Mode 3 findings route, `PARTIALLY_DONE` bound, anti-loop guard) and the Runner-recorded statuses `HARNESS_ERROR` and `CONFIG_ERROR`. R2 cites `OrchestrationArtifactFormat.md` §5 for the log; §3.3 says misnaming is an authoring error. Runner `Design.md`, `ScriptOrchestratorContract.md`, `OrchestrationArtifactFormat.md` and `WorkflowFormat.md` now reference §6 instead of restating it. Implementation follow-up: both orchestrators' Routing Policy (Quality Gate, Target Resolution, Review Loop Limit, Repeated Failures), `orchestrator.md` Send-Backs vs Rollbacks, `orchestrator-script.md` Reading the Evidence and Investigation. |
| 1.1 | 2026-12-07 | **No artifact keyword is reserved.** §2 is now *Artifact Naming Conventions*: keywords tell readers what an artifact is for, and no executor reads by name (§2.1, which now lists `WorkflowDesign.md` among schedule sources). R1 no longer defines Plan as the schedule holder: a plan describes the work, and a schedule source that is not a plan is named for what it is. R2 absorbs the former §2.4 (combined plan/progress artifacts are fine where items are discovered during execution). R3 (Progress requires a Plan) and N4 (a Plan needs a Progress) retired. R4: a run's Requirements starts from the user, and an agent may draft one for a later run's user (as `workflow-audit-seed-writer` does). N1 and the checklist follow; R and N IDs kept. **No executor reads progress artifacts** (R2, §5.1), recovery included; the agent continuing the work reads them. That removes the last read by name. Implementation follow-up: `orchestrator.md` recovery step 5 and the Context Window Protection exception for progress artifacts; `orchestrator-script.md` states the same. §6.10 records that the script orchestrator may read registered artifacts for context, as it already does. |
| 1.0 | 2026-12-07 | **Scope widened to execution.** New §6 is the design source of the Routing Policy both orchestrators carry: who decides what and what reaches an executor (§6.1), status routing (§6.2), sending work back (§6.3), returning from a send-back (§6.4), the quality gate (§6.5), approval gates (§6.6), what a dispatch carries (§6.7), limits and errors (§6.8), escalation (§6.9) and where executors differ (§6.10). Two rules are new or now explicit. **No direct return to the asker** (§6.4): after a send-back, the run walks forward from the row that was sent back along its `On Success`, so a reviewer whose subject changed and a HITL row whose approved content changed run again before the asking row continues; an answer to a question that changes upstream work is a fix like any other (§6.5). **Send-back inputs** (§6.7): the target receives the reporting row's output and its own existing outputs; native orchestration previously added only the former, the Runner engine both. Approval gates (§6.6) distinguish a HITL creator row from a separate gate row, and exclude rewrites the table declares from re-approval. Purpose, scope, non-goals and checklist follow; former §6–§9 renumbered §7–§10. Table of contents added. Implementation follow-up: both orchestrators' Routing Policy. |
| 0.9 | 2026-12-05 | R6 and N3: the qualifier applies whenever a workflow has more than one row of the same reviewer, not only within one scope — rows in different groups never share a scope, yet one artifact name for both would hide which review a file holds. No change to routing. |
| 0.8 | 2026-12-05 | R6 and N3 cover the qualified review artifact name `{subagent-name}-{qualifier}.md`, used when one reviewer runs more than once in a scope, as `audit-review` does in `brownfield-pr-audit`. No change to routing. |
| 0.7 | 2026-12-05 | An `-audit` agent may be the creator half of a creator/reviewer pair when a workflow reviews its audit (§3.1, §3.3, A3), as in `brownfield-pr-audit`; it is never the reviewer half. No change to naming rules. |
| 0.6 | 2026-10-10 | Terminology aligned with `WorkflowFormat.md` 2.16: "value table" is now **block schedule**, and "value-table source" is now **schedule source**. "Value" is now **iteration** (one per block-schedule row) with an **ID**; "per-value plan" is now **per-iteration plan**. No semantic change. |
| 0.5 | 2026-10-10 | Aligned with `WorkflowFormat.md` 2.12+: On Findings is a suggested fix target, not a route. "Routes back to the creator" wording replaced in §1.1, §2.2 (Review), §3.2, §4.2, the §5.3 lifecycle and the §6 checklist; the pairing is established by the reviewer row's On Findings target. No change to naming rules. |
| 0.4 | 2026-10-10 | Terminology aligned with `WorkflowFormat.md` 2.13: value tables are declared per **block** in the `**Blocks:**` table (was "placeholder", `**Placeholders:**`). No semantic change. |
| 0.3 | 2026-10-10 | **Names do not route** (§2.1). Aligned with `WorkflowFormat.md` 2.x (*Declared, not inferred*): an executor reads only value tables a workflow declares in `**Placeholders:**`, and only the declared section; no artifact keyword changes routing. The routing/convention keyword tiers are merged into one table (§2.2). R1: the master plan is read because it is declared, not because of its name; per-value plans are revised when their value is reworked rather than immutable. R2: Progress is not read by name; resume is the executor's recovery design. §2.4 exceptions keep their names but are read because declared. N1/N2 rewritten; §5 renamed *What the Executor Reads*, with a new lifecycle. `Stage-{N}` paths become `Stage-{Stage}`. |
| 0.2 | 2026-09-27 | Aligned review routing semantics with the current status model. Review artifacts may record below-threshold findings while the reviewer returns `SUCCESS`; `COMPLETED_NEEDS_ACTION` and the correction route apply only when the reviewer's configured agent-specific action condition is met. The orchestrator never reads kebab-case artifact content; the HITL gate reads only their frontmatter. The native orchestrator reads Progress artifacts only during EXECUTION-phase recovery. Ordinary routing and stage advancement use status codes, matching `orchestrator.md`'s Context Window Protection, so §2.1, R2, §5.1 and the §5.2 lifecycle no longer describe a Progress read around every dispatch (round-seven R7-06). Ad-hoc creator/reviewer pairing may be inferred from available workflow precedent and the review responsibility, but the native orchestrator records the decision and asks the user when more than one pairing remains plausible (round-eight R8-07). |
| 0.1 | 2026-08-15 | Initial draft. Routing keywords (Plan, Progress, Review) and convention keywords (Requirements, Research) with tiered severity. Agent naming patterns (`*-review`, `*-audit`, `*-research`). All Plans semantically equal (no subtypes). Orchestrator reads master Plan only. Workflow tables are source of truth for creator/reviewer pairs. `-audit` reserved as agent suffix to distinguish from `-review` correction loops, but carries no artifact-level semantics. |
