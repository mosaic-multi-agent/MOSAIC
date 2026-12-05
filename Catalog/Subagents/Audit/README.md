# Audit

Code quality analysis agents for existing codebases.

## Purpose

Audit agents perform deep, evidence-based analysis of existing code — evaluating quality, structure, and correctness across architecture, contracts, implementation, and tests. They produce verbose findings with location, evidence, and recommendations. They do not fix or remediate issues.

## Agents

| ID | Agent | Version | Description |
|----|-------|---------|-------------|
| 20 | [architecture-audit](./architecture-audit.md) | 4.3.0 | Audits existing system architecture for quality issues — layers, dependencies, component boundaries, and pattern adherence; revises its audit after a review |
| 21 | [contracts-audit](./contracts-audit.md) | 4.3.0 | Audits existing interfaces, contracts, and data structures for quality issues with verbose findings; revises its audit after a review |
| 22 | [implementation-audit](./implementation-audit.md) | 4.8.0 | Audits existing code quality — readability, correctness, security, and maintainability with verbose findings |
| 23 | [tests-audit](./tests-audit.md) | 4.8.0 | Audits existing test quality — coverage, clarity, determinism, and edge case handling with verbose findings |
| 32 | [audit-review](./audit-review.md) | 3.10.1 | Reviews audit findings for quality — evidence accuracy, false positives, severity ratings, and actionable recommendations — with a verdict for each finding |

## Audit vs Validation Distinction

| Aspect | Audit | Validation |
|--------|-------|-----------|
| **Subject** | Existing code in the codebase | Artifacts and proposals produced in current workflow |
| **Focus** | Accumulated quality issues and technical debt | Correctness and completeness of new work |
| **Output** | Verbose findings with evidence | Pass/fail with gaps identified |
| **When used** | Codebase quality analysis workflows | After each creation step in TDD workflows |
| **Example** | "UserService has 12 responsibilities — god class violation" | "Plan stage 2 is missing test tasks for the new parser" |

## What Audit Agents Do

- Read actual codebase files to assess existing quality
- Produce verbose, evidence-based findings (location, evidence, explanation, recommendation, impact)
- Evaluate quality across their domain (architecture, contracts, implementation, or tests)
- Support iterative multi-invocation audits — an invocation that stops part-way leaves its progress recorded, and the next continues from it
- Run in staged mode (one stage's file list, tracked in the stage's audit progress) or, for the architecture and contracts audits, also in full mode (scope derived from the requirements and research, no stage plan)

## What Audit Agents Do NOT Do

- Fix or remediate identified issues — output is analysis only
- Validate proposals against requirements (that's Validation)
- Plan implementation work (that's Planning)
- Write or modify code (that's Creation)

## Audit Workflow

Audit agents are typically orchestrated by:
1. **PlannerAudit** — splits changed/relevant files into typed stages (Implementation, Tests, Architecture, or Contracts)
2. **ImplementationAudit / TestsAudit / etc.** — each processes one stage of the audit plan
3. **AuditReview** (optional) — reviews an audit artifact and writes a verdict for each finding to a separate review artifact

In staged mode, each audit agent invocation handles exactly one stage — enabling parallel execution across stages. Where a workflow loops on the review, ArchitectureAudit and ContractsAudit revise their own audit artifact from its verdicts — removing, changing, or defending findings, never adding new ones — and the revised artifact is reviewed again.

## Maintaining the Auditors

The four auditors carry one word-identical `### Audit Artifact Contract` subsection: the audit artifact parts other agents read, and the rules every audit follows (specification paths, binding user guidance, no claims about changes, continuing a stopped audit). Edit it in all four together. ArchitectureAudit and ContractsAudit also share their `### Revising After a Review` subsection word for word. Differences between auditors, such as which `**Spec basis:**` levels each uses, belong outside these subsections.
