---
version: "1.0"
name: "Greenfield Big TDD Workflow"
description: "Building a new application from scratch, test-first, when it is too big for one planner and one contracts designer - split into domains that are each designed, planned and built on their own, then proven to work together."
hint: "For apps that overwhelm greenfield-tdd; for normal-size apps use greenfield-tdd, which costs far less. New and not yet proven in practice. The split into domains decides everything downstream, so read it carefully at the approval. You approve twice (requirements, system design); stops for a domain's UI design or plan are off unless you ask the architect for them. Run it with dispatch parallel to build independent domains side by side. Not compatible with the Runner, which does not run nested blocks."
author: MOSAIC
id: greenfield-big-tdd
referenced_agents:
  - requirements-refinement
  - requirements-review
  - approval-presenter
  - system-architect
  - system-architecture-review
  - ui-designer
  - ui-design-review
  - planner-tdd-soft
  - plan-review
  - contracts-designer
  - contracts-review
  - test-writer-tdd
  - tests-review-tdd
  - implementation-tdd
  - implementation-review
  - domain-test-runner
  - ui-review
  - test-runner
artifacts:
  - Requirements.md
  - requirements-review.md
  - approval-presenter-requirements.md
  - SystemDesign.md
  - Domain-*/Requirements.md
  - system-architecture-review.md
  - approval-presenter-design.md
  - Domain-{Domain}/Requirements.md
  - Domain-{Domain}/UIDesign.md
  - Domain-{Domain}/ui-design-review.md
  - Domain-{Domain}/approval-presenter-ui.md
  - Domain-{Domain}/UIDesign*.md
  - Domain-{Domain}/Plan.md
  - Domain-{Domain}/Stage-*/Plan.md
  - Domain-{Domain}/Stage-*/PlanProgress.md
  - Domain-{Domain}/plan-review.md
  - Domain-{Domain}/approval-presenter-plan.md
  - Domain-{Domain}/ContractsDesign.md
  - Domain-{Domain}/contracts-review.md
  - Domain-{Domain}/Stage-{Stage}/Plan.md
  - Domain-{Domain}/Stage-{Stage}/PlanProgress.md
  - Domain-{Domain}/Stage-{Stage}/tests-review-tdd.md
  - Domain-{Domain}/Stage-{Stage}/implementation-review.md
  - Domain-{Domain}/TestResults.md
  - Domain-*/UIDesign*.md
  - ui-review.md
  - TestResults.md
---

<Workflow type="core" name="greenfield-big-tdd" version="1.0">
## Greenfield Big TDD Workflow

**Use when:** Building a **new application from scratch**, test-first, that is **too big for one planner and one contracts designer** - it is split into domains, each designed, planned and built on its own, then proven to work together.

| Phase | Subagent | HITL | On Success | On Findings | Input | Output |
|-------|----------|:----:|------------|-------------|-------|--------|
| RESEARCH | requirements-refinement | FALSE | requirements-review | - | Requirements.md | Requirements.md |
| RESEARCH | requirements-review | FALSE | approval-presenter(requirements) | requirements-refinement | Requirements.md | requirements-review.md |
| RESEARCH | approval-presenter(requirements) | TRUE | system-architect | requirements-refinement | Requirements.md, requirements-review.md | Requirements.md, approval-presenter-requirements.md |
| ARCHITECTURE | system-architect | FALSE | system-architecture-review | - | Requirements.md | SystemDesign.md, Domain-*/Requirements.md |
| ARCHITECTURE | system-architecture-review | FALSE | approval-presenter(design) | system-architect | Requirements.md, SystemDesign.md, Domain-*/Requirements.md | system-architecture-review.md |
| ARCHITECTURE | approval-presenter(design) | TRUE | [Domain] | system-architect | SystemDesign.md, system-architecture-review.md | SystemDesign.md, approval-presenter-design.md |
| DESIGN.[Domain].[UI].Design | ui-designer | FALSE | ui-design-review | - | SystemDesign.md, Domain-{Domain}/Requirements.md | Domain-{Domain}/UIDesign.md |
| DESIGN.[Domain].[UI].Design | ui-design-review | FALSE | COMPLETE | ui-designer | SystemDesign.md, Domain-{Domain}/Requirements.md, Domain-{Domain}/UIDesign.md | Domain-{Domain}/ui-design-review.md |
| DESIGN.[Domain].[UI].Approval | approval-presenter(ui) | TRUE | COMPLETE | - | Domain-{Domain}/UIDesign.md, Domain-{Domain}/ui-design-review.md | Domain-{Domain}/UIDesign.md, Domain-{Domain}/approval-presenter-ui.md |
| PLANNING.[Domain] | planner-tdd-soft | FALSE | plan-review | - | SystemDesign.md, Domain-{Domain}/Requirements.md, Domain-{Domain}/UIDesign*.md | Domain-{Domain}/Plan.md, Domain-{Domain}/Stage-*/Plan.md, Domain-{Domain}/Stage-*/PlanProgress.md |
| PLANNING.[Domain] | plan-review | FALSE | [PlanApproval] | planner-tdd-soft | Domain-{Domain}/Requirements.md, Domain-{Domain}/UIDesign*.md, Domain-{Domain}/Plan.md, Domain-{Domain}/Stage-*/Plan.md, Domain-{Domain}/Stage-*/PlanProgress.md | Domain-{Domain}/plan-review.md |
| PLANNING.[Domain].[PlanApproval] | approval-presenter(plan) | TRUE | COMPLETE | - | Domain-{Domain}/Plan.md, Domain-{Domain}/Stage-*/Plan.md, Domain-{Domain}/plan-review.md | Domain-{Domain}/Plan.md, Domain-{Domain}/Stage-*/Plan.md, Domain-{Domain}/approval-presenter-plan.md |
| DESIGN.[Domain] | contracts-designer | FALSE | contracts-review | - | SystemDesign.md, Domain-{Domain}/Requirements.md, Domain-{Domain}/UIDesign*.md, Domain-{Domain}/Plan.md, Domain-{Domain}/Stage-*/Plan.md | Domain-{Domain}/ContractsDesign.md |
| DESIGN.[Domain] | contracts-review | FALSE | [Stage] | contracts-designer | Domain-{Domain}/UIDesign*.md, Domain-{Domain}/Plan.md, Domain-{Domain}/Stage-*/Plan.md, Domain-{Domain}/ContractsDesign.md | Domain-{Domain}/contracts-review.md |
| EXECUTION.[Domain].[Stage].Test | test-writer-tdd | FALSE | tests-review-tdd | - | Domain-{Domain}/Stage-{Stage}/Plan.md, Domain-{Domain}/ContractsDesign.md, Domain-{Domain}/UIDesign*.md, Domain-{Domain}/Stage-{Stage}/PlanProgress.md | Domain-{Domain}/Stage-{Stage}/PlanProgress.md |
| EXECUTION.[Domain].[Stage].Test | tests-review-tdd | FALSE | COMPLETE | test-writer-tdd | Domain-{Domain}/Stage-{Stage}/Plan.md, Domain-{Domain}/ContractsDesign.md, Domain-{Domain}/UIDesign*.md, Domain-{Domain}/Stage-{Stage}/PlanProgress.md | Domain-{Domain}/Stage-{Stage}/tests-review-tdd.md |
| EXECUTION.[Domain].[Stage].Implementation | implementation-tdd | FALSE | implementation-review | - | Domain-{Domain}/Stage-{Stage}/Plan.md, Domain-{Domain}/ContractsDesign.md, Domain-{Domain}/UIDesign*.md, Domain-{Domain}/Stage-{Stage}/PlanProgress.md | Domain-{Domain}/Stage-{Stage}/PlanProgress.md |
| EXECUTION.[Domain].[Stage].Implementation | implementation-review | FALSE | COMPLETE | implementation-tdd | Domain-{Domain}/Stage-{Stage}/Plan.md, Domain-{Domain}/ContractsDesign.md, Domain-{Domain}/UIDesign*.md, Domain-{Domain}/Stage-{Stage}/PlanProgress.md | Domain-{Domain}/Stage-{Stage}/implementation-review.md |
| REVIEW.[Domain] | domain-test-runner | FALSE | COMPLETE | planner-tdd-soft | Domain-{Domain}/Requirements.md, Domain-{Domain}/Plan.md | Domain-{Domain}/TestResults.md |
| REVIEW | ui-review | FALSE | test-runner | system-architect | Requirements.md, SystemDesign.md, Domain-*/UIDesign*.md | ui-review.md |
| REVIEW | test-runner | FALSE | COMPLETE | system-architect | Requirements.md | TestResults.md |

**Blocks:**

| Block | Source | Section |
|-------|--------|---------|
| Domain | SystemDesign.md | Domains |
| UI | Domain-{Domain}/Requirements.md | UI Design Schedule |
| PlanApproval | Domain-{Domain}/Requirements.md | Plan Approval Schedule |
| Stage | Domain-{Domain}/Plan.md | Stages |

**Groups:**

| Block | Approach | Groups |
|-------|----------|--------|
| UI | Reviewed | Design |
| UI | Approved | Design, Approval |
| Stage | TDD | Test, Implementation |
| Stage | Implementation-First | Implementation, Test |
| Stage | Implementation-Only | Implementation |
| Stage | Tests-Only | Test |

**Notes:**
- The user's objections at approval-presenter(ui) belong to ui-designer, and at approval-presenter(plan) to planner-tdd-soft, in the same Domain iteration.
- Never have more than one dispatch open among system-architect, system-architecture-review and approval-presenter(design), even when domains run in parallel: they work on the same SystemDesign.md, and overlapping work would be overwritten or approved unseen. When another domain's question for system-architect arrives meanwhile, hold it until the open dispatch has returned. Work on the other domains continues.
</Workflow>

---

## Flow

Solid arrows: the happy path (`On Success`). Dotted arrows: where findings usually go. `[HITL]`: a human stop. Each stage runs the groups its `Approach` lists; `TDD` is drawn. The UI block and the PlanApproval block run only where the domain's schedule has a row for them.

```mermaid
flowchart TD
    subgraph RESEARCH
        RF["requirements-refinement<br/>(dialogue with the user)"] --> RV["requirements-review"]
        RV -. findings .-> RF
        RV --> APR["approval-presenter(requirements) [HITL]"]
        APR -. objections .-> RF
    end
    subgraph ARCHITECTURE
        SA["system-architect (dialogue with the user)<br/>SystemDesign.md + one Requirements.md per domain"] --> SAR["system-architecture-review"]
        SAR -. findings .-> SA
        SAR --> APD["approval-presenter(design) [HITL]"]
        APD -. objections .-> SA
    end
    subgraph DOMAIN["Domain block: one iteration per domain, parallel where Depends On allows"]
        subgraph UI["UI block: only domains with a UI"]
            UD["ui-designer"] --> UDR["ui-design-review"]
            UDR -. findings .-> UD
            UDR --> APU["approval-presenter(ui) [HITL]<br/>only when Approach is Approved"]
            APU -. objections .-> UD
        end
        PL["planner-tdd-soft"] --> PR["plan-review"]
        PR -. findings .-> PL
        subgraph PA["PlanApproval block: only where asked for"]
            APP["approval-presenter(plan) [HITL]"]
        end
        APP -. objections .-> PL
        CD["contracts-designer"] --> CR["contracts-review"]
        CR -. findings .-> CD
        subgraph STAGE["Stage block: one iteration per stage of the domain's plan"]
            TW["test-writer-tdd"] --> TR["tests-review-tdd"]
            TR -. findings .-> TW
            TR --> IT["implementation-tdd"]
            IT --> IR["implementation-review"]
            IR -. findings .-> IT
        end
        DT["domain-test-runner"]
        APU --> PL
        PR --> APP
        APP --> CD
        CR --> TW
        IR --> DT
        DT -. failures: planner adds a fix stage .-> PL
    end
    APR --> SA
    APD --> UD
    DT --> UR["ui-review<br/>UI code of the whole app"]
    UR --> T["test-runner<br/>whole suite"]
    UR -. findings: architect adds a fix domain .-> SA
    T -. failures: architect adds a fix domain .-> SA
    T --> DONE(["App built, wired together, tests green"])
```

---

## Design Rationale

**Why a separate workflow.** `greenfield-tdd` gives one planner and one contracts designer the whole app. Past a certain size neither can hold it, and quality drops gradually. Here each of them holds one domain. The price is more invocations and a harder job for the architect, so normal-size apps stay with `greenfield-tdd`.

**Domain block around a Stage block.** Everything `greenfield-tdd` does after the system design runs once per domain. `Depends On` between domains is the only thing that orders them; all others may run side by side. Two outer blocks, one for logic and one for UI, were considered, because they would let UI domains have different rows. They need two inner stage blocks, block names are unique, and `planner-tdd-soft` writes a table headed `Stage`; so this would mean changing a shared agent.

**The scope of a domain travels in `Domain-{Domain}/Requirements.md`.** The architect allocates the approved requirements to domains and writes one file per domain. The shared planner and its reviewer then work unchanged: they receive a requirements document they must cover in full. With the app's `Requirements.md` in its place, `plan-review` would report every other domain's requirements as missing.

**What domains know about each other.** Iterations cannot read each other's artifacts. A domain learns about another in two ways: the architect states in both domains' requirements what one provides to the other, as behaviour, and the provider's finished code is in the workspace, because a domain starts only after every domain it depends on has completed. Exact signatures stay with the provider's contracts designer. Having the architect write them would rebuild the bottleneck this workflow removes.

**Three layers of wiring proof.** (1) A dependent domain's tests must use the real provider. (2) The split ends with an integration domain that depends on all others, assembles the app and builds the tests that cross domain boundaries, through the same planned and reviewed stages as any domain. (3) `domain-test-runner` runs the tests of the domain and of all it builds on before anything else builds on it, and its findings go to the domain's own planner. `test-runner` at the end runs everything once more.

**Why `test-runner` does not do the per-domain run.** It always runs the whole suite and nothing but named suites narrows it, by design. During the Domain block the whole suite contains tests of sibling domains that are red on purpose.

**Why `domain-test-runner` reads the domain's plan.** Purely visual work may be built without tests, so a domain can rightly have none. The architect cannot know this in advance; the planner decides it per stage. The `Approach` column of `Plan.md` tells the runner whether finding no tests is as planned or means that tests are missing.

**UI work is conditional through an empty schedule.** Only innermost blocks have groups, so the Domain block cannot select UI rows by group. The UI rows are a small block of their own whose schedule the architect writes: one row for a domain with a UI, none for a domain without, and an empty schedule exits at once. UI design runs before the plan so that the plan and contracts are made for known screens. `UIDesign*.md` in later rows is a wildcard because the file does not exist for a domain without a UI.

**Rework of a completed UI design** is a new row in the domain's UI schedule, which the architect adds together with what is wrong and what must be true afterwards. The new iteration revises the same `UIDesign.md`. This costs an architect dispatch and its review but no approval, because the domain requirements are not approved content.

**UI quality and consistency.** The architect settles UI foundations with the user. A domain that builds the shared look comes before the other UI domains, and each UI design is reviewed against the foundations. Domains built in parallel still cannot see each other's designs, and no other reviewer specialises in UI, so `ui-review` reads the UI code of the whole app at the end. It reads code only. It sits before `test-runner` so that the tested state is the final one. For an app with no UI it passes at once; that one short dispatch is cheaper than another conditional block.

**Gates.** Two fixed gates, both approval after convergence: the user sees requirements and system design once the reviewer has passed them. The per-domain gates use the same presenter but are optional: `approval-presenter(ui)` sits in a group that only the `Approved` approach runs, and `approval-presenter(plan)` in a block that is empty unless the user asked for the stop. So the user sees only converged versions and can still have no stop at all, with no change to the format or the orchestration rules. Contracts have no gate: they are dense, have a reviewer, and the stop would repeat for every domain. The `HITL` column of the Domains schedule can still gate a whole domain, which stops at every agent in it.

**A plan is approved once.** After the PlanApproval iteration has completed, fix stages the planner adds are not presented again, because a completed iteration does not run again. The user accepted this.

**The user approves `SystemDesign.md`, not the domain requirements.** Those only allocate what is already approved in `Requirements.md` and `SystemDesign.md`; `system-architecture-review` checks that they add nothing. They can therefore carry clarifications and schedules without a new approval each time.

**Questions go up.** With no gate, an agent that lacks information returns it, and the orchestrator takes it to the row that can supply it: contracts designer, planner, UI designer, architect, requirements. An answer from the architect that leaves `SystemDesign.md` alone passes its review and walks past the gate.

**One architect dispatch at a time.** On the happy path `system-architect` runs once. Off it, two domains built side by side can each raise a question to it, and nothing in the shared routing policy makes the second wait for the first. Both dispatches would rewrite `SystemDesign.md`, and a rewrite while the approval is open could be stamped as approved without the user having seen it. A note prevents this, because the tables have no way to say it. Only an LLM orchestrator reads notes, and only the native one runs nested blocks at all.

**Plan and contracts are checked against the UI design.** `plan-review` and `contracts-review` receive the UI design and check against it when one is among their inputs. Otherwise a screen left out of the plan would be missed by every stage and found only by `ui-review`, at the price of a fix domain. `contracts-review` does not receive the domain's requirements: it measures the contracts against the plan, which `plan-review` has already checked against those requirements.

**Domains added in mid-block** depend on the domain whose question caused them. A schedule row counts as soon as it is written, and sibling domains keep completing and starting others while the changed split is still being reviewed and approved. Only the asking domain waits for that, so a row that depends on it cannot start early. Work the asking domain needs first therefore joins its own scope instead of becoming a domain ahead of it. The architect's instructions carry this rule, its reviewer checks it, and the schedule itself enforces it for any executor.

**Fix targets.** Each reviewer's target is its creator. `domain-test-runner` runs inside the domain, so its target is that domain's planner. `ui-review` and `test-runner` run after the Domain block has exited, when completed domains are frozen; their target is `system-architect`, the producer of the Domains schedule, which adds a fix domain. That changes the approved split, so the user approves it. The two optional presenters have no declared target because their creators are in another scope; a note names them.

---

## Changelog

| Version | Date | Author | Summary |
|---------|------|--------|---------|
| 1.0 | 2026-12-23 | MOSAIC | Initial version |

---

## Open Ideas / Dead Ends

**Ideas under consideration:**
- **A UI specialist for writing UI code.** Stages with UI are built by `implementation-tdd` from the UI design. A UI-specific group in the Stage block would need a new approach token, which `planner-tdd-soft` cannot write today.
- **A lighter path for late fixes.** A failure in the final run needs a fix domain with its own plan and contracts. Revisit if final failures turn out to be frequent.

**Dead ends (tried and rejected):**
- **Two outer blocks, logic and UI** - rejected; see Design Rationale.
- **One final integration phase outside the Domain block** - it would need a second Stage block; the integration domain gives the same work the same rows.
- **`*/ContractsDesign.md` as input for dependent domains** - the format isolates iterations.
- **Creator-gated `HITL TRUE` rows inside the domain, waived per run** - the user would see drafts, and every rework would stop again.
