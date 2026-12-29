<Workflow type="core" name="linear" version="1.0">
## HITL Linear Workflow With Several Artifacts

A two-agent linear workflow whose first agent has two inputs and three outputs
and requires HITL review. Used by the review-only re-dispatch tests.

| Phase | Subagent | HITL | On Success | On Findings | Input | Output |
|-------|----------|:----:|------------|-------------|-------|--------|
| PLANNING | agent-a | TRUE | agent-b | - | requirements.md, context.md | plan.md, notes.md, extra.md |
| PLANNING | agent-b | TRUE | COMPLETE | - | plan.md | result.md |
</Workflow>
