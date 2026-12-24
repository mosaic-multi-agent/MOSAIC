---
version: "1.0"
name: "Greenfield Big TDD Workflow"
description: "Building a new application from scratch, test-first, when it is too big for one planner and one contracts designer - split into domains that are each designed, planned and built on their own, then proven to work together."
hint: "New application split into domains, each planned, designed and built on its own"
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
