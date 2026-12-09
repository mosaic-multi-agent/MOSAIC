# Interface

Agents that bridge the multi-agent orchestration system with external systems and human communication channels.

## Purpose

Interface agents handle **bidirectional data exchange** between:
- The orchestration system (structured, machine-readable formats)
- External systems (PR comments, issue trackers, chat platforms, etc.)

They are **translators and connectors**, not decision-makers or actors.

## Agents

| ID | Agent | Version | Description |
|----|-------|---------|-------------|
| 19 | [audit-to-pull-request](./audit-to-pull-request.md) | 6.3.0 | Turns one audit artifact's findings into one-point, plain-English PR comments on the code the PR changes, holds back out-of-scope, review-rejected and user-excluded findings, and records what it held back in a transform report |
| 34 | [audit-response-merger](./audit-response-merger.md) | 5.1.2 | Consolidates the partial PR response queues and partial transform reports of parallel audit-transform instances into one sorted response queue and one transform report, using scripts |
| 68 | [pr-response-dedup](./pr-response-dedup.md) | 4.3.0 | Removes redundant comments from the consolidated PR response queue (the same point in the same file, or already raised in an open PR thread), logs every removal so it can be restored, and applies the reviewer's remove and restore requests |
| 18 | [pull-request-comment-interface](./pull-request-comment-interface.md) | 3.3.0 | Moves PR comment data between the PR platform and the run without changing it - retrieves threads, records the PR's pinned refs on request, and posts a queue of agent-written comments with AI attribution, each confirmed attached to its code |
| 51 | [fix-to-pr-response](./fix-to-pr-response.md) | 1.2.0 | Maps a single stage's completed changes back to original PR comment threads as structured reply entries in a per-stage partial response queue artifact, and reports threads the stage plan named whose work was not done |
| 52 | [response-merger](./response-merger.md) | 1.2.0 | Consolidates per-stage partial response queues into a single merged response queue with thread-ID-based deduplication, ready for posting |
| 69 | [pr-thread-closure](./pr-thread-closure.md) | 1.0.0 | Accounts for every open PR comment thread once the per-stage replies exist - writes replies for threads a recorded decision declined, reports threads that nothing fixed and nothing declined, and has the user decide every thread that would stay open |
| 48 | [test-case-export](./test-case-export.md) | 1.1.0 | Transforms approved abstract test cases into the target test management system's import format and writes them there, reporting anything the target format could not express |
| 50 | [approval-presenter](./approval-presenter.md) | 1.4.0 | Presents converged, agent-reviewed work to the user for approval, records their verdict faithfully, and stamps the approval onto exactly the artifacts they approved, in the state they approved them |

## Characteristics

All Interface agents share these traits:
- **Bidirectional:** Can both retrieve (external → system) and post (system → external)
- **Context-preserving:** Maintain links to source locations (file, line, thread)
- **Format-translating:** Convert between human-readable and machine-readable formats
- **Non-interpretive:** Pass data faithfully, don't make decisions about meaning

## Typical Workflow Integration

Interface agents typically run:
- **At workflow start:** Retrieve external input (e.g., PR comments as task requirements)
- **At workflow end:** Post results back to external system
- **Mid-workflow:** When human input is needed or intermediate results should be shared

## Future Agents

Potential additions to this function:
- IssueInterface - Bridge with issue tracking systems (GitHub Issues, Jira, etc.)
- SlackInterface - Bridge with Slack/Teams for notifications and input
- EmailInterface - Bridge with email for async communication
