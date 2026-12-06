---
version: "1.0"
name: "Workflow Build Workflow"
description: "Design a new or changed MOSAIC workflow from a challenged requirements dialogue, and create or modify every subagent it needs, each through its own create-review loop."
hint: "The polished, higher-cost alternative to the workflow-creator and subagent-creator utility sessions: your time goes into the requirements dialogue and one design approval, and the review loops run without you. Runs against a MOSAIC repository named in Requirements.md. For a quick change, the utility sessions are cheaper."
author: MOSAIC
id: workflow-build
referenced_agents:
  - workflow-requirements
  - workflow-requirements-review
  - workflow-designer
  - workflow-review
  - approval-presenter
  - subagent-author
  - subagent-review
  - workflow-verification
artifacts:
  - Requirements.md
  - workflow-requirements-review.md
  - WorkflowDesign.md
  - workflow-review.md
  - approval-presenter.md
  - Subagent-{Subagent}/AuthoringNotes.md
  - Subagent-{Subagent}/subagent-review.md
  - Subagent-*/AuthoringNotes.md
  - VerificationReport.md
---

<Workflow type="core" name="workflow-build" version="1.0">
## Workflow Build Workflow

**Use when:** Designing a new or changed MOSAIC workflow, together with every subagent it needs created or modified, where the result should be polished by agent review loops before a human approves it.

| Phase | Subagent | HITL | On Success | On Findings | Input | Output |
|-------|----------|:----:|------------|-------------|-------|--------|
| RESEARCH | workflow-requirements | TRUE | workflow-requirements-review | - | Requirements.md | Requirements.md |
| RESEARCH | workflow-requirements-review | FALSE | workflow-designer | workflow-requirements | Requirements.md | workflow-requirements-review.md |
| DESIGN | workflow-designer | FALSE | workflow-review | - | Requirements.md | WorkflowDesign.md |
| DESIGN | workflow-review | FALSE | approval-presenter | workflow-designer | Requirements.md, WorkflowDesign.md | workflow-review.md |
| DESIGN | approval-presenter | TRUE | [Subagent] | workflow-designer | WorkflowDesign.md, workflow-review.md | WorkflowDesign.md, approval-presenter.md |
| EXECUTION.[Subagent] | subagent-author | FALSE | subagent-review | - | Requirements.md, WorkflowDesign.md | Subagent-{Subagent}/AuthoringNotes.md |
| EXECUTION.[Subagent] | subagent-review | FALSE | COMPLETE | subagent-author | Requirements.md, WorkflowDesign.md, Subagent-{Subagent}/AuthoringNotes.md | Subagent-{Subagent}/subagent-review.md |
| REVIEW | workflow-verification | FALSE | COMPLETE | workflow-designer | Requirements.md, WorkflowDesign.md, Subagent-*/AuthoringNotes.md | VerificationReport.md |

**Blocks:**

| Block | Source | Section |
|-------|--------|---------|
| Subagent | WorkflowDesign.md | Subagents |
</Workflow>

---

## Flow

Solid arrows: the happy path (`On Success`). Dotted arrows: where findings usually go (`On Findings`). `[HITL]`: a human stop. Not drawn: `subagent-author` takes spec questions and scope proposals to `workflow-designer` as `NEEDS_CLARIFICATION`.

```mermaid
flowchart TD
    subgraph RESEARCH
        WR["workflow-requirements [HITL]"] --> WRR["workflow-requirements-review"]
        WRR -. findings .-> WR
    end
    subgraph DESIGN
        WD["workflow-designer<br/>workflow file + WorkflowDesign.md"] --> WRV["workflow-review"]
        WRV -. findings .-> WD
        WRV --> AP["approval-presenter [HITL]"]
        AP -. objections .-> WD
    end
    subgraph SUB["Subagent block: one iteration per row of the Subagents schedule, parallel where Depends On allows"]
        SA["subagent-author"] --> SR["subagent-review"]
        SR -. findings .-> SA
    end
    WRR --> WD
    AP --> SA
    SR --> VER["workflow-verification"]
    VER -. mismatches: designer adds fix iterations .-> WD
    VER --> DONE(["Workflow and subagents written, consistent"])
```

---

## Design Rationale

**Why this workflow exists.** The utility `workflow-creator` and `subagent-creator` sessions produce good results, but subagent creation takes many rounds and the human is the reviewer in every one. This workflow moves those rounds into create-review loops and keeps the human where agents cannot replace them: saying what they want, and approving the converged design. It costs more than a utility session. The utilities stay for quick work; this is for polished results.

**Named for what it builds.** A run builds a workflow together with the subagents it needs, new or changed. "Build" covers both, where "creation" would suggest new work only and "authoring" would suggest the workflow file alone.

**Shaped after `brownfield-tdd`,** the most battle-tested workflow: requirements, then design, then a block of per-unit create-review loops, then one integration check whose findings go back to the planner. What changes is where the human sits. It follows `requirements-to-test-cases`: human approval on an `approval-presenter` row reached only after review converges, not on the creator row.

**The requirements phase is the pushy one.** Every agent after it runs without the user until the design gate, so a decision missing from `Requirements.md` gets made by an agent, silently. `workflow-requirements` challenges the goal rather than transcribing it. It checks overlap with the catalog itself, from the registries, so a separate research row would add an invocation and a lossy handoff for little. `workflow-requirements-review` catches what both sides of a long dialogue missed.

**Dedicated agents, not the generic ones.** `requirements-refinement`, `requirements-review`, `codebase-research` and `build-review` are shared across many workflows. Teaching them what a workflow design needs would mean either changing their behaviour, which breaks other workflows, or filling their injections, which apply to every workflow deployed alongside this one. Catalog research is also far from what `codebase-research` was built for.

**The MOSAIC root comes from `Requirements.md`.** Every agent reads the format and design documents live from the MOSAIC repository named there, rather than carrying a copy in its instructions. Then a protocol or format change reaches the agents at once, and a deployment that is never updated cannot keep producing outdated subagents. The agents carry the experience accumulated in the utility creators, which their specs name as source material.

**One design artifact, one approval.** `WorkflowDesign.md` holds the design decisions, a spec for every subagent to create or modify, and the `Subagents` block schedule. The human approves the workflow and the subagent specs together, and the approved artifact is the block's schedule source. An iteration's ID is separate from the subagent it targets, because a fix to a subagent whose iteration has completed is a new iteration (`WorkflowFormat.md` §9.3).

**Initiative goes through the designer.** Authoring often finds what the design did not foresee. `subagent-author` neither drops such ideas nor builds them in alone: it proposes them to `workflow-designer` as `NEEDS_CLARIFICATION`, which the orchestrator routes to the agent that wrote the spec. A `subagent-review` finding that a subagent exceeds its spec states that the change is unapproved, not that it must go, and the author takes it to the designer rather than trimming good work. The designer records each decision as a spec amendment in `WorkflowDesign.md`. Amendments made during the block are not re-approved by the human; `workflow-verification` lists them in `VerificationReport.md` for the human's diff review.

**No gate inside the block, and none at the end.** Subagent loops converge under `subagent-review`. Cross-subagent problems are caught by `workflow-verification`. The final human check is the user's review of the diff before committing. The orchestrator's limit on review rounds bounds every loop.

**Fix targets.** Each reviewer's fix target is its creator. `approval-presenter` sends objections to `workflow-designer`. `workflow-verification` runs after the block has exited, so its fix target is `workflow-designer`, which revises the design and adds fix iterations. The revision resets the approval stamp on `WorkflowDesign.md`, so the fix passes back through review and the human gate before the new iterations run.

**No deploy smoke test.** A `mosaic-deploy --dry-run` step was considered. It would catch only structural slips, which every file's dedicated reviewer already catches, at the cost of binary paths in the requirements and a scratch workspace.

**The standard stays human-owned.** The designer and author write catalog workflows and subagents only, never design documents or utility agents. Those are the standard every review measures against; if the workflow could rewrite them, the standard would drift with the thing being measured.

---

## Changelog

| Version | Date | Author | Summary |
|---------|------|--------|---------|
| 1.0 | 2026-12-06 | MOSAIC | Initial version |

---

## Open Ideas / Dead Ends

**Ideas under consideration:**
- **`workflow-audit`, built with this one.** An audit front end that assesses an existing workflow and its subagents and writes its findings as `Requirements.md` for this workflow, which already handles modifying both. It needs dedicated `-audit` agents (assessing existing work), not the `-review` agents here. Build it with this workflow after this workflow's first real run, then point it at this workflow.

**Dead ends (tried and rejected):**
- **`codebase-research` for catalog overlap** — rejected; see Design Rationale.
- **Deploy dry-run in verification** — rejected; see Design Rationale.
- **Names `workflow-authoring` and `workflow-creation`** — rejected; see Design Rationale.
