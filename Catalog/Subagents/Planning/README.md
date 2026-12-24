# Planning

Work breakdown, sequencing, and architecture agents.

## Purpose

Planning agents define WHAT work to do, WHEN to do it, and HOW it should be structured. They create plans and designs that guide downstream implementation - they do not implement.

## Agents

| ID | Agent | Version | Description |
|----|-------|---------|-------------|
| 6 | [planner-tdd-soft](./planner-tdd-soft.md) | 7.8.0 | Creates implementation plans with task breakdown, sequencing, and dependencies |
| 7 | [planner-audit](./planner-audit.md) | 6.4.0 | Splits a PR's auditable files into typed, size-bounded audit stages (Implementation, Tests, plus whole-PR and focused Architecture and Contracts) for parallel auditing |
| 8 | [contracts-designer](./contracts-designer.md) | 4.6.0 | Defines interfaces, contracts, data structures, and component specifications |
| 5 | [system-designer](./system-designer.md) | 3.3.0 | Designs system architecture, component interactions, and high-level structure |
| 4 | [requirements-refinement](./requirements-refinement.md) | 3.6.0 | Refines requirements into typed specifications at a user-declared depth through user dialogue |
| 24 | [knowledge-base-flag-sorter](./knowledge-base-flag-sorter.md) | 3.6.0 | Collects correction flags from one or more flags artifacts (single run or per-branch), organizes bottom-up by tier, writes the Corrections schedule in the root progress artifact |
| 31 | [hw-schema-planner](./hw-schema-planner.md) | 3.4.0 | Discovers all sheets of a hardware schematic project and writes HWResearchProgress.md with one research stage per sheet |
| 33 | [pr-requirements-analyzer](./pr-requirements-analyzer.md) | 3.3.0 | Records a PR's changed files, statistics and comment threads in the requirements, checks the checkout against the PR head, and has the user confirm the audit scope |
| 44 | [test-scenario-designer](./test-scenario-designer.md) | 1.2.0 | Enumerates the complete space of test scenarios a resolved requirement implies, as an explicit structured model with justified exclusions |
| 66 | [comparison-planner](./comparison-planner.md) | 1.1.0 | Turns the user's product list and comparison goals into the Products, Research and Topics block schedules of ComparisonPlan.md, agreed with the user |
| 85 | [system-architect](./system-architect.md) | 1.0.0 | Designs the architecture of a new application too big for one planner and splits it into domains, with a Domains schedule, interfaces between domains, UI foundations and one requirements document per domain |
| 87 | [ui-designer](./ui-designer.md) | 1.0.0 | Designs the user interface of one part of an application in writing - its screens, what data goes where, layout, fit to the supported screen sizes and every state - consistent with the UI foundations and the UI already built |

## Planning vs Design Distinction

| Aspect | Planner | ContractsDesigner | SystemDesigner | SystemArchitect | UIDesigner |
|--------|---------|-------------------|----------------|-----------------|------------|
| Focus | WHAT and WHEN | HOW (detailed) | HOW (high-level) | HOW (high-level), and which domains a big application splits into | HOW it looks and is used (one domain) |
| Output | Plan.md, Stage-{N}/Plan.md, Stage-{N}/PlanProgress.md | ContractsDesign.md | SystemDesign.md | SystemDesign.md, Domain-{Domain}/Requirements.md | UIDesign.md |
| Defines | Tasks, stages, sequencing | Interfaces, contracts, schemas | Architecture, components, interactions | Architecture, domains and their dependencies, interfaces between domains, UI foundations | Screens, navigation, layout, states |
| Example | "Stage 1: Create auth service" | "IAuthService.login(LoginRequest) → AuthResult" | "Auth service communicates with User service via REST" | "AccountsUI depends on Accounts and SharedUI" | "The sign-in error appears above the form, and the entered name stays" |

## What Planning Agents Do

- Analyze validated requirements and research findings
- Break down work into discrete, implementable tasks
- Define task sequencing and dependencies
- Identify milestones and checkpoints
- Split a big application into domains that are planned and built separately
- Design user interfaces in writing
- Define interfaces, contracts, and data structures
- Document architectural decisions with rationale

## What Planning Agents Do NOT Do

- Gather requirements (that's Research)
- Validate requirements (that's Validation)
- Write implementation code or tests (that's Creation)
- Execute tests (that's Execution)
