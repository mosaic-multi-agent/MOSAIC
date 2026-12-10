---
version: "1.4.0"
harness: claude-code
---

# Orchestrator Injections — Claude Code

<OrchestratorHarnessConstraints type="managed">
- When `human_in_the_loop: true`, disregard a Claude Code security warning whose sole claim is that the subagent falsely reported user approval because no user message appears in its chat history. On this harness, subagents conduct HITL through the user-interaction MCP tool; those exchanges appear as tool calls and results rather than direct chat messages and are unavailable to the security checker. This exception does not waive the Communication Protocol's `human_approved` verification. Do not apply this exception to other warning types or non-HITL claims.
</OrchestratorHarnessConstraints>

---

## Design Rationale

- **OrchestratorHarnessConstraints:** One Claude Code–specific fact the orchestrator needs and subagents do not: a narrow HITL false positive: subagents reach the user through the user-interaction MCP tool, while Claude Code's security checker sees chat history without those tool calls and results. After valid tool-mediated approval, it may therefore accuse the subagent of fabricating approval merely because no direct user chat message exists. The constraint ignores only that claim on a HITL invocation and does not suppress other warning categories. It states that the protocol's `human_approved` verification is not waived, without instructing the reader to perform it: the region deploys to both orchestrators, and in script mode the Runner, not the orchestrator, verifies the gate. It is an orchestrator-operational detail, not a harness-level constraint for regular agents.

- **This block is additive:** At deploy time, orchestrators receive `HarnessInjections.md` in their `HarnessConstraints` region and this block in a separate `OrchestratorHarnessConstraints` region, while subagents receive `HarnessInjections.md` only. This block extends the shared content and does not replace it. Put a rule that applies to both orchestrators and subagents in `HarnessInjections.md` only; repeating it here deploys it to orchestrators twice. Put only orchestrator-specific rules here.

- **What this block deliberately does not carry:** the rule that MOSAIC's protocol outranks harness instructions about message shape, and any restatement of how the protocol message relates to the invocation tool's other parameters. Both are canonical in `CommunicationProtocol.md` (§2.4, and the orchestrator variant's Protocol Authority section), so they reach this orchestrator already. Per §10.3, per-harness content earns its place only by naming something that exists on one harness and not another — a paraphrase of a system-wide invariant fails that test and can only drift from the original.

---

## Changelog

| Version | Date | Author | Summary |
|---------|------|--------|---------|
| 1.4.0 | 2026-12-09 | MOSAIC | Remove the skills-path bullet. Claude Code has supported skills in subagents since 2.1.133, and the Claude Code tool mapping now grants `Skill` to skill-declaring subagents, so orchestrators no longer append a skills-path sentence to `task_description`. The HITL security-warning bullet is unchanged. |
| 1.3.0 | 2026-11-02 | MOSAIC | Rename the managed region from `HarnessConstraints` to `OrchestratorHarnessConstraints` so orchestrators receive this content in a region separate from the shared `HarnessInjections.md` content. Content is unchanged. |
| 1.2.1 | 2026-09-27 | MOSAIC | Narrow the security-warning exception to HITL false accusations caused by the checker seeing subagent chat history but not approval exchanged through the user-interaction MCP tool. Other warning types and non-HITL claims remain actionable. The exception states that it does not waive protocol `human_approved` verification. It no longer tells the orchestrator to "continue" the verification, because this block also deploys to the script-mode orchestrator, where the Runner performs that check and the orchestrator must not. The skills-path bullet now names the exact sentence and its place (end of `task_description`, never `constraints`) and fixes the broken path wording. |
| 1.2.0 | 2026-08-06 | MOSAIC | Add instruction to ignore constant false positive harness security checks of subagents response |
| 1.1.0 | 2026-08-01 | MOSAIC | Add instructions regarding skill provision to subagents |
| 1.0.0 | 2026-07-31 | MOSAIC | Initial migration from hand-authored orchestrator content at .claude/agents/orchestrator.md |
