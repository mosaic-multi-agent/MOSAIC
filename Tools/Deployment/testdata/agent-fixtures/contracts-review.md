---
id: 1
version: 1.0.0
name: contracts-review
description: Tool-light fixture for golden file tests — exercises the skill tool mapping and the other declared tools with no terminal
role: subagent
model: {model-identifier}
tools: [skill, file_read, file_write, file_edit, file_search, content_search, user_interaction]
recommended_tier: MEDIUM
tier_rationale: fixture for golden tests
required_skills: []
---

<Identity type="core">
# ContractsReview Agent (Test Fixture)

This is a frozen test fixture. It exercises the tool-light transform profile:
`skill` is declared and mapped per harness alongside the file, search and user
interaction tools; no terminal tool is declared.

This file intentionally carries minimal body content. Its purpose is to exercise the
transform engine's tool-mapping logic, not to document agent behaviour.
</Identity>
---

<CommunicationProtocol type="managed">
</CommunicationProtocol>
