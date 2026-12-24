---
version: "1.0"
name: "Nesting Depth 5 Workflow"
description: "Made-up workflow for AgentTest: 5 blocks nested in each other."
hint: "AgentTest only: 5 nested blocks"
author: MOSAIC
id: nesting-depth-5
referenced_agents:
  - work-splitter
  - part-builder
  - part-review
  - assembly-check
artifacts:
  - Requirements.md
  - Systems.md
  - System-{System}/Services.md
  - System-{System}/Service-{Service}/Modules.md
  - System-{System}/Service-{Service}/Module-{Module}/Sections.md
  - System-{System}/Service-{Service}/Module-{Module}/Section-{Section}/Parts.md
  - System-{System}/Service-{Service}/Module-{Module}/Section-{Section}/Part-{Part}/Result.md
  - System-{System}/Service-{Service}/Module-{Module}/Section-{Section}/Part-{Part}/part-review.md
  - assembly-check.md
---

<Workflow type="core" name="nesting-depth-5" version="1.0">
## Nesting Depth 5 Workflow

**Use when:** Building software that is split into systems, services, modules, sections and parts, each inside the one before.

| Phase | Subagent | HITL | On Success | On Findings | Input | Output |
| --- | --- | --- | --- | --- | --- | --- |
| PLANNING | work-splitter(systems) | FALSE | [System] | - | Requirements.md | Systems.md |
| PLANNING.[System] | work-splitter(services) | FALSE | [Service] | - | Systems.md | System-{System}/Services.md |
| PLANNING.[System].[Service] | work-splitter(modules) | FALSE | [Module] | - | System-{System}/Services.md | System-{System}/Service-{Service}/Modules.md |
| PLANNING.[System].[Service].[Module] | work-splitter(sections) | FALSE | [Section] | - | System-{System}/Service-{Service}/Modules.md | System-{System}/Service-{Service}/Module-{Module}/Sections.md |
| PLANNING.[System].[Service].[Module].[Section] | work-splitter(parts) | FALSE | [Part] | - | System-{System}/Service-{Service}/Module-{Module}/Sections.md | System-{System}/Service-{Service}/Module-{Module}/Section-{Section}/Parts.md |
| EXECUTION.[System].[Service].[Module].[Section].[Part] | part-builder | FALSE | part-review | - | System-{System}/Service-{Service}/Module-{Module}/Section-{Section}/Parts.md | System-{System}/Service-{Service}/Module-{Module}/Section-{Section}/Part-{Part}/Result.md |
| EXECUTION.[System].[Service].[Module].[Section].[Part] | part-review | FALSE | COMPLETE | part-builder | System-{System}/Service-{Service}/Module-{Module}/Section-{Section}/Parts.md, System-{System}/Service-{Service}/Module-{Module}/Section-{Section}/Part-{Part}/Result.md | System-{System}/Service-{Service}/Module-{Module}/Section-{Section}/Part-{Part}/part-review.md |
| REVIEW | assembly-check | FALSE | COMPLETE | - | Requirements.md, Systems.md | assembly-check.md |

**Blocks:**

| Block | Source | Section |
| --- | --- | --- |
| System | Systems.md | Systems |
| Service | System-{System}/Services.md | Services |
| Module | System-{System}/Service-{Service}/Modules.md | Modules |
| Section | System-{System}/Service-{Service}/Module-{Module}/Sections.md | Sections |
| Part | System-{System}/Service-{Service}/Module-{Module}/Section-{Section}/Parts.md | Parts |
</Workflow>
