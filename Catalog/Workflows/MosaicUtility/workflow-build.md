---
version: "2.0"
name: "Workflow Build Workflow"
description: "Design a new or changed MOSAIC workflow from a challenged requirements dialogue, and create or modify every subagent it needs, each through its own create-review loop."
hint: "The polished, higher-cost alternative to the workflow-creator and subagent-creator utility sessions: your time goes into the requirements dialogue, brainstorming with the designer and the design approval, and the review loops run without you. A design change made while agents are built comes back to you for approval before it is built. Reads the standard from a MOSAIC repository and writes into the target catalog Requirements.md names (MOSAIC's own catalog by default). For a quick change, the utility sessions are cheaper."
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
  - Subagent-*/Spec.md
  - DesignAnswers.md
  - workflow-review.md
  - approval-presenter.md
  - Subagent-{Subagent}/Spec.md
  - Subagent-{Subagent}/AuthoringNotes.md
  - Subagent-{Subagent}/subagent-review.md
  - Subagent-*/AuthoringNotes.md
  - VerificationReport.md
---

<Workflow type="core" name="workflow-build" version="2.0">
## Workflow Build Workflow

**Use when:** Designing a new or changed MOSAIC workflow, together with every subagent it needs created or modified, where the result should be polished by agent review loops before a human approves it.

| Phase | Subagent | HITL | On Success | On Findings | Input | Output |
|-------|----------|:----:|------------|-------------|-------|--------|
| RESEARCH | workflow-requirements | FALSE | workflow-requirements-review | - | Requirements.md | Requirements.md |
| RESEARCH | workflow-requirements-review | FALSE | workflow-designer | workflow-requirements | Requirements.md | workflow-requirements-review.md |
| DESIGN | workflow-designer | FALSE | workflow-review | - | Requirements.md | WorkflowDesign.md, Subagent-*/Spec.md, DesignAnswers.md |
| DESIGN | workflow-review | FALSE | approval-presenter | workflow-designer | Requirements.md, WorkflowDesign.md, Subagent-*/Spec.md | workflow-review.md |
| DESIGN | approval-presenter | TRUE | [Subagent] | workflow-designer | WorkflowDesign.md, Subagent-*/Spec.md, workflow-review.md | WorkflowDesign.md, Subagent-*/Spec.md, approval-presenter.md |
| EXECUTION.[Subagent] | subagent-author | FALSE | subagent-review | - | WorkflowDesign.md, Subagent-{Subagent}/Spec.md, DesignAnswers.md | Subagent-{Subagent}/AuthoringNotes.md |
| EXECUTION.[Subagent] | subagent-review | FALSE | COMPLETE | subagent-author | WorkflowDesign.md, Subagent-{Subagent}/Spec.md, DesignAnswers.md, Subagent-{Subagent}/AuthoringNotes.md | Subagent-{Subagent}/subagent-review.md |
| REVIEW | workflow-verification | FALSE | COMPLETE | workflow-designer | Requirements.md, WorkflowDesign.md, Subagent-*/Spec.md, DesignAnswers.md, Subagent-*/AuthoringNotes.md | VerificationReport.md |

**Blocks:**

| Block | Source | Section |
|-------|--------|---------|
| Subagent | WorkflowDesign.md | Subagents |
</Workflow>

---

## Flow

Solid arrows: the happy path (`On Success`). Dotted arrows: where findings usually go (`On Findings`). `[HITL]`: a human stop. `workflow-requirements` and `workflow-designer` talk with the user during their work; that dialogue is not a gate.

Not drawn: during the block, `subagent-author` takes questions and proposals to `workflow-designer` as `NEEDS_CLARIFICATION`. When the designer only answers or declines (recorded in `DesignAnswers.md`, which binds nothing), every approved artifact is as it was, so the run walks past `workflow-review` and `approval-presenter` and the asking iteration continues. When the designer amends the design, it reworks only the asking iteration's spec and adds, for every other agent the amendment affects, a fix iteration that depends on the asking iteration; it rewrites `WorkflowDesign.md`, so `workflow-review` and then `approval-presenter` run again before the asking iteration continues, and no work built on the amendment starts before the human has approved it.

```mermaid
flowchart TD
    subgraph RESEARCH
        WR["workflow-requirements<br/>(dialogue with the user)"] --> WRR["workflow-requirements-review"]
        WRR -. findings .-> WR
    end
    subgraph DESIGN
        WD["workflow-designer (dialogue with the user)<br/>workflow file, WorkflowDesign.md, one Spec.md per iteration"] --> WRV["workflow-review"]
        WRV -. findings .-> WD
        WRV --> AP["approval-presenter [HITL]<br/>design and specs"]
        AP -. objections .-> WD
    end
    subgraph SUB["Subagent block: one iteration per row of the Subagents schedule, parallel where Depends On allows"]
        SA["subagent-author"] --> SR["subagent-review"]
        SR -. findings .-> SA
    end
    WRR --> WD
    AP --> SA
    SA -. question or proposal .-> WD
    SR --> VER["workflow-verification"]
    VER -. mismatches at or above the bar: designer adds fix iterations .-> WD
    VER --> DONE(["Workflow and subagents written, consistent"])
```

---

## Design Rationale

**Why this workflow exists.** The utility `workflow-creator` and `subagent-creator` sessions produce good results, but subagent creation takes many rounds and the human is the reviewer in every one. This workflow moves those rounds into create-review loops and keeps the human where agents cannot replace them: saying what they want, brainstorming the design, and approving it. It costs more than a utility session. The utilities stay for quick work; this is for polished results.

**Named for what it builds.** A run builds a workflow together with the subagents it needs, new or changed. "Build" covers both, where "creation" would suggest new work only and "authoring" would suggest the workflow file alone.

**Shaped after `brownfield-tdd`,** the most battle-tested workflow: requirements, then design, then a block of per-unit create-review loops, then one integration check whose findings go back to the planner. What changes is where the human sits.

**The requirements phase settles what only the user can decide.** `workflow-requirements` talks with the user from its first dispatch and challenges the goal rather than transcribing it. It settles the outcome, background, constraints, the gates the user wants and the decisions only the user can take. Design-level choices (how steps become rows, how units divide, which agents, how an input reaches a row) are delegated to the designer by default unless the user wants to pin one, and an option the agent drafted is never recorded as the user's requirement. The skill's premise that a design step without the user decides silently holds here only in part: the designer now talks with the user, `workflow-review` lists every undelegated decision, and the human approves the design before anything is built on it. A seed is preserved whole, and the requirements say which of its items the user decided and which stay background, evidence or non-binding hints. The agent checks overlap itself, from the registries, so a separate research row would add an invocation and a lossy handoff for little. `workflow-requirements-review` catches what both sides of a long dialogue missed.

**No separate requirements sign-off.** The requirements row is not gated: gating the creator of a review loop showed the human drafts the reviewer then sent back, three approvals for one converged artifact in the first run. The user is in the dialogue at every dispatch anyway, and the design gate is where the user signs off what gets built.

**The design approval sits after review converges.** Both gate shapes are sound in the right place. `HITL TRUE` on `workflow-designer` was considered, since the designer now talks with the user: it would gate every designer dispatch, including each review-fix round and every answer to an author inside the block, and show the human drafts `workflow-review` would reject. An `approval-presenter` row after `workflow-review` fires once per convergence and only when approved content changed. It lists `WorkflowDesign.md` and every `Subagent-*/Spec.md` in its Output, because what a gate row approved is its Outputs: a later change to any of them re-arms the gate.

**Dedicated agents, not the generic ones.** `requirements-refinement`, `requirements-review`, `codebase-research` and `build-review` are shared across many workflows. Teaching them what a workflow design needs would mean either changing their behaviour, which breaks other workflows, or filling their injections, which apply to every workflow deployed alongside this one. Catalog research is also far from what `codebase-research` was built for.

**Standard from MOSAIC, output into the target catalog.** `Requirements.md` names two places: the MOSAIC root, from which every agent reads the format, the design documents, the protocol and the skills live, and the target catalog, into which the workflow and its agents are written and registered (MOSAIC's own `Catalog/` by default). Reading the standard live means a protocol or format change reaches the agents at once, and a deployment that is never updated cannot keep producing outdated subagents. When the target is another catalog, overlap and reuse are checked against it and against MOSAIC's catalog, since MOSAIC's agents are deployed alongside; its agents take ids from 1000 and are held to the lenient conformance mode, MOSAIC's own to the strict one.

**One design, one spec per iteration.** `WorkflowDesign.md` holds the workflow design only: decisions, agent gaps, the shared contracts several agents depend on, the `Subagents` block schedule and the amendment log. Each iteration's spec is its own `Subagent-{ID}/Spec.md`, so an author and its reviewer receive their own spec, the design they can follow pointers into, and the designer's answers, not every other agent's spec; and no spec text can collide with the schedule heading. The human approves the design and every spec together. A spec whose iteration is removed or renamed before it starts is rewritten as withdrawn rather than left as it was, because `Subagent-*/Spec.md` still matches it and review, approval and verification would otherwise read it as live. An iteration's ID is separate from the agent it targets, because further work on an agent whose iteration has completed is a new iteration (`WorkflowFormat.md` §9.3).

**Specs settle what the workflow depends on; authors decide the rest.** A spec settles the agent's responsibility, scope, inputs, outputs and their relied-on shape, the statuses its rows route on, and what must stay unchanged; it says that everything else (wording, process, the rest of the status mapping, injections, tools, tier) is the author's. An author's addition inside that share is its own recorded decision and is judged only on craft. A change to what the spec settles, or a contradiction with another agent or the workflow, is a proposal the author takes to the designer before review; `subagent-review` reports one it finds as unapproved and sends it back, and never decides whether it stays.

**Designer answers inside the block: only approved text binds.** An author's question or proposal goes to `workflow-designer`, which either answers it, declines it, or amends the design. What an agent must do is what the approved text says: the spec as approved, the shared contracts and decisions it points at, and the workflow file. An amendment is the only way to change that. It is logged in `WorkflowDesign.md` in the same invocation - a change to the workflow file included - so `workflow-review` re-reviews it and `approval-presenter` shows it to the human before the asking iteration continues (`OrchestrationSemantics.md` §6.4 to §6.6). An answer or a declined proposal goes to `DesignAnswers.md` only. It binds nothing: it guides the author within what the approved text already allows, and it never makes a departure from that text acceptable. `subagent-review` judges the file against the approved text alone, and `workflow-verification` reports a departure that only an answer supports as unapproved, at a severity that requires rework; the author then proposes it and it becomes an amendment, or it goes. So an amendment mis-filed as an answer cannot be built without review and the human: the limit the human approves in advance is the approved text itself, and two agents enforce it. Neither reviewer nor gate re-runs for an answer, because nothing they cover changed.

**An amendment reaches only work that waits for the gate.** Walking forward through `workflow-review` and `approval-presenter` holds the asking iteration, and nothing holds the others: they may be running, and their authors and reviewers read their specs, the shared contracts and the decisions at every dispatch. An amendment written into any of those would be built before the human saw it. So an amendment made inside the block reworks the asking iteration's spec only. Every other agent it affects gets a new fix iteration, with its own spec, that depends on the asking iteration, which completes only after the gate has passed. A change to a shared contract or decision is stated in full in its amendment entry and binds only the specs that name it; the sections themselves stay as approved until the designer next revises the design after the block has exited. An iteration judges fit to the workflow by the rows its spec quotes, so a workflow-file change reaches it only through a fix iteration too. The price is an extra iteration for an affected agent whose own iteration had not yet started; the designer cannot see which iterations have started, and no executor rule would hold one. `subagent-author` raises a follow-up it finds for another agent or file the same way, as a proposal, so that no follow-up is left in notes nobody acts on.

**No gate inside the block, and none at the end.** Subagent loops converge under `subagent-review`. Cross-subagent problems are caught by `workflow-verification`. The final human check is the user's review of the diff before committing, with `VerificationReport.md` beside it. The orchestrator's limit on review rounds bounds every loop.

**Fix targets.** Each reviewer's fix target is its creator. `approval-presenter` sends objections to `workflow-designer`. `workflow-verification` runs after the block has exited, so its fix target is `workflow-designer`, which revises the design and adds fix iterations; the revision passes back through review and the human gate before the new iterations run. Verification sends the run back only for mismatches at or above its severity bar (MAJOR by default, set per project at deploy); lower ones are listed in its report for the user, so a small departure costs neither a redesign round nor silence.

**Shared registry text has an owner.** Authors edit their own registry row. Shared text in a registry (a category's purpose line, its lists of what the agents do) is the designer's to decide: when the design changes what it must say, the designer assigns the edit to one iteration's spec, and that iteration's author makes it under review. `workflow-verification` reports registry prose that names the workflow or its agents wrongly.

**One version bump per agent per run.** An agent touched by several iterations of one run ends at its pre-run version bumped once, at the level of the largest change; a new agent stays `1.0.0`. The workflow file follows the same rule.

**No deploy smoke test.** A `mosaic-deploy --dry-run` step was considered. It would catch only structural slips, which every file's dedicated reviewer already catches, at the cost of binary paths in the requirements and a scratch workspace.

**The standard stays human-owned.** The designer and author write catalog workflows and subagents only, never design documents, skills or utility agents. Those are the standard every review measures against; if the workflow could rewrite them, the standard would drift with the thing being measured.

---

## Changelog

| Version | Date | Author | Summary |
|---------|------|--------|---------|
| 2.0 | 2026-12-07 | MOSAIC | Fixes from the `workflow-audit` run of 1.0. `workflow-requirements` no longer gated (dialogue at every dispatch; design gate is the sign-off). One `Subagent-{ID}/Spec.md` per iteration, written by the designer and approved with `WorkflowDesign.md`; block rows read their own spec instead of the whole design and the requirements. New `DesignAnswers.md` for designer answers and declined proposals, which bind nothing: reviewers and verification judge against approved text only, and every amendment passes `workflow-review` and the gate again before work built on it starts (in-block amendments rework only the asking iteration's spec; other affected agents get fix iterations depending on it). Target catalog separate from the MOSAIC root. Rationale rewritten to match `OrchestrationSemantics.md` §6. |
| 1.0 | 2026-12-06 | MOSAIC | Initial version |

---

## Open Ideas / Dead Ends

**Ideas under consideration:**
- **Iteration states for the designer.** Inside the block the designer reworks in place only the asking iteration, which the gate holds, and adds a fix iteration for every other affected agent. If an executor passed iteration states with a send-back, an iteration that has not started could be reworked in place instead, with a dependency on the asking iteration added so that it waits for the gate. That needs an executor rule (`OrchestrationSemantics.md` §6.7), not a workflow change.

**Related workflow:** `workflow-audit` (`Catalog/Workflows/MosaicUtility/workflow-audit.md`) audits an existing workflow and its subagents and writes its approved findings as the `Requirements.md` seed for a run of this workflow, which challenges them with the user before anything is built.

**Dead ends (tried and rejected):**
- **`codebase-research` for catalog overlap** - rejected; see Design Rationale.
- **Deploy dry-run in verification** - rejected; see Design Rationale.
- **Names `workflow-authoring` and `workflow-creation`** - rejected; see Design Rationale.
- **`HITL TRUE` on `workflow-designer` instead of the `approval-presenter` row** - rejected in 2.0; see Design Rationale.
- **`HITL TRUE` on `workflow-requirements`** - the 1.0 shape; removed in 2.0, see Design Rationale.
- **Spec amendments during the block without re-review and re-approval** - the 1.0 rule; contradicts the executor's routing policy and let the approved design change unseen. Replaced in 2.0 by the answer / amendment line.
