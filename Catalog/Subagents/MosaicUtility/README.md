# MosaicUtility

Agents that author, review and audit MOSAIC catalogs - MOSAIC's own or a project's.

## Purpose

MosaicUtility agents author, review and audit MOSAIC catalogs - workflows and subagents - not a project codebase. They read the standard from a MOSAIC repository and work on the target catalog a run names, MOSAIC's own by default: the `workflow-build` workflow (`Catalog/Workflows/MosaicUtility/workflow-build.md`) writes into it, and the `workflow-audit` workflow (`Catalog/Workflows/MosaicUtility/workflow-audit.md`) audits a workflow and its subagents in it.

## Agents

| ID | Agent | Version | Description |
|----|-------|---------|-------------|
| 70 | [workflow-requirements](./workflow-requirements.md) | 2.1.0 | Turns a user's goal for a new or changed MOSAIC workflow into requirements stating the outcome, background, constraints, gates and the decisions only the user can take, settled with the user in dialogue, leaving design-level choices to the design step unless the user pins them, and checking overlap against the catalog registries |
| 71 | [workflow-requirements-review](./workflow-requirements-review.md) | 2.0.0 | Reviews requirements for a new or changed MOSAIC workflow for open user decisions, contradictions, seed items left neither decided nor marked non-binding, overlap claims that fail against the target catalog's or MOSAIC's registries, needs the workflow format cannot express, and project detail posing as workflow shape, before design starts |
| 72 | [workflow-designer](./workflow-designer.md) | 2.0.0 | Designs a new or changed MOSAIC workflow from approved requirements, in dialogue with the user - writes the format-compliant workflow file and its index entry into the target catalog, a design artifact with the decisions, shared contracts, agent-work block schedule and amendment log, one spec per iteration, and a record of the answers it gives authoring agents while those agents are built |
| 73 | [workflow-review](./workflow-review.md) | 1.5.0 | Reviews a MOSAIC workflow design - the workflow file, the design artifact and every agent spec file - against the requirements, the workflow format and MOSAIC's design principles |
| 74 | [subagent-author](./subagent-author.md) | 2.0.0 | Creates or modifies one MOSAIC subagent file and its registry row in the target catalog from an approved subagent spec, raising every question, change to the spec and change needed elsewhere to the spec's designer instead of guessing |
| 75 | [subagent-review](./subagent-review.md) | 1.4.0 | Reviews one created or modified MOSAIC subagent file against its approved spec, the agent template architecture and the communication protocol, and for a modification checks the change against every other workflow that uses the subagent |
| 76 | [workflow-verification](./workflow-verification.md) | 2.0.0 | Verifies that a finished MOSAIC workflow and the subagents written for it fit together as a whole - routing, artifact shapes, status codes, reviewer naming and approval gates, injection pairs, spec amendments and design answers, registries and requirements - and reports every mismatch at a stated severity |
| 77 | [workflow-audit-scope](./workflow-audit-scope.md) | 2.0.0 | Establishes in dialogue with the user what one audit of a MOSAIC workflow covers - MOSAIC root, target catalog, target workflow and every subagent it routes to, past-run material, focus and why the audit runs now - and has the user confirm it before any audit work starts |
| 78 | [workflow-audit-planner](./workflow-audit-planner.md) | 2.0.0 | Divides a confirmed audit scope of one MOSAIC workflow into audit units - one for the workflow file, one per subagent or small group sharing a contract - written as a block schedule with a plan per unit carrying that unit's scope and a coverage record of what each unit carries, adds re-audit units for the user's objections at the final review, and revises the units under review from the plan review's findings |
| 79 | [workflow-file-audit](./workflow-file-audit.md) | 1.2.0 | Audits one existing workflow file in a target MOSAIC catalog, and the workflow as a whole, against MOSAIC's standard, the workflow's own stated goal and rationale, and any past-run evidence supplied, and records every problem as a located, evidenced, severity-rated finding |
| 80 | [subagent-file-audit](./subagent-file-audit.md) | 1.2.0 | Audits one existing MOSAIC subagent file, or a small group sharing a contract, in the conformance mode its catalog has, against MOSAIC's agent standard, the workflow rows that route to it, its own stated goal and any past-run evidence supplied, and records every problem as a located, evidenced, severity-rated finding |
| 81 | [workflow-audit-review](./workflow-audit-review.md) | 1.1.0 | Reviews one audit of a workflow file or of subagent files in the target catalog - its findings and its suspected problems in the standard - for evidence accuracy, false positives, severity calibration and classification, with one verdict per item the auditor can act on |
| 82 | [workflow-audit-merger](./workflow-audit-merger.md) | 1.1.0 | Consolidates the reviewed audits of every audit unit of one MOSAIC workflow into one audit report for the user's approval - findings and suspected problems in the standard kept apart, cross-unit duplicates merged, re-audit results applied, every unit item accounted for by ID, and what each unit carried and rested on shown |
| 83 | [workflow-audit-seed-writer](./workflow-audit-seed-writer.md) | 1.2.0 | Turns the findings of a human-approved audit report on one MOSAIC workflow into self-contained requirements, in the header form a later fix run's requirements step reads, from which that step can work without rewriting by hand |
| 84 | [workflow-audit-plan-review](./workflow-audit-plan-review.md) | 1.0.0 | Reviews the audit plans of one audit of a MOSAIC workflow before any unit is audited - the units, what each unit plan carries from the confirmed scope, the plan coverage table, and on a re-audit the mapping of the user's objections to units and findings - with each finding located by unit, row or section and stating what would resolve it |

## What MosaicUtility Agents Do

- Turn a user's goal for a workflow into design-ready requirements, and review them
- Design workflows and the specs for the subagents they need, and review those designs
- Create or modify subagent files and their registry rows from approved specs, and review them
- Verify that a finished workflow and its subagents fit together and match the catalog registries
- Audit an existing workflow and its subagents, and turn the approved findings into requirements for a fix run

## What MosaicUtility Agents Do NOT Do

- Work on a project codebase (that's the other categories)
- Deploy the catalog into a project or run workflows
- Change MOSAIC's design documents, workflow format or communication protocol
