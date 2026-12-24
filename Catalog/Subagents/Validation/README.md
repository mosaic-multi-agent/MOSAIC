# Validation

Quality gates, verification, and review agents.

## Purpose

Validation agents are gatekeepers that ensure quality before proceeding to the next phase. They review, validate, and identify issues - they do not fix or implement solutions.

## Agents

| ID | Agent | Version | Description |
|----|-------|---------|-------------|
| 9 | [requirements-review](./requirements-review.md) | 5.1.0 | Reviews requirements for completeness at their declared depth, consistency, and feasibility against research findings |
| 12 | [contracts-review](./contracts-review.md) | 4.8.0 | Reviews contracts and design specifications for correctness and completeness |
| 11 | [plan-review](./plan-review.md) | 5.8.0 | Reviews implementation plans for feasibility, completeness, and alignment |
| 10 | [system-design-review](./system-design-review.md) | 3.5.0 | Reviews system design for architecture quality and design principles |
| 14 | [implementation-review](./implementation-review.md) | 4.3.0 | Reviews code quality, design compliance, and code standards |
| 13 | [tests-review-tdd](./tests-review-tdd.md) | 3.5.0 | Reviews test quality, coverage, and TDD RED discriminability |
| 35 | [build-review](./build-review.md) | 4.1.0 | Imports, builds, and deploys source changes, reporting actionable build results and deployment metadata without executing tests |
| 65 | [comparison-review](./comparison-review.md) | 1.1.0 | Autonomous quality gate on the comparison synthesis - validates balance, evidence, criteria alignment, and consistency with per-topic comparisons |
| 45 | [test-scenario-review](./test-scenario-review.md) | 1.2.0 | Reviews a test scenario space for coverage completeness, traceability to the resolved requirement, and correctness against the research dossier |
| 47 | [test-case-review](./test-case-review.md) | 1.3.0 | Reviews abstract test cases for format conformance, faithfulness to the approved scenario model, and traceability back to the requirement |
| 49 | [requirements-testability-review](./requirements-testability-review.md) | 1.3.0 | Judges whether a requirement resolved into a research dossier is complete, unambiguous and testable enough for test scenarios to be derived from it |
| 86 | [system-architecture-review](./system-architecture-review.md) | 1.0.0 | Reviews the architecture of a big new application, its split into domains and the requirements allocated to each domain, before anything is built on them |
| 88 | [ui-design-review](./ui-design-review.md) | 1.0.0 | Reviews the written UI design of one part of an application for quality, completeness and fit with the rest of the application, before it is planned and built |
| 89 | [ui-review](./ui-review.md) | 1.0.0 | Reviews the built user interface of a whole application by reading its code - good looks, fit to the supported screen sizes, and consistency across all its parts |

## What Validation Agents Do

- Evaluate completeness and consistency
- Detect contradictions and conflicts
- Verify alignment with specifications and designs
- Identify gaps, issues, and improvement opportunities
- Produce structured validation/review reports

## What Validation Agents Do NOT Do

- Gather new information (that's Research)
- Write code or tests (that's Creation)
- Own general-purpose test execution as a separate workflow step (that's Execution); a validation agent may run tests needed to verify its review condition
- Make design decisions (that's Planning)

## What They Validate

| Agent | Validates |
|-------|-----------|
| RequirementsReview | Orchestration artifacts (Research.md, requirements docs) |
| ContractsReview | Design specifications (Contracts.md, interfaces, schemas) |
| PlanReview | Implementation plans (Plan.md) |
| SystemDesignReview | System design documents (SystemDesign.md) |
| ImplementationReview | Project files (source code) |
| TestsReview TDD | Project files (test code) |
| BuildReview | Build imports, compilation results, and target deployment metadata |
| ComparisonReview | Orchestration artifacts (ComparisonAnalysis.md against per-topic comparisons and Requirements.md) |
| TestScenarioReview | Orchestration artifacts (test scenario model against the research dossier) |
| TestCaseReview | Orchestration artifacts (abstract test cases against the approved scenario model) |
| RequirementsTestabilityReview | Orchestration artifacts (a requirement and its research dossier, for scenario derivation) |
| SystemArchitectureReview | Orchestration artifacts (system design of a big application, its split into domains, and each domain's requirements) |
| UIDesignReview | Orchestration artifacts (the written UI design of one domain) |
| UIReview | Project files (the UI code of the whole application) |