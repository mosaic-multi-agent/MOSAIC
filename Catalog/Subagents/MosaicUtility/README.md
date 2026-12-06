# MosaicUtility

Agents that author and review MOSAIC's own catalog.

## Purpose

MosaicUtility agents author and review MOSAIC's own catalog - workflows and subagents. They work against a MOSAIC repository named in the run's requirements, not against a project codebase. They are used by the `workflow-authoring` workflow (`Catalog/Workflows/MosaicUtility/workflow-authoring.md`).

## Agents

| ID | Agent | Version | Description |
|----|-------|---------|-------------|
| 70 | [workflow-requirements](./workflow-requirements.md) | 1.1.0 | Turns a user's goal for a new or changed MOSAIC workflow into requirements a designer can work from without guessing, by challenging the user in dialogue and checking overlap against the catalog registries |
| 71 | [workflow-requirements-review](./workflow-requirements-review.md) | 1.3.0 | Reviews requirements for a new or changed MOSAIC workflow for open user decisions, contradictions, overlap claims that fail against the catalog registries, needs the workflow format cannot express, and project detail posing as workflow shape, before design starts |
| 72 | [workflow-designer](./workflow-designer.md) | 1.3.0 | Designs a new or changed MOSAIC workflow from approved requirements - writes the format-compliant workflow file and its index entry, and a design artifact with the design decisions, one spec per agent to create or modify, the agent-work block schedule, and the spec amendments it decides while those agents are built |
| 73 | [workflow-review](./workflow-review.md) | 1.3.0 | Reviews a MOSAIC workflow design - the workflow file and the design artifact with its agent specs - against the requirements, the workflow format and MOSAIC's design principles |
| 74 | [subagent-author](./subagent-author.md) | 1.3.0 | Creates or modifies one MOSAIC subagent file and its registry row from an approved subagent spec, raising every question and scope proposal to the spec's designer instead of guessing |
| 75 | [subagent-review](./subagent-review.md) | 1.3.0 | Reviews one created or modified MOSAIC subagent file against its approved spec, the agent template architecture and the communication protocol, and for a modification checks the change against every other workflow that uses the subagent |
| 76 | [workflow-verification](./workflow-verification.md) | 1.3.0 | Verifies that a finished MOSAIC workflow and the subagents written for it fit together as a whole - routing, artifact shapes, status codes, injection pairs, spec amendments, registries and requirements - and reports every mismatch |

## What MosaicUtility Agents Do

- Turn a user's goal for a workflow into design-ready requirements, and review them
- Design workflows and the specs for the subagents they need, and review those designs
- Create or modify subagent files and their registry rows from approved specs, and review them
- Verify that a finished workflow and its subagents fit together and match the catalog registries

## What MosaicUtility Agents Do NOT Do

- Work on a project codebase (that's the other categories)
- Deploy the catalog into a project or run workflows
- Change MOSAIC's design documents, workflow format or communication protocol
