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
| 19 | [audit-to-pull-request](./audit-to-pull-request.md) | 5.8.0 | Transforms a single audit artifact into condensed PR-ready comments — one point per comment in a plain-English Context/Problem/Suggestion layout — filters to PR scope with context zone intelligence, deduplicates against existing PR comments, holds back findings a review of the audit rejected as false positives, writes to partial response queue |
| 34 | [audit-response-merger](./audit-response-merger.md) | 4.2.0 | Merges partial PR response queues and transform reports from parallel audit-to-pull-request instances into consolidated artifacts — whole-entry, same-file cross-audit deduplication, per-source entry count check, queue ordered PR-level entries first and then by file and line range, source attribution, merge summary |
| 68 | [pr-response-dedup](./pr-response-dedup.md) | 3.1.0 | Reads the consolidated PR response queue as a whole, file by file and the PR-level entries as one group, and removes redundant whole entries before posting — drops entries that state the same point as a kept entry in the same file (or, for PR-level entries, among the PR-level entries) and entries already covered by open PR threads, never because of an entry in another file, and instead flags for the reviewer cross-file pairs where one entry names another file as having the same issue — rewrites the queue in place with identical schema, writes a dedup log of every decision, and applies the reviewing user's requests to remove or restore whole entries |
| 18 | [pull-request-comment-interface](./pull-request-comment-interface.md) | 2.5.0 | Bridges PR comments with orchestration - retrieves human comments for subagents, records fixed PR refs on request, posts subagent output as PR comments |
| 51 | [fix-to-pr-response](./fix-to-pr-response.md) | 1.2.0 | Maps a single stage's completed changes back to original PR comment threads as structured reply entries in a per-stage partial response queue artifact, and reports threads the stage plan named whose work was not done |
| 52 | [response-merger](./response-merger.md) | 1.2.0 | Consolidates per-stage partial response queues into a single merged response queue with thread-ID-based deduplication, ready for posting |
| 48 | [test-case-export](./test-case-export.md) | 1.1.0 | Transforms approved abstract test cases into the target test management system's import format and writes them there, reporting anything the target format could not express |
| 50 | [approval-presenter](./approval-presenter.md) | 1.1.0 | Presents a converged, agent-reviewed artifact to the user for approval, records their verdict, and stamps the approval onto the artifact |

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
