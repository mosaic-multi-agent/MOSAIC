# MOSAIC Log Format

> **Status:** Draft for review
> **Created:** 2026-07-27
> **Last Updated:** 2026-11-14
> **Scope:** The canonical log event schema, the on-disk artifact layout, run identity, and the merge utility's contract. 

---

## 1. Purpose

This document defines a canonical, harness-agnostic log format for MOSAIC orchestration: run and session lifecycle, every subagent invocation, every conversation turn (orchestrator and subagent, user and assistant), subagent-internal tool calls, notifications, and context compaction — together with the on-disk layout that carries them and a merge utility that flattens a run into one chronological stream.

Logging is an optional, parallel observer of orchestration: it observes from the outside and is never a step within orchestration itself. Nothing in the core runtime or the script runner may depend on logs existing. Consumers — a future cost analyzer and test-evaluation tooling — must tolerate partial or absent logs, including entire event types being absent for a given harness.

This document is the complete, self-contained specification for this log format. It is the binding reference any per-harness hook adapter implements against.

## 2. Design Principles

- **Runtime safety outranks consumer convenience.** Where the two conflict, favor the orchestration runtime (critical, core) over log consumers (optional, non-core tooling). This principle drives the per-invocation JSONL scoping (§4) and the merge utility's offline enrichment (§7).
- **Self-contained logs.** The canonical event stream carries full conversation content, so a consumer reconstructs an entire run from the JSONL alone, never falling back to a harness transcript. Raw transcript exports remain an independent verification path, not the primary record.
- **Fields degrade, never fabricate.** Every optional field is populated only when the adapter can actually supply it; when it can't, the field is omitted entirely — never null, zero, or a placeholder value. The same applies at the event-type level: an entire event type may be absent for a harness that can't supply it.
- **No cost field.** Token counts are the canonical unit; cost derivation is a downstream consumer's job, not part of this schema.
- **No dedicated error event type.** A failed or aborted invocation is still an `invocation_end` event whose `status_code` reflects the failure when determinable. `run_end`/`session_end` carry an outcome/reason field rather than spawning error-specific event types.
- **Prefer harness-native identifiers over adapter-invented state.** Wherever a harness or its API already hands the adapter a usable identifier (a tool-call id, a message index), the adapter uses it rather than minting and tracking its own. For `run_id`, the authoritative value is the one the script runner authored and embedded in dispatch content — the adapter extracts it rather than inventing its own. What's avoided is *high-frequency* state: a counter that would need a write on every turn or every tool call. That's the line — not "no local state," but "no state whose write frequency scales with conversation activity."
- **Derive, don't track, anything computable from paired timestamps or file order.** `timestamp` is mandatory on every event, and every start/end pair for a correlation key lives in the same file (§3.5). Durations and ordinal indices are therefore always reconstructable by any reader of that file — they are not part of the wire schema at all, and adapters never carry state purely to compute one.

## 3. Canonical Log Event Schema

The machine-readable format is JSONL: one JSON object per event per line, append-only, strictly one-JSON-object-per-line at all times even though individual lines carry full message text and can be large.

**What `Required`/`Optional` mean in every field table below:** `Required` — always present on that event type. `Optional` — present with a real value when the producer can supply or resolve one; when it can't, **the key is absent from the JSON object entirely** — never present with `null`, never a placeholder or zero value (§2, "Fields degrade, never fabricate"). This applies identically whether the producer is a hook adapter writing the raw per-file JSONL or the merge utility computing an injected field (§7) — `Optional` there means "present whenever honestly resolvable," not "rarely present." A merge-injected field that's `Optional` isn't a weaker guarantee than `Required` would be for clean input — it's the only honest option once genuinely unresolvable input (a crashed process, a truncated log, an ambiguous fallback-ID collision) is something the schema has to tolerate rather than paper over.

### 3.1 Event catalog

| Event | Purpose |
|---|---|
| `run_start` | An orchestration run begins. |
| `run_end` | An orchestration run ends (successfully or otherwise). |
| `session_start` | A harness session begins or is resumed. Distinct from a run: a session may span several runs, and a run may resume an existing session. |
| `session_end` | A harness session ends. |
| `invocation_start` | A subagent invocation begins. |
| `invocation_end` | A subagent invocation ends. |
| `turn` | One conversation turn — a user or assistant message — for either the orchestrator or a subagent. |
| `tool_call_start` | The orchestrator or a subagent begins a tool call. |
| `tool_call_end` | A tool call completes (successfully or with an error). |
| `notification` | The harness asked for human input: a permission prompt, an idle notification, or similar. |
| `compaction` | A context-window compaction or equivalent context-management event occurred. |
| `usage_record` | One API call's token usage as an independently attributable, deduplicable unit. |

These twelve event types are the complete set in schema version 1. A human prompt to the orchestrator is modeled as a `turn` event with `role: "user"`, not a distinct event type — a human prompt is simply a conversation turn.

`tool_call` is deliberately two events, not one. A single post-hoc event would assume tool calls are synchronous and non-overlapping, which isn't true — parallel and background tool execution is a real case this schema has to survive (it's the same reason the invocation JSONL is scoped per-invocation rather than shared: concurrent execution is common, not an edge case). Splitting into start/end mirrors `invocation_start`/`invocation_end` and matches how harnesses natively hook this (paired before/after events), rather than forcing the adapter to buffer a call's state until it resolves.

### 3.2 Coverage and degradation

- `invocation_start` and `invocation_end` are **mandatory** for every harness adapter — an adapter that cannot emit these is not a valid adapter.
- All other event types are emitted only where the harness can actually supply them. An entire event type may be absent for a given harness.
- Consumers must tolerate an entire event type being absent from a log, exactly as they tolerate an absent field.
- The schema's field set and event set are defined from MOSAIC's own needs, not limited to the intersection of what every harness happens to support.

### 3.3 Common envelope (all events)

| Field | Type | Required | Notes |
|---|---|---|---|
| `schema_version` | string | Required | See §6. |
| `event` | enum (§3.1) | Required | Discriminator field. |
| `timestamp` | string (ISO 8601) | Required | Time the adapter captured/emitted the event. **Exception:** on a `usage_record` with `source: "otel"` it is the start time of the API call, taken from the span (§4.7); on a `ghcp-cli` `usage_record` read from the session transcript it is the start time of the API call, the transcript event's timestamp minus the call's `duration` in milliseconds (§4.8); on a `claude-code` `usage_record` it is the start time of the API call, the timestamp of the first transcript line of the API message (`message.id`) that has a usable one (UTC, milliseconds, `Z`), with no duration subtracted because the Claude Code transcript carries none, and it is the hook-firing time when no line of the message has a usable timestamp; on an `opencode` `usage_record` it is the start time of the message, `info.time.created` read as epoch milliseconds, and the observation time when that value is absent or unusable. |
| `harness` | enum: `"claude-code"` \| `"opencode"` \| `"opencode-v2"` \| `"vscode-ghcp"` \| `"ghcp-cli"` | Required | Which harness adapter emitted this entry. |
| `session_id` | string | Optional | Harness-native session identifier, normalized to this single field name regardless of the harness's native casing. |
| `run_id` | string | Optional | Identifier of the orchestration run, when determinable. Primary correlation key for the merge utility — see §4. |

`actor` and source provenance are deliberately **not** part of the per-file envelope — see §7.

### 3.4 Per-event field blocks

Event-specific fields are declared as named, typed fields, not an untyped free-form blob — a free-form `data` object would stop the schema being a contract, and a flat all-optional field set would make it impossible to distinguish "not applicable to this event type" from "the harness couldn't supply it."

**`run_start`**

| Field | Type | Required | Notes |
|---|---|---|---|
| `run_id` | string | Required | Overrides the envelope's optional status — a run event must identify its run. |
| `cwd` | string | Optional | Working directory the run started in. |
| `model` | string | Optional | Orchestrator model identifier. |
| `provider` | string | Optional | Provider of `model`. See "Provider" below `invocation_end`. |
| `adapter_version` | string | Optional | Version of the hook bundle that emitted this run's logs. There is no single "MOSAIC version" to report — agents, skills, hooks, and workflows are each versioned independently — so this names the one component that's actually meaningful here: the adapter itself. Sourced at runtime by reading the `version` field out of the hook bundle's own `hook.yaml`, which is deployed alongside the adapter scripts as an ordinary bundle file (no deploy-time content substitution, unlike the mechanism used to stamp agent files with their own version). This keeps the reported value permanently in sync with `hook.yaml` without requiring any change to the deployment tool. |

**`run_end`**

| Field | Type | Required | Notes |
|---|---|---|---|
| `run_id` | string | Required | |
| `outcome` | string | Optional | Terminal outcome/reason (completed, aborted, interrupted, limit reached). Failures are expressed here, never as a distinct error event. |

No `duration_ms` field — see §3.5.

**`session_start`**

| Field | Type | Required | Notes |
|---|---|---|---|
| `session_id` | string | Required | Overrides the envelope's optional status. |
| `resumed` | boolean | Optional | Whether this is a fresh session or a resume of an existing one. |
| `cwd` | string | Optional | |
| `model` | string | Optional | |
| `provider` | string | Optional | Provider of `model`. |

**`session_end`**

| Field | Type | Required | Notes |
|---|---|---|---|
| `session_id` | string | Required | |
| `reason` | string | Optional | Why the session ended. |

No `duration_ms` field — see §3.5.

**`invocation_start`**

| Field | Type | Required | Notes |
|---|---|---|---|
| `agent_instance_id` | string | Required | `{AgentName}#{Number}` form, e.g. `"RequirementsRefinement#2"`, matching the communication protocol's instance-ID convention. In the normal case the adapter doesn't mint or count this at all: the orchestrator already assigns it when dispatching the subagent, per the existing communication protocol, and it's present in the dispatch content (prompt/tool-call arguments) the adapter observes — the adapter's job is to extract it, not generate it. Only if the harness can't determine the full form does the adapter fall back to the same `{prefix}_{timestamp}-{4-char random suffix}` pattern as `run_id` (§4.2) rather than omitting the field — never a locally-tracked sequence counter, which would need a write on every invocation. The random suffix (not just a timestamp) matters here: see the `call_id` fallback note below for why timestamp-only fallbacks aren't safe enough once same-type parallelism is common. The value itself doesn't need to be the correlation mechanism between start and end — that pairing is handled separately (whatever harness-native session/agent identifier the adapter already has), so a lower-effort ID here costs nothing. |
| `agent_type` | string | Optional | Bare agent name (e.g., `"RequirementsRefinement"`). May be unreliable on some harnesses; adapters must not attempt to work around known harness bugs here, and consumers must tolerate incorrect values. |
| `prompt` | string | Optional | Full invocation prompt text sent to the subagent. |
| `spawn_call_id` | string | Optional | Harness-native ID of the tool call that spawned this invocation (`runSubagent`, `task`, `Agent` and similar), in the form the harness's other records use for that call, so a consumer can join on it without adapter state. Adapters strip harness-specific decorations that the other records don't carry; which ones is adapter design. Omitted when the harness doesn't expose it, and in Runner mode, where each process is its own invocation. Used by the OTel ingest (§4.7). |

**Invocation identity rules** (native mode):
- An invocation's `agent_instance_id` must belong to that invocation's own dispatch. Where the harness reports the started agent's type, an instance id is taken only from a dispatch of that type; correlation by arrival order alone is not enough when dispatches are parallel or starts arrive late.
- A dispatch is captured before its agent starts. A harness does not wait for an async hook, so the dispatch capture runs in a synchronous hook. In Claude Code an async `PreToolUse` let `SubagentStart` reach the queue first. That start fell back to a unique id, and the late entry was then consumed by the next start of the same type. On Claude Code this means a synchronous `PreToolUse` registration limited to the dispatch tools, which does only the capture. The catch-all `PreToolUse` registration stays async, because in orchestrator scope it re-reads the transcript on every tool call.
- One harness agent is one invocation. A start event for a harness agent the adapter has already mapped (a resume, or a harness re-firing the start of an agent that already finished) continues that invocation: same `agent_instance_id`, same folder and stream. It neither consumes a pending dispatch nor writes usage records a second time.
- When no instance id can be resolved, the adapter uses the unique fallback described for `agent_instance_id` above. Unresolved invocations never share one folder.

**Claude Code: attribution of parallel agents.** `SubagentStart` does not say which dispatch started the agent. The harness's link does: the file `agent-<id>.meta.json` beside the agent transcript, whose `toolUseId` is the call ID of the dispatch. Claude Code writes it only after the `SubagentStart` hook returns (observed with 2.1.358), so it cannot be read at start. The dispatch capture therefore also keeps every dispatch under its call ID for the whole session. A "placeholder ID" below is the unique fallback id.
- **At start**, when exactly one dispatch of the agent's type is waiting, its ID is used. When several are waiting, the agent is logged under a placeholder ID, and all of them stay waiting. An agent that would get an ID another agent already holds through the same dispatch also gets a placeholder.
- **Later events** of the agent (tool calls, compaction, hand-back, stop) apply the link until it has been applied once. The agent is then moved to the ID of the linked dispatch and gets that dispatch's prompt. Unconfirmed agents that took that ID through the same call are moved to placeholder IDs first.
- **A wrong ID is given up.** An agent holding a `{AgentName}#{Number}` ID from a dispatch other than the linked one moves to a placeholder ID, without that dispatch's prompt, when its own dispatch was never captured or its ID cannot be taken.
- **A move** changes the invocation's folder and `agent_instance_id` while the agent is running, so both are final only once the invocation has finished. The invocation's files are rewritten under the new ID, which is the one case where an event stream is not append-only.
- **Without a readable link**, or when the session is cut off, the ID from the start stays: a placeholder stays a placeholder and a single-dispatch ID stays unchecked. A consumer may then find that the ID does not match the prompt in the transcript (`instance_prompt_mismatch` in `Tools/LogAnalyzer`). The link is a harness internal: if it changes, IDs degrade to placeholders, and nothing is guessed.
- Logs written by earlier versions are not repaired.

**`invocation_end`**

| Field | Type | Required | Notes |
|---|---|---|---|
| `agent_instance_id` | string | Required | Correlation key back to `invocation_start`. |
| `status_code` | enum: `SUCCESS`, `COMPLETED_NEEDS_ACTION`, `PARTIALLY_DONE`, `NEEDS_CLARIFICATION`, `CAPABILITY_EXCEEDED`, `BLOCKED` | Optional | Populated when the adapter can determine the subagent's returned status; absent if the harness gives no access to response content. A failed invocation is reported here, never as a separate error event. |
| `response` | string | Optional | Full final response text from the subagent. On Claude Code 2.1.271+ in auto mode this is the report the subagent delivers through its `SubagentHandback` tool call (`tool_input.message`, verbatim), and the event timestamp is the hand-back's PostToolUse time; the delivery to the caller happens just before that hook fires. Without a hand-back (older CLI, non-auto mode, or Haiku as the main model, which silently falls back from auto to default) the response is `SubagentStop`'s `last_assistant_message` and the timestamp is the stop time. After a hand-back, a later `SubagentStop` carries only post-hand-back commentary and produces no second `invocation_end`. |
| `model` | string | Optional | Model identifier used for the invocation. For a Claude Code hand-back it is read from the agent transcript at hand-back time. |
| `provider` | string | Optional | Provider that served `model`. Rules: see "Provider" below. |
| `token_usage` | object | Optional | Present only if at least one sub-field is available. Sub-fields, each independently optional: `input_tokens`, `output_tokens`, `cache_read_tokens`, `cache_creation_tokens`, `cache_creation_5m_tokens`, `cache_creation_1h_tokens`, `reasoning_tokens` (all numbers). Cache-write tier and reasoning rules: see below. For a Claude Code hand-back it is read from the agent transcript at hand-back time. |

**Cache-write tiers (`token_usage`, all events that carry it).** Providers price cache writes by time-to-live, and one harness can mix TTLs within a single run: Claude Code on a subscription writes 1-hour cache for the main session and 5-minute cache for subagents. `cache_creation_tokens` is always the total of all cache writes. `cache_creation_5m_tokens` and `cache_creation_1h_tokens` give the split and are present only when the harness reports it per API call. When an adapter writes either tier field it writes both, and their sum equals `cache_creation_tokens`. When neither is present, the cache-write tier is unknown; a consumer may apply its own default tier but must not present that result as reported data. Adapters never infer a tier from configuration or defaults (§2, "Fields degrade, never fabricate").

**Reasoning tokens (`token_usage`, all events that carry it).** `output_tokens` is always the full billed output, reasoning (thinking) included. `reasoning_tokens` is the reasoning part of that total, so it is never larger than `output_tokens`. It is present only when the harness reports reasoning as its own count. A harness that reports reasoning separately from output (OpenCode: `tokens.reasoning` alongside `tokens.output`) has both added into `output_tokens`, and the reasoning count is also written to `reasoning_tokens`. On Claude Code, the transcript's `usage.output_tokens_details.thinking_tokens` is already part of `output_tokens` (Anthropic API semantics), so it is copied to `reasoning_tokens` and `output_tokens` is unchanged. A harness that reports no reasoning count omits `reasoning_tokens`. Adapters never estimate it from the thinking text.

**Provider.** `provider` names who served the model call, because the same model can be priced differently by different providers. It is a separate field, never a prefix of `model`. Values are the provider IDs of the [models.dev](https://models.dev) registry, which OpenCode uses as its `providerID`; OpenCode's value is copied verbatim. Other adapters use the registry ID that unambiguously matches the provider, for example `anthropic`, `amazon-bedrock`, `google-vertex-anthropic` or `github-copilot`. The field is written only when the adapter knows the provider from the harness or its documented configuration. An adapter that cannot tell, or finds no unambiguous registry ID for the provider, omits it.

Exactly one `invocation_end` is written per invocation. **Known limitation (Claude Code hand-back):** if the agent transcript has not been flushed at hand-back time, `invocation_end` omits `model` and `token_usage`, and they are never back-filled (no second `invocation_end`). `Tools/LogAnalyzer` reports the missing fields as an issue for that invocation. Tokens used after the hand-back are still counted through `usage_record` events.

No `duration_ms` field — see §3.5.

**`turn`**

| Field | Type | Required | Notes |
|---|---|---|---|
| `role` | enum: `"user"` \| `"assistant"` | Required | Discriminates a human/orchestrator-issued turn from a model-produced turn. Covers both orchestrator and subagent conversations; actor is implicit from file location (§7). |
| `content` | string | Required | Full message text, not truncated. |
| `model` | string | Optional | Model that produced an assistant turn. |
| `provider` | string | Optional | Provider of `model`. |
| `token_usage` | object | Optional | Same sub-field structure as `invocation_end.token_usage`. Enables per-turn token accounting for both orchestrator and subagent conversations. |

No `turn_index` field — see §3.5.

**`tool_call_start`**

| Field | Type | Required | Notes |
|---|---|---|---|
| `call_id` | string | Required | Correlation key to the matching `tool_call_end`. Prefer the harness/API-native call identifier when one exists (e.g. a `tool_use` block's own `id`) over minting one — see the harness-native-identifiers principle in §2. If the harness genuinely exposes no such id, fall back to `{tool_name}_{timestamp}-{4-char random suffix}` — **not** a bare timestamp. A timestamp-only fallback (as originally used for `agent_instance_id`) is *not* safe enough here: the highest-probability failure case for `call_id` isn't two unrelated calls colliding by chance, it's several calls **to the same tool**, dispatched **together** — e.g. an agent issuing five parallel `Read` calls in one turn — which is close to the common case for parallel tool use, not a rare edge case. Same `tool_name` and the same dispatch batch makes a millisecond-level timestamp collision plausible, not just theoretically possible. The random suffix is what actually closes this gap, at zero added state (still one random draw per event, no counter). |
| `tool_name` | string | Required | Name of the tool invoked. |
| `tool_input` | object \| string | Optional | Arguments passed to the tool. Capture policy: §5. |

No `call_index` field — see §3.5.

**`tool_call_end`**

| Field | Type | Required | Notes |
|---|---|---|---|
| `call_id` | string | Required | Correlation key back to `tool_call_start`. |
| `tool_name` | string | Optional | The tool's name as the harness reports it, the same value as on the matching `tool_call_start`. It is a safeguard for an end whose start is missing (a failed or timed-out pre-tool hook, or a start written under another run). A consumer uses it only when it finds no matching start. |
| `status` | enum: `"success"` \| `"error"` | Optional | Outcome of the call. Tool failures are reported here, never as a separate error event. |
| `error` | string | Optional | Error detail when `status` is `"error"`. |
| `tool_output` | object \| string | Optional | Result returned by the tool, not truncated. On Claude Code it is sourced from the PostToolUse payload's `tool_response`. Capture policy: §5. |

No `duration_ms` field — see §3.5.

Per-call granularity (one event pair per call, not aggregated counts) was chosen because it supports analysis counts alone can't — ordering, timing, failure patterns — and aggregate counts are trivially derivable from per-call records while the reverse is not. The start/end split additionally makes overlapping and out-of-order completion (parallel or backgrounded tool calls) representable at all, which a single post-hoc event cannot express.

**`notification`**

| Field | Type | Required | Notes |
|---|---|---|---|
| `notification_type` | string | Required | Kind of notification (e.g. permission request, idle prompt). |
| `message` | string | Optional | Text shown to the human. |
| `requires_response` | boolean | Optional | Whether the run is blocked awaiting human input. |
| `resolution` | string | Optional | How it was resolved (approved, denied, timed out), when the harness reports it. |
| `notification_id` | string | Optional | Correlation key across two `notification` events representing the same prompt, for harnesses that expose ask and resolution as separate hooks. Absent when a harness reports the notification as a single event (ask+resolution together, or ask-only with no resolution visibility) — in that case one `notification` event is already complete on its own. |

Harnesses vary in whether a human-input prompt is observable as one event or two, and the schema doesn't force a single model: a harness with single-shot visibility emits one self-contained `notification` event with whatever of `message`/`requires_response`/`resolution` it can populate; a harness with distinct ask/resolve hooks emits two events sharing the same `notification_id` — the first with `requires_response: true` and no `resolution`, the second carrying `resolution` once known. Consumers must not assume exactly one `notification` event per human prompt; they pair by `notification_id` when it's present and treat an event without one as already complete.

**`compaction`**

| Field | Type | Required | Notes |
|---|---|---|---|
| `trigger` | enum: `"auto"` \| `"manual"` | Optional | What caused the compaction. |
| `tokens_before` | number | Optional | Context size prior to compaction. |
| `tokens_after` | number | Optional | Context size after compaction. |
| `phase` | enum: `"pre"` \| `"post"` | Optional | Which half of one compaction this event reports, for harnesses that expose the start and the end of a compaction as separate hooks. Absent when the harness reports a compaction as a single event. |

One compaction is either one self-contained event without `phase`, or a `"pre"` event followed by a `"post"` event in the same stream, each carrying whichever fields its hook supplies. Consumers count compactions, not events: a `"post"` pairs with the nearest preceding unpaired `"pre"` in the same stream, and an unpaired half still counts as one compaction. A compaction event is written to the stream of the actor whose context was compacted, so a subagent's compaction goes to that invocation's `03_events.jsonl`, never to the orchestrator stream. Only when the adapter cannot tell which actor's context was compacted does it write to the orchestrator stream. Consumers therefore cannot rule out that an orchestrator-stream compaction belongs to a subagent.

**`usage_record`**

| Field | Type | Required | Notes |
|---|---|---|---|
| `record_id` | string | Required | Deduplication key, stable per API call. Used to correlate re-observations of the same record across firings. For `source: "otel"` it is the span ID of the call's span (§4.7). |
| `record_index` | integer | Required | 0-based ordinal among assistant records in file order. For `source: "otel"` it is the byte offset of the span's line in the OTel file, which needs no counter state and is the same on every re-ingest. Diagnostic and ordering aid only; carries no attribution or totalling weight. |
| `source` | string | Required | `"orchestrator_transcript"`, `"agent_transcript"` or `"otel"` (a span from the harness's OpenTelemetry export, §4.7). Forensic provenance only; stream placement is authoritative for attribution. |
| `agent_instance_id` | string | Optional | Present on invocation streams only; omitted on the orchestrator and unattributed streams. |
| `model` | string | Optional | The model of this record, when resolvable. |
| `provider` | string | Optional | The provider that served this record, when known. Consumers price a record by provider and model together. |
| `effort` | string | Optional | The reasoning effort in effect for this API call, as the harness reports it, copied verbatim in the harness's own vocabulary (Claude Code: `low`, `medium`, `high`, `xhigh`, `max`). It is the effective value, not the configured one: Claude Code records the level it actually ran, which differs from the configured level when the model doesn't support it. Omitted when the harness doesn't report it for the record, for example when the model doesn't support effort. Adapters never derive it from agent files or configuration. |
| `service_tier` | string | Optional | Descriptive detail only; drives no pricing decision. |
| `call_kind` | enum: `"main"` \| `"compaction"` \| `"auxiliary"` | Optional | What the API call was for. `main`: a step of the actor's own conversation. `compaction`: a request that summarises the actor's context to compact it; whether its result was applied is not stated. `auxiliary`: a harness helper call made inside the actor's session (title generation, a background todo list, and similar). Absent means `main`; producers whose source cannot tell the kinds apart omit it. Consumers count every kind for usage and cost, and use only `main` calls for context-size figures. |
| `call_label` | string | Optional | The harness's own name for the kind of call, copied verbatim (for example `panel/editAgent`, `summarizeConversationHistory`, `backgroundTodoAgent`). Descriptive only; `call_kind` is the field consumers act on. |
| `token_usage` | object | Optional | Present when at least one sub-field is resolvable. Sub-fields `input_tokens`, `output_tokens`, `cache_read_tokens`, `cache_creation_tokens`, `cache_creation_5m_tokens`, `cache_creation_1h_tokens`, `reasoning_tokens`, each independently optional and present only when its source value is a genuine number, including 0. Cache-write tier, reasoning and provider rules as for `invocation_end` (§3.4). |
| `requested_tools` | object | Optional | The tools this API call requested: each key is a tool name as the harness reports it, each value the number of times the call requested it (integer >= 1). `{}` means the call requested no tools. Absent means the harness did not provide it for this record. Producers write `{}` even where their event builder prunes empty values, never write `null` or a 0 count, and fill it only from the harness's per-call data, never from timestamps. Sources: Claude Code, the `tool_use` blocks of the API message (one API message spans several transcript records, grouped by `message.id`); OpenCode, the `tool` parts of the assistant message; GHCP CLI, `toolCounts` of the transcript usage record; VS Code, the `tool_call` parts of `gen_ai.output.messages` (tool names only; absent when OTel content capture is off). |

Example: `{"event": "usage_record", "record_id": "msg_01...", "requested_tools": {"read_file": 2, "glob": 1}}`.

**Compaction usage record key.** For a `ghcp-cli` compaction, the `usage_record` with `call_kind: "compaction"` has `record_id` `compaction:<compactionAttemptId>`, where `compactionAttemptId` is the id the transcript's compaction event carries. The prefix keeps it apart from the `apiCallId` keys of ordinary calls. When the event has no `compactionAttemptId`, the key is `compaction:event:<transcript event id>`; when it has neither, no `usage_record` and no `compaction` event is written for it. The key is unique per compaction and the same on every read of the transcript, so the cost is logged once however often the transcript is read (supersede rule below).

**Unsuccessful compaction.** A `ghcp-cli` compaction that did not succeed (the transcript reports `success` other than true, or an `outcome` other than `applied`) writes its `usage_record` with `call_kind: "compaction"` when the transcript reports the cost, so the tokens are counted, and writes **no** `compaction` event. A consumer therefore never shows it as an applied compaction.

**Supersede rule (normative).** A producer may observe the same `record_id` more than once as its values settle. When the same `record_id` appears more than once within a stream, the later observation is authoritative and supersedes all earlier ones. A consumer totals the final observed value for each `record_id`, never the first.

**Single-stream invariant (normative).** A given `record_id` belongs to exactly one stream within a run, so a record contributes to exactly one actor's total. The unattributed stream (§4.7) is a stream like any other: a record on it belongs to no actor. The same `record_id` appearing on two different streams is a producer-side contract violation. A consumer surfaces this as a data-quality issue rather than silently attributing the record to both actors.

### 3.5 Derived fields (not in the wire schema)

`duration_ms` (on `run_end`, `session_end`, `invocation_end`, `tool_call_end`), `turn_index`, and `call_index` were in earlier drafts of this schema as adapter-populated optional fields. They're deliberately absent from the wire format instead, because "optional, populate when the harness supplies it" turned out to describe a path that never actually exists:

- No harness has any concept of "orchestration run," so `run_end.duration_ms` could never have a genuine native source — a harness handing over "run duration" would actually be reporting something else mislabeled as one.
- No documented hook payload on any of the three harnesses includes a duration field at all, so `invocation_end.duration_ms` and `tool_call_end.duration_ms` have no realistic native source either.
- Populating `turn_index`/`call_index` natively would require an adapter-maintained counter surviving across process invocations — exactly the high-frequency state the harness-native-identifiers principle (§2) rules out.

An "optional" field that structurally can never be populated isn't a real degradation case, it's dead weight in the contract. Since every start/end pair for a correlation key (`run_id`, `session_id`, `agent_instance_id`, `call_id`) is always written to the same file — run/session lifecycle events and the orchestrator's own turns/tool calls to `00_orchestrator_events.jsonl` (§4.3), everything else to the relevant invocation's `03_events.jsonl` — any reader of that one file can trivially compute:

- **Duration:** `end.timestamp - start.timestamp` for the matching pair.
- **`turn_index` / `call_index`:** ordinal position among same-type events for the same actor, in file order (file order is already temporal order within one file).

This doesn't require cross-file assembly — pairing needs only the one file both events already live in, so nothing about producing or reading the raw per-file logs depends on the merge utility. But the merge utility computes and injects these into its output anyway (§7) rather than leaving every consumer to reimplement the same pairing logic: it's the same rationale that justifies the merge utility existing at all — solve discovery/ordering/pairing once, centrally, instead of N times across the cost analyzer, test evaluation, and ad-hoc tooling. The cost is confined to the merged output (an offline, regeneratable artifact) and is small — a few bytes per applicable line, negligible next to the full-message-text volume already accepted in §5/§8 — so nothing is gained by leaving it undone at merge time.

## 4. Run Identity and On-Disk Layout

### 4.1 Why runs need their own identity

Invocation events are scoped per invocation, not written to a shared run-wide file at runtime — this keeps the orchestration runtime safe under parallel subagent execution (the orchestrator can spawn several subagents within a single inference response, and their hook processes can fire near-simultaneously; no log file may be written by more than one in-flight invocation). `run_id` is the primary correlation key the merge utility uses to reassemble a run from its scattered per-invocation files.

The orchestrator's own events are the deliberate exception to per-invocation scoping, not a contradiction of it. There is exactly one orchestrator per run, so its `turn`/`tool_call_*`/`notification`/`compaction` events, alongside `run_start`/`run_end`/`session_start`/`session_end`, share one small run-root file (`00_orchestrator_events.jsonl`, §4.3) instead of each needing invocation-style isolation.

**Any stream can have more than one writer at a time.** Scoping keeps parallel invocations apart where the harness allows it, but it can't guarantee a single writer per file:
- On some harnesses, hook payloads don't identify the subagent behind a tool call, so the adapter writes subagent tool events to the orchestrator stream (VS Code).
- The OTel ingest writes into other actors' streams (§4.7).
- Parallel hook processes can therefore append to the same file at the same moment.

**Normative rule:** every producer appends each event as one whole line while holding an exclusive lock on the target file. The lock is released after the write, and a concurrent writer waits for it. An append-mode write alone is not enough: on Windows it moves to the end of the file and then writes, so two writers can overwrite each other.

**Lock mechanism (all producers).** The lock is a sidecar lock file in the same directory as the target: `.<target file name>.lock` (for `00_orchestrator_events.jsonl`, `.00_orchestrator_events.jsonl.lock`). A writer takes the lock by creating that file with exclusive-create semantics (fails if it exists: `O_CREAT | O_EXCL` in Python, `os.OpenFile` with `O_EXCL` in Go, the `wx` flag in Node), then appends the whole line to the target in append mode, closes the target, and deletes the lock file. No byte-range or advisory OS lock is used, so readers of the target are never blocked or failed by it. A writer that finds the lock file retries about every 20 ms for up to 2 seconds (the wait limit), measured on a monotonic clock. A producer never holds two append locks at once, and writes made inside a block that already holds the lock are plain appends that do not take it again. A lock file whose modification time is more than 10 seconds old is the leftover of a dead writer: the waiting writer deletes it and tries to create it again. A writer that does not get the lock within the wait limit drops the event, writes a debug message where the producer has a debug sink, and returns without raising or blocking the harness. A lock file that was not created by the writer is never deleted except as stale. The target's parent directory is created before the lock file.

That makes `run_id` load-bearing for storage, not just for correlation: artifacts from different runs must never collide on disk. `agent_instance_id` values (`Research#1`, `RequirementsRefinement#2`, …) are scoped to a single run's own sequence and reset to `#1` at the start of every new run. That sequence isn't adapter-invented state — it's the orchestrator's own per-type dispatch numbering, already part of the existing communication protocol and already present in the dispatch content the adapter observes, not something the logging system mints or tracks. So a flat, unscoped directory would let a second run's invocation folders silently collide with or overwrite a first run's, with no warning and no recovery. Every invocation folder and the orchestrator transcript therefore live under a per-run root directory.

**Why not key storage on `session_id` instead of minting a separate `run_id`?** The schema already distinguishes the two on purpose: a session may span several runs, and a run may resume an existing session. In the common case they coincide, but the schema's own model allows them to diverge, and an adapter has no reliable way to know in advance which case it's in. Keying storage on `session_id` would be correct today and silently wrong the moment a session is resumed for a second, unrelated run. `run_id` is the concept the rest of the schema already commits to for correlation; storage should commit to the same one.

### 4.2 Adopting `run_id`

An adapter cannot ask the orchestrator "what run is this" — it is an external observer with no access to orchestrator-internal state. The adapter resolves `run_id` by **extracting it from the dispatch content** of the events it observes, rather than minting or tracking one itself.

- **Format:** `{YYYYMMDD}T{HHMMSS}Z-{4-char-hex-suffix}`, e.g. `20260727T170000Z-a3f9`. Sortable by creation time, collision-resistant, human-scannable in a directory listing. The minting authority is the script runner (or orchestrator), which generates `run_id` once at artifact creation; the adapter merely reads it from the payloads it intercepts.
- **Extraction rule:** the adapter searches each incoming event payload for a value matching the `run_id` format (`\d{8}T\d{6}Z-[0-9a-f]{4}`). It first looks for a structured key-value match (`run_id: ...` or `"run_id": "..."`); if that fails, it falls back to the earliest bare occurrence of the format pattern in the same payload. Matching stops at the first confident hit. When no match is found, `run_id` is treated as absent for that event.
- **Binding sources (native mode, i.e. no Runner-declared `MOSAIC_RUN_ID` in effect):** a session is bound to a run only by (a) a MOSAIC dispatch: the prompt handed to a subagent through the harness's subagent-launch mechanism that carries an agent instance id (`Name#N`) as well as a run id, with the run id taken from that prompt by the extraction rule above; (b) Runner-mode `MOSAIC_RUN_ID`; (c) the native `MOSAIC_RUN_ID` environment fallback; (d) the session's existing binding, set earlier by (a)-(c). On OpenCode V2 the fallback (c) is a valid `MOSAIC_RUN_ID` while `MOSAIC_ROLE` is blank: it names the run of every root session from its first record until a dispatch binds the session, and the order for a root is first dispatch binding, Runner run, native variable, `unknown-run`. A subagent uses the run of its own dispatch, else its root's run. Each native root then writes: `run_start` and `session_start` at its first signal, in that run; no extra entry when the first dispatch names the same run; `run_end` in the environment run (no `session_end`), then `run_start` and `session_start` in run B, when the first dispatch names a different run B, with earlier records staying where they are; nothing for a later dispatch naming another run; `session_end` and `run_end` in the run in effect at each end point.
- **Never binding sources:** user prompts, assistant replies, notification text and any other free text, whether the run id is bare or in `run_id: <id>` form. A subagent-launch prompt without an agent instance id is not a dispatch. A session that merely discusses or quotes a run id is therefore not bound to it, and none of its turns, tool calls or usage reach that run's streams.
- **Rebinding:** the Python adapters (Claude Code, GHCP CLI, VS Code GHCP) switch a session bound to run A to run B when a dispatch for run B arrives. OpenCode keeps first-binding-wins: a dispatch for run B does not switch an orchestrator session already bound to run A. On OpenCode V2 the first dispatch also overrides the native `MOSAIC_RUN_ID` run, which is not itself a binding.
- **Accepted trade-off:** events of a native orchestrator session before its first dispatch go to `unknown-run/` unless the adapter has a valid native `MOSAIC_RUN_ID` (most already do, because `SessionStart` has no prompt field); on VS Code GHCP the first dispatch relocates them into the run; a run resumed in a new harness session is unbound until its next dispatch; on OpenCode a resumed session can also be rebound from a dispatch in its history.
- **Shared transcript export:** the exporting session is recorded in the sidecar of `00_orchestrator_session.raw`. When the shared target already holds a transcript whose sidecar names a different session, the existing `.raw` and sidecar are kept and the other session's transcript is not exported. The same session re-exporting its own growing transcript replaces it. A target with no sidecar, or a sidecar without a recorded session (written before this rule), is unowned: it is replaced and the new sidecar records the exporting session. Runner mode and `unknown-run/` use session-scoped names and are unaffected.
- **`run_start`/`run_end` triggering:** `run_start` is emitted on `SessionStart`; `run_end` is emitted on `SessionEnd`. These are emitted regardless of whether extraction succeeds — when `run_id` is absent, the events are routed to the `unknown-run/` degradation bucket (§4.3).

**`unknown-run/` degradation bucket.** When extraction fails for an event — because the event has no prompt-bearing field, or because the payload contains no recognizable `run_id` value — the adapter uses the literal folder name `unknown-run` in place of a real `run_id` for that event's storage path. This means the event is still logged (nothing is silently dropped), and a consumer examining the log directory can inspect `unknown-run/` to investigate events that arrived with no discernible run context. Events from concurrent sessions where extraction consistently fails may interleave within `unknown-run/` — this is an accepted limitation of extraction-based identity.

**No marker files.** The previous marker-file mechanism (`OrchestrationLogs/.run-markers/{session_id}.json`) is removed. The adapter no longer mints `run_id`, writes marker files, or consults staleness timeouts. Run identity is authored by the script runner and propagated through dispatch content; the adapter's job is solely to extract it.

### 4.3 Directory layout

```
OrchestrationLogs/
├── {run_id}/
│   ├── 00_orchestrator_session.raw           # orchestrator transcript export, §4.4, atomic replace
│   ├── 00_orchestrator_session.meta.json     # sidecar: harness, native format, source, capture timestamp, exporting session_id (§4.2)
│   ├── 00_orchestrator_events.jsonl          # run/session lifecycle + orchestrator's own turn/tool_call/notification/compaction events, §4.1, §3.5
│   ├── 00_unattributed_events.jsonl          # usage_record events tied to the run but to no actor, §4.7 (only when any exist)
│   ├── .otel-ingest/                         # OTel ingest state: cursor, pending spans, placements, lock, §4.7
│   └── {agent_instance_id}/                  # one folder per invocation, e.g. "RequirementsRefinement#2"
│       ├── 01_input.md                       # input artifact: metadata table + raw prompt, §4.5
│       ├── 02_output.md                      # output artifact: metadata table + raw response, §4.5
│       ├── 03_events.jsonl                   # canonical event stream for this invocation, §3
│       ├── 04_session.raw                    # full session transcript export, raw byte-for-byte, §4.5
│       └── 04_session.meta.json              # sidecar for the above
├── {run_id}/...                              # sibling runs, never colliding
└── unknown-run/                              # degradation bucket: events whose run_id could not be extracted (§4.2)
    ├── 00_orchestrator_session__{harness}__{session_id}.raw       # session-scoped transcript (§4.4 exception)
    ├── 00_orchestrator_session__{harness}__{session_id}.meta.json # adjacent sidecar
    ├── 00_orchestrator_events.jsonl                               # append-only; unchanged name
    └── {agent_instance_id}/                  # same internal structure as a real run folder
        └── ...
```

`{agent_instance_id}` folder names are sanitized for filesystem safety (`<>:"/\|?*` replaced with underscores). Numbering (`00_`, `01_`, …) exists purely for human browsability when sorted in a file explorer and carries no machine meaning. `unknown-run/` follows the same internal structure as a real run folder — per-invocation `{agent_instance_id}/` subdirectories with the same file set — so tooling that processes `{run_id}/` directories can process `unknown-run/` with the same code path.

**Transcript naming inside the bucket (§4.4 exception).** In real run folders, the orchestrator transcript is always `00_orchestrator_session.raw`. Inside `unknown-run/` the name includes a scope segment — `{harness}` and `{session_id}`, each sanitized and with dots replaced by underscores, joined by `__` — so two unrelated sessions or harnesses writing into the shared bucket never target the same file. The scope segment is formed as `sanitize(harness)__sanitize(session_id)` with all dots additionally replaced by underscores (to keep sidecar derivation via suffix replacement correct regardless of dots in the session identifier). When no session id is available the name falls back to the unscoped `00_orchestrator_session.raw`. This exception applies only to the transcript and its sidecar; `00_orchestrator_events.jsonl` keeps its fixed name because it is append-only and no data is lost by interleaving.

### 4.4 Orchestrator-level transcript and events

Two run-root files carry the orchestrator's own record, distinct in purpose:

- **`00_orchestrator_session.raw`** (+ `.meta.json` sidecar) is the raw transcript export — the verification path, per §4.5's raw-export policy. It's refreshed on subagent lifecycle events so it stays current, which is the one deliberate exception to "no file written by more than one in-flight invocation": concurrent hook processes from parallel subagent spawns may refresh it near-simultaneously. Writes are an **atomic replace**: write to a temp file, then rename over the target. Under contention this can only lose a refresh, which the next subagent event restores, and can never leave a torn or half-written file. A session never replaces a transcript that its sidecar attributes to a different session (export rule in §4.2). **Inside `unknown-run/` this file's name is session-scoped** (see §4.3) so two unrelated sessions can never overwrite each other's transcript. In a real run folder the name is always the fixed `00_orchestrator_session.raw`.
- **`00_orchestrator_events.jsonl`** is the canonical, typed event stream for everything scoped to the orchestrator rather than to any one invocation: `run_start`/`run_end`, `session_start`/`session_end`, and the orchestrator's own `turn`/`tool_call_start`/`tool_call_end`/`notification`/`compaction` events (§3.5, §4.1). Unlike the transcript above, this file is append-only, matching the discipline of the per-invocation `03_events.jsonl` files. It can have several writers at once (§4.1), so every append is made under the exclusive lock §4.1 requires.

### 4.5 Human-readable and verification artifacts

- **Input/output artifacts** (`01_input.md`, `02_output.md`) exist for human browsing, not for tooling — tooling reads the JSONL, which already carries the same content. Each is a metadata table (agent instance ID, session ID, timestamps, and other envelope-equivalent fields available at that point) plus the raw prompt or response content.
- **Session transcript export** (`04_session.raw`) is the subagent's complete session history, sourced from whatever transcript/export mechanism the harness provides, stored **raw — byte-for-byte** with no parsing, re-rendering, or reformatting. Its role is an independent verification path: a cross-check that the JSONL capture is complete, not the primary record.
- **Sidecar metadata** (`*.meta.json`) accompanies every raw transcript export, recording at minimum the emitting harness, the native format of the export, the source path/mechanism it came from, and the capture timestamp — since each harness exports a different, otherwise format-ambiguous native format. The sidecar of the shared orchestrator transcript also records the exporting `session_id`, which the export rule in §4.2 uses to keep one session from replacing another's transcript.

### 4.6 Runner-hosted mode

The MOSAIC Runner (`Tools/Runner`) can host an orchestration run itself: it spawns each subagent as its own harness process and consults a script orchestrator as separate harness sessions. The hook adapters then log those sessions under the Runner's run and agent identity. The log format above is unchanged; this subsection records what differs.

**Role variables.** The Runner sets three environment variables in every harness process it spawns:

- `MOSAIC_RUN_ID` - the run identity (replaces extraction from dispatch content).
- `MOSAIC_ROLE` - `subagent` (a protocol invocation) or `orchestrator` (a script-orchestrator consultation).
- `MOSAIC_AGENT_INSTANCE_ID` - the invocation identity; set for the subagent role only.

An adapter is in Runner mode only when `MOSAIC_ROLE` is set. Without it the adapter is in native mode and behaves as described in the rest of this document. The deployed hook registration is identical in both modes. A subagent role without an instance id, or an unrecognised role value, degrades to the orchestrator role.

**Who writes which events.**

- The Runner writes `run_start` and `run_end` to `00_orchestrator_events.jsonl`, once per Runner session; resuming a run writes a new pair. Adapters never write them in Runner mode. The Runner writes no `adapter_version` or `model` on these events unless it can resolve them. `run_end.outcome` is one of `completed`, `stopped`, `failed`, `aborted` or `interrupted`: cancellation of the Runner (Ctrl-C, signal) maps to `interrupted` and takes precedence; a refused run (for example the user declining to proceed) maps to `aborted`; a run that halts deliberately or awaiting a decision and can be resumed (stopped, stopped by the consultant, deviation unresolved) maps to `stopped`; a clean finish maps to `completed`; every other error or unknown status maps to `failed`.
- The hooks write the invocation and session events, turns, tool calls, usage records and transcript exports.
- For OpenCode the Runner additionally writes a fallback `invocation_end` (see "OpenCode safety net" below).

**Subagent role.** The whole primary session of the spawned harness process is ONE invocation. It is placed in the invocation folder `{agent_instance_id}/` exactly as a native subagent session would be: `invocation_start`/`invocation_end`, turns, tool events and usage records go to `03_events.jsonl`, with `01_input.md`, `02_output.md` and `04_session.raw` beside it. Adapter state that must survive between hook processes lives in a dot-prefixed `.runner-session` directory of the run (consumers skip dot-prefixed entries).

**Orchestrator role.** Each script-orchestrator consultation is its own harness session. Its events go to `00_orchestrator_events.jsonl` and its transcript is exported to a session-scoped name, `00_orchestrator_session__{scope}.raw` (scope formed as in §4.3), even in a real run folder, so consultations never overwrite each other. This is the §4.3 transcript-naming exception extended to Runner mode.

**Exit-safety constraints.** The Runner waits for the harness process to exit and then reads the logs, so the final events must be written before exit:

- Claude Code: `Stop` and `SessionEnd` are registered synchronous. An async hook is killed on `-p` exit (an async `Stop` hook was cut off mid-execution, an async `SessionEnd` hook wrote nothing). The transcript is still being written at `Stop` and is final by `SessionEnd`, so transcript-dependent work happens in `SessionEnd`. Runner sessions run with session persistence on, because under `--no-session-persistence` the transcript file never exists.
- GHCP CLI: repo hooks load only when the working directory equals or is a descendant of a `trustedFolders` entry in `$COPILOT_HOME/config.json` (else `~/.copilot/config.json`). In an untrusted folder no hook runs and no warning is shown, so the Runner warns at session start (and in the TUI asks whether to proceed).
- OpenCode: the plugin's `session.idle` handler is not awaited when `opencode run` exits; work after its first `await`, including SDK calls such as reading session messages, is lost. The plugin therefore writes `invocation_end` synchronously before the first await, from state accumulated during the session, and exports the transcript while the session is running; each refresh writes the raw file and then the sidecar synchronously once the SDK returns the messages, so the final refresh is lost only if that SDK call has not returned when the process exits (not observed on OpenCode 1.18.18).

**Accepted topology-inherent differences** from a native run (properties of Runner-hosted orchestration, not defects):

- One `session_start`/`session_end` pair and one session-scoped orchestrator transcript per script-orchestrator call, rather than one per run.
- No orchestrator tool calls for dispatch: the Runner dispatches, so the orchestrator stream has no dispatching tool calls.
- Orchestrator turns appear only where the script orchestrator is consulted.
- `run_start`/`run_end` carry no `adapter_version` or `model` unless the Runner can resolve them.

**Known Runner-mode field gaps** (what native mode produces that Runner mode cannot; the authoritative lists are in each adapter's subagent-role handler module):

- Claude Code:
  - `invocation_start`/`invocation_end` carry no harness `agent_id`, and no `.agent-map` entry is written.
  - `agent_type` is derived from `MOSAIC_AGENT_INSTANCE_ID` (text before the last `#`) and omitted when empty.
  - `invocation_end.completion_source` is `session_end` (native: `handback` or absent); `attribution` is never set.
  - `invocation_end.token_usage` is summed over all assistant records of the session (a record seen twice counts once), whereas native `invocation_end` reads the last assistant record only. Token totals are therefore not directly comparable between modes; `model` is still taken from the last assistant record.
  - No `session_start`/`session_end` in the invocation stream; `Notification`, `PreCompact` and `PostCompact` write nothing in the subagent role.
  - No orchestrator-transcript usage stream or `00_orchestrator_session.raw` for a subagent-role run; `04_session.raw` holds the primary session transcript.
  - A resumed invocation (same instance id, new session id) appends to the same `03_events.jsonl` but overwrites `01_input.md`, `02_output.md` and `04_session.raw`.
- GHCP CLI:
  - No harness `agent_id` and no `.agent-map` entry; `agent_type` derived from the instance id as above.
  - `response`, `status_code`, `model` and `token_usage` come from the session transcript (the last assistant text and record) and are omitted when the transcript is missing, unreadable or holds no assistant text; `04_session.raw` is not written when no transcript can be read.
  - No `session_start`/`session_end` in the invocation stream; a session without any prompt gets its `invocation_start` (without prompt) at completion.
  - `Notification`, `preCompact`, `errorOccurred`, `permissionRequest`, `userPromptTransformed`, `subagentStart` and `subagentStop` write nothing in the subagent role.
  - No `00_orchestrator_session.raw` for a subagent-role run. `usage_record` and `compaction` events come from the session transcript, in native and Runner mode alike, with no OpenTelemetry setup (§4.8).
  - Resume behaves as for Claude Code (append events, overwrite the three files).
- OpenCode:
  - Subagent role: no `run_start`, `run_end`, `session_start` or `session_end`; nothing is written to `00_orchestrator_events.jsonl`.
  - Subagent role: `invocation_end` carries `agent_instance_id`, `status_code` and `response` only; `response` is the last assistant text observed through message events, so it can lack text the harness never surfaced as events.
  - Subagent role: no synthetic closing `tool_call_end` for a dispatching `task` call, and no orchestrator transcript refresh on invocation start/end.
  - Orchestrator role: no `run_start`/`run_end`; `session_start` omits any run id extracted from history (`MOSAIC_RUN_ID` is authoritative); no durable closed-session marker (exactly-once is per process).
  - `04_session.raw`/`04_session.meta.json` (and the session-scoped orchestrator transcript) exist only when the SDK returns messages during the session; each refresh writes the raw file and then the sidecar (the commit marker) synchronously once the SDK returns, so the final refresh is lost only if that SDK call has not returned when the process exits (not observed on OpenCode 1.18.18). `02_output.md` is best-effort.
- Codex (Runner-only harness, no hook adapter): the Runner writes `run_start` and `run_end` as for every harness; nothing else is written, so a Codex run has no invocation folders, turns, tool events, usage records or transcript exports. Native Codex orchestration is not supported, so there is no native mode either.

**OpenCode safety net.** After an OpenCode subagent process has exited, the Runner appends an `invocation_end` (`agent_instance_id`, `status_code` and `response` from the protocol response it received) when the invocation folder exists without one. It is re-evaluated, and dropped together with its call in the Runner's adapter construction, once live Runner runs on OpenCode show it never fires, that is, every invocation folder already holds the plugin's own `invocation_end`.

### 4.7 Usage from OpenTelemetry

VS Code (`vscode-ghcp`) carries no usage in its transcripts but exports it through OpenTelemetry (OTel) to a file the harness writes. GHCP CLI does not use the OTel ingest; its usage comes from the session transcript (§4.8). For VS Code the adapter **ingests** the file: it turns each per-API-call span into a `usage_record` with `source: "otel"` and writes it to the stream of the actor the span belongs to. Consumers read only MOSAIC logs; they never read the OTel file. Which harnesses use this, and which span attributes map to which fields, is adapter design, not part of this format.

**Rules for producers (normative).**

- **Read-only.** The OTel file belongs to the user and the harness. The ingest never truncates, rotates, moves or deletes it.
- **No content.** Content attributes (prompts, responses, tool payloads) are never read into MOSAIC logs. Only usage, model, provider, effort, the call kind and label, tool names, tool-call status and the attribution keys are used. **One exception:** the error message of a failed tool call may be copied into `tool_call_end.error` (see "Failed tool calls" below). It is a short diagnostic, not a payload, and hooks write the same field on other harnesses.
- **One record per API call.** Only spans that represent a single API call become records. Spans that total their children (agent spans, for example) are never recorded, because counting both would double-count. A compaction request or a harness helper call made inside an actor's session is still one API call. It is recorded, and `call_kind` says what it was.
- **Call kind.** When the span names the purpose of the call, the ingest sets `call_label` to that name verbatim and maps it to `call_kind`. The mapping from harness labels to kinds is adapter design. An unknown label maps to nothing: `call_kind` is omitted, which consumers read as `main`, and `call_label` still carries the name.
- **Failed tool calls.** Some harnesses fire no post-tool hook when a tool call fails, so the hooks write a `tool_call_start` with no `tool_call_end`. The export also records tool executions. When it records a failed one whose `call_id` has a `tool_call_start` in the run's logs and no `tool_call_end`, the ingest writes the end:
  - It goes into the stream that holds the start.
  - It carries `status: "error"`, `error` from the export's error message, and `tool_name`.
  - Its `timestamp` is the end time of the tool execution.
  - A `tool_call_end` already written by a hook is never duplicated or replaced.
- **Record identity.** `record_id` is the span ID; `record_index` is the byte offset of the span's line. Re-ingesting the same line writes the same record again, which the supersede rule (§3.4) makes harmless.
- **Hard keys only.** A span is placed on an actor's stream only when a harness-native identifier ties it to that actor: a conversation or session ID, the tool-call ID that spawned a subagent, a subagent's own session ID, or the span parent chain leading to one of these. Spans are never placed by time window or by guess (§2, "Fields degrade, never fabricate").
- **Unattributed stream.** A span that a hard key ties to the run but not to an actor goes to `00_unattributed_events.jsonl` in the run root. That file holds only `usage_record` events, with no `agent_instance_id`. It is never folded into the orchestrator stream, so a consumer that doesn't know the file under-counts the run total but never misattributes. A span with no hard key to any run is not ingested; the ingest writes nothing to `unknown-run/`.
- **Pending spans.** Spans are written when they end, so a child span can arrive before the parent that ties it to an actor. Such a span is kept as pending in the ingest state and placed by a later ingest. Because placement is final, a pending span goes to the unattributed stream only in a **final ingest**: one that runs after the harness process has exited and its export has been flushed, or one a user requests after the run. An ingest during the run never does this, because the parent may simply not be flushed yet. A consumer that finds pending spans left in the ingest state reports them as not yet ingested.
- **Placement is final.** Once a `record_id` has been written to a stream, later ingests write it only to that same stream, even if they could now place it elsewhere. This keeps the single-stream invariant (§3.4) across incremental ingests.
- **Envelope.** `timestamp` is the start time of the API call, taken from the span. This is the one exception to §3.3. The ingest runs in batches, minutes after the calls, so the ingest time would give every call in a batch the same time. Records are therefore not in time order within the file, and consumers order them by `timestamp`. `session_id` is the harness session the span belongs to; `harness` is the adapter that ran the ingest.

**Ingest state.** The ingest keeps its state in the dot-prefixed `.otel-ingest/` directory of the run (consumers skip dot-prefixed entries): a byte-offset cursor per OTel file, the pending spans, the `record_id` to stream placements, and a lock. More than one implementation may ingest the same run (hooks during the run, a standalone tool later), so the state format carries its own version and is a contract between them. An ingest that finds a state version it doesn't know reads and writes nothing for that run and reports it. Every key the ingest needs comes from the MOSAIC log events (envelope `session_id`, `invocation_start.spawn_call_id`), never from adapter state, so any implementation can ingest a run from its log folder and the OTel file alone.

- **Incremental.** Each ingest reads only complete lines after the cursor and moves the cursor past them. A file shorter than the cursor, or a different file at the same path, resets the cursor to 0.
- **Starting point.** The first cursor for a run is the file's size when the run's first harness session started, so a shared file that has grown over many sessions is not read from the beginning. A manual recovery ingest may read the whole file; hard-key filtering keeps other runs' spans out.
- **One ingest at a time per run.** The lock serialises ingests. An ingest that finds the lock held skips its turn and leaves the work to the next ingest point. There is no background process.
- **Writes into other actors' streams.** An ingest run from one actor's hook appends records to other actors' streams, which those actors' own hooks may be writing at the same moment. The ingest lock ensures only one ingest writes at a time. Each record is appended under the per-file lock §4.1 requires, the same lock the hooks take, so an ingest and a hook never overwrite each other's lines.
- **Write frequency.** The state is written once per ingest, and ingests happen at a few lifecycle boundaries, never per turn or per tool call (§2, high-frequency state).
- **Malformed lines** are skipped, never fatal: several harness windows may append to the same file without locking.

**Coverage.** Usage the harness exports but no hook can tie to a run stays out of the logs: helper calls with no conversation ID, such as some title-generation calls. Helper calls that do carry an actor's conversation ID are recorded on that actor's stream, with `call_kind: "auxiliary"`. When the user has not enabled the export, the harness logs no usage, and consumers report it as not provided.

### 4.8 GHCP CLI usage from the session transcript

GHCP CLI `usage_record` and `compaction` events come from the CLI session transcript (`~/.copilot/session-state/<session-id>/events.jsonl`), in native and Runner mode, with no OpenTelemetry setup.

- **One record per call.** Each transcript `session.usage_record` event becomes one `usage_record`, with `record_id` the event's `apiCallId`.
- **Timestamp.** The record `timestamp` is the call start: the transcript event's timestamp minus its `duration` in milliseconds (§3.3 exception).
- **Tokens.** The transcript's `inputTokens` includes cache. `token_usage.input_tokens` is the uncached input: `inputTokens` minus cache read minus cache write. Cache read and cache write map to `cache_read_tokens` and `cache_creation_tokens`; no cache-write tier fields are written. The reasoning count maps to `reasoning_tokens` under the §3.4 rule.
- **Model, provider, effort.** `model` and `provider` are carried when the transcript names them; `effort` is the transcript's `reasoningEffort` verbatim.
- **Requested tools.** `requested_tools` comes from the event's `toolCounts` (§3.4).
- **Compaction.** Each `session.compaction_complete` event writes one `compaction` event on the stream of the compacted actor, only when the compaction was applied (`success` true and `outcome` `applied`). Its `compactionTokensUsed` becomes a `usage_record` with `call_kind: "compaction"`, keyed as described under "Compaction usage record key" (§3.4), written for applied and unsuccessful compactions alike. An unsuccessful compaction writes no `compaction` event (§3.4).
- **Hooks.** The `preCompact` hook no longer writes a `compaction` event for GHCP CLI.
- **Alarm.** When a transcript holds assistant turns but no readable usage, the adapter reports it as a diagnostic so consumers can mark the run's cost as incomplete.

## 5. Tool Payload Capture Policy

`tool_call_start.tool_input` and `tool_call_end.tool_output` are, in the abstract, unbounded — a single file read could dwarf an entire conversation.

**Decision: full capture, no artificial size cap.** In practice, tool output is not unbounded: a tool result becomes part of the calling agent's own context, so if it didn't fit, the harness itself would already have truncated or rejected it before an adapter ever saw it. `tool_output` is therefore bounded by the same thing that already bounds the `turn` events' full-content policy — the invocation's own context window, which for MOSAIC subagents is on the order of 100–200K tokens by design (subagents are scoped to finish within a single context window). A cap on top of that bound wouldn't be protecting against a genuinely unbounded case; it would just truncate information that already fits comfortably within a size the schema accepts elsewhere in the same file.

This keeps the capture policy uniform: `turn.content` is full, `tool_input`/`tool_output` is full, for the same self-containment reason and under the same natural bound. No truncation-marker convention is needed because there's nothing this policy is triggered to truncate.

Accepted consequence: per-invocation JSONL files can be large (tens of MB in a tool-heavy invocation) and consumers must stream rather than fully buffer — the same volume tradeoff already accepted for full turn content, now applied consistently rather than carved out as a special case for tool calls. If real-world logs later show the context-window bound doesn't hold for some harness, the fix is to add a cap then, with evidence, not to speculatively cap now against a case that may not occur.

## 6. Schema Versioning

MOSAIC's existing versioning convention — `X.Y.Z`, already carried by every agent, skill, and hook bundle's `version` field — applies here too. `schema_version` starts at `"1.0.0"` and follows the same bump discipline:

| Component | Meaning for this schema |
|---|---|
| **X** | Breaking change to the event catalog or common envelope — a consumer written against the old major version can no longer correctly parse the new stream. |
| **Y** | New event type or new field added — old consumers still parse correctly (unknown fields/events are ignorable), new consumers get more. |
| **Z** | Clarification or non-semantic fix (e.g., a corrected field description) with no wire-format change. |

Every event carries `schema_version` in its common envelope (§3.3).

**Consumer rule.** A consumer reads every event whose major version it knows, including minor and patch versions newer than any it was written against. It ignores the fields and event types it doesn't know, which is what a Y bump guarantees is safe. It reports an event as unsupported only when the major version is unknown. A consumer never keeps an allow-list of exact versions, because such a list falls behind on every Y bump and turns a compatible stream into false findings.

**Version history:**

| Version | Change |
|---|---|
| `1.0.0` | Initial schema. |
| `1.1.0` | Added the `usage_record` event. |
| `1.2.0` | Added the `cache_creation_5m_tokens` and `cache_creation_1h_tokens` sub-fields to `token_usage`. |
| `1.3.0` | Added the `reasoning_tokens` sub-field to `token_usage`, the `provider` field wherever `model` appears, and the `effort` field on `usage_record`. |
| `1.4.0` | Added the `otel` value of `usage_record.source`, the unattributed stream `00_unattributed_events.jsonl` (§4.7) and `invocation_start.spawn_call_id`. |
| `1.5.0` | Added `compaction.phase` and the rule that a compaction is written to the stream of the actor whose context was compacted. |
| `1.6.0` | Added `usage_record.call_kind` and `call_label`, and `tool_call_end.tool_name`. An OTel `usage_record` is timestamped with the API call's start (§3.3, §4.7). The OTel ingest writes the missing `tool_call_end` of a failed tool call, with the error message (§4.7). Every append is made under an exclusive per-file lock (§4.1). |
| `1.7.0` | Added `usage_record.requested_tools`. GHCP CLI usage and compactions come from the session transcript, with no OTel setup (§4.8); the compaction `usage_record` key is `compaction:<compactionAttemptId>` and an unsuccessful compaction writes only its `usage_record`. The call-start timestamp exception extends to transcript-sourced GHCP CLI `usage_record` events (§3.3). |

**Changes without a schema version change:**

- `mosaic-logger` 1.11.0: a `claude-code` `usage_record` is timestamped with the call start from the transcript (the first line of the API message with a usable timestamp) instead of the hook-firing time, with the firing time as fallback (§3.3). Field and format are unchanged, so `usage_record` stays at `1.7.0`.
- `mosaic-logger` 1.11.0: an `opencode` `usage_record` is timestamped with the message start (`info.time.created`, epoch milliseconds) instead of the time of each observation, so every re-emitted copy of a message carries one timestamp; the observation time is the fallback when `time.created` is absent or unusable (§3.3). Field and format are unchanged, so `usage_record` stays at `1.7.0`.
- `mosaic-logger` 1.11.0: a session is bound to a run only by a MOSAIC dispatch, Runner `MOSAIC_RUN_ID`, the native env fallback or its existing binding; quoted run ids in user prompts, replies and notifications no longer bind, and the shared orchestrator transcript is no longer replaced by a different session (§4.2). The `.meta.json` sidecar of the shared orchestrator transcript gains the optional `session_id` field; no event field changes.
- `mosaic-logger` 1.11.1: the `claude-code` hook reads the `prompt` field of the `UserPromptSubmit` payload, so the user turns of a native orchestrator session and of a Runner-hosted orchestrator session, and the prompt turn of a Runner-mode subagent log, are recorded as `turn` events with role `user`. No event field or format changes; `turn` keeps its version and the schema version does not change.
- `mosaic-logger` 1.12.0 and Runner 1.14.0: the envelope `harness` admits `opencode-v2`, written by the OpenCode V2 adapter and by the Runner for its OpenCode V2 runs. A harness value adds no event type or field and changes no event shape, so the schema version does not change; a consumer that does not know the value still reads the events under the consumer rule and may report the harness as unknown.
- `mosaic-logger` 1.13.0: a native `opencode-v2` session with a valid `MOSAIC_RUN_ID` is logged in that run from its first record, with `run_start` and `run_end` entries, until a MOSAIC dispatch names a run (§4.2). No event field or format changes.
- `mosaic-logger` 1.13.1: `claude-code` attributes parallel agents of one type by the harness's link to their dispatch instead of by the order of their starts, and may move an invocation to another `agent_instance_id`, rewriting its files (§3.4, "Claude Code: attribution of parallel agents"). No event field or format changes.

Adapters emit the highest version whose fields they implement; an adapter that does not produce the 1.2.0 sub-fields keeps emitting its earlier version. A version covers its fields as a set of things the adapter implements, not as fields that must appear on every event: an adapter that implements 1.3.0 but cannot know the provider in a given run still emits 1.3.0 and omits `provider`. The version is per event, so an event type added in a version (for example `usage_record` in 1.1.0) is never written with an earlier version.

## 7. Merge Utility

Per-invocation event files stay minimal — they omit actor identity, because the folder an event's file lives in already identifies the actor. A merge utility reads a run's per-invocation JSONL files and produces one chronologically-ordered stream, **injecting** the fields that become necessary once events from many sources are interleaved: at minimum an `actor` identifier and source-file provenance. This keeps adapters from ever needing to determine their own actor identity at write time — a deliberate choice, since harness-reported agent identity is known to be unreliable on some harnesses. The merged schema is a **documented superset** of the per-file schema, not a different one.

**Location:** a new `Tools/LogMerge/` folder, following the existing one-folder-per-supporting-tool convention. Implementation language is out of scope for this document — a log-format design doc fixes the format and contract, not the tool's tech stack.

**Contract:**

- **Input:** a `run_id` (or a path to `OrchestrationLogs/{run_id}/`). The utility discovers `00_orchestrator_events.jsonl` at the run root plus every `{agent_instance_id}/03_events.jsonl` under it — it does not take an explicit file list.
- **Output:** a single chronologically-ordered JSONL stream, where every event is enriched with:

  | Injected field | Type | Required | Notes |
  |---|---|---|---|
  | `actor` | string | Required | `"orchestrator"` for events sourced from `00_orchestrator_events.jsonl`, or the subagent's `agent_instance_id` for events under an invocation folder. Derived from the source file's location, not from harness-reported identity. |
  | `source_file` | string | Required | Provenance: relative path of the JSONL the event was read from. |
  | `duration_ms` | number | Optional | On `run_end`, `session_end`, `invocation_end`, `tool_call_end` only. Computed as `end.timestamp - start.timestamp` when exactly one matching start event for the same correlation key (`run_id`, `session_id`, `agent_instance_id`, `call_id`) is found; omitted — never guessed — when the pair can't be unambiguously resolved (missing start, truncated log, more than one candidate). |
  | `turn_index` / `call_index` | number | Optional | On `turn` / `tool_call_start` only. Ordinal position among same-type events sharing the same `actor`, in file order. |

- **Ordering key:** `timestamp` (ISO 8601, common envelope). Ties are broken by input file order then line order — nothing in the schema promises sub-timestamp-resolution ordering.
- **Read-only, offline:** never invoked by the orchestration runtime; touches nothing under `OrchestrationLogs/` except to read it. This keeps the runtime-safety cost (§4.1) off the critical path and lands assembly cost on optional, consumer-side tooling instead.
- **Why derived fields land here rather than staying purely optional-per-consumer:** see §3.5 — computing them once in the shared merge tool avoids every downstream consumer reimplementing the same pairing logic, at a cost (a few bytes per applicable line, confined to the offline merged artifact) small enough not to be worth avoiding.

No `cost_usd` field exists anywhere in the schema. No error/exception event type exists.

## 8. Non-Functional Requirements

- **Format stability:** the JSONL machine format remains strictly one-JSON-object-per-line at all times, even though lines may be large. Human-readable artifacts and raw transcripts are separate, non-parseable-as-JSONL files.
- **Resilience:** consumers and the rest of the system must function correctly with missing, partial, or malformed log data.
- **Concurrency:** log writing is safe under parallel subagent execution, including the case where the orchestrator spawns several subagents within a single inference response and their hook processes fire near-simultaneously. No log file may end up interleaved, torn, or half-written. Appends are made under an exclusive per-file lock (§4.1), on Windows and Linux alike.
- **Volume:** full-content capture (turns and tool calls) means substantial log volume. Consumers must stream rather than fully buffer, and must tolerate multi-kilobyte individual lines.
- **Maintainability:** transcript capture must not depend on parsing harness-internal formats, so a harness version change cannot silently break or corrupt log output.
- **Compatibility:** hook scripts run on both Windows and Linux.

## 9. Non-Goals

- Per-harness hook adapters and the mechanism each harness uses to populate these events — a separate design.
- The cost analyzer and test-evaluation tooling — this document defines the logs those will later consume, nothing about their own logic.
- Implementation language/framework for the merge utility.
- Writing the functional hook implementations themselves — that's adapter execution work, not format design.

## 10. Open Items

Nothing here blocks adapter implementation or any other downstream work:

- Whether future test-evaluation tooling needs supplementary fields layered on top of this schema without polluting production logs with test-only concerns.
