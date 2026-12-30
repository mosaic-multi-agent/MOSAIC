# Schema versions and compaction counting

## Schema version rule

`domain.IsSupportedSchemaVersion` accepts `MAJOR.MINOR.PATCH` (digits only, any size, leading zeros allowed) whose major is 1. There is no exact-version allow-list. `logread` emits one `FindingUnknownSchema` per file, on the first line whose version is unsupported (another major, empty or unparseable); the events are still decoded. Unknown fields and event types are ignored without a finding.

## Compaction counting

The run model (`RunActivity.Compactions`, `Timeline.Compactions`) holds one `domain.Compaction` per compaction, not per logged event. Pairing is `domain.PairCompactionEvents`, applied per stream (a stream is one log file: kind, instance hint, path) by `analysis/compactions.go`. Halves of different streams never pair.

- **Phased events (schema 1.5.0).** A `post` pairs with the nearest preceding unpaired `pre` of the same stream (`CompactionPaired`). An unpaired `pre` is `CompactionPreOnly`, an unpaired `post` is `CompactionPostOnly`. A phase-less event at 1.5.0 or later is `CompactionSingle`.
- **Legacy rule (phase-less events below 1.5.0, for example the Claude Code pre/post pair).** A legacy event P with no `tokens_after` pairs with the next compaction event Q of the same stream when Q is also a legacy phase-less event and carries neither `trigger` nor `tokens_before`. No time limit. Pairing is greedy left to right: a consumed Q cannot be the first half of another pair (three field-less events give one pair plus one single). Legacy events never pair with phased events. An event whose version is empty, unparseable or of another major is never legacy.
- **Paired fields.** `At`, `Trigger`, `TokensBefore` come from the first half; `EndedAt` and `TokensAfter` from the second.

## Detected compactions and the "near" rule

`analysis/compaction_detect.go` detects a compaction between two consecutive context-present calls of one session of an actor (the previous call is tracked per session, so the first call of a session is never a detection and a smaller context in a new session is no compaction) when neither call is partial, the earlier context is above 0, and the drop is at least `AnalysisSettings.CompactionDropPercent` (default 30, integer arithmetic). Detected marks are always labelled detected and sit beside the logged marks in `ActorContext.Compactions`.

The first-write heuristic (`analysis/context_firstwrite.go`) is computed per session: `ActorContext.FirstWrites` holds one entry per session, `FirstWrite` is the first session's figure and `FirstWriteAt` the actor-wide earliest write. The orchestrator has none. Tool context growth (`analysis/tool_growth.go`) is measured only when the next main call is in the same session, and covers the tool result only (the tool input is part of the calling call's output tokens).

`analysis/compaction_match.go` compares logged and detected compactions per actor and raises `FindingCompactionMismatch` findings (returned by `analysis.Price`):

- A logged compaction L is **near** a detected drop D of the same actor when L's span intersects `[t0 - 2 min, t1 + 2 min]`, where t0 and t1 are the times of the calls before and after D. The span is `[At, EndedAt]` for a paired compaction, else `[At, At]`.
- Matching is one-to-one. Logged compactions go in `At` order and each takes the earliest unmatched near drop.
- An orchestrator-stream compaction left unmatched is tried against unmatched subagent drops (earliest drop first, by t0). A match raises one finding for the subagent, in the orchestrator-stream wording; that drop raises no second finding.
- Not checked (no finding): a zero `At`, or an actor with no context-present call strictly before `At` or none strictly after the span end.
- Remaining unmatched drops raise "no logged compaction near it"; remaining unmatched logged compactions raise "no context drop near it".

## Digests

Digest version 1.2.0 stores `ended_at` and `shape` per compaction and restores them as written; an unknown shape makes the digest invalid. Digests below 1.2.0 hold one entry per logged event; on load the legacy rule is applied per actor over the stored order (a digest records no stream, so out-of-order timestamps or several streams per actor may pair differently from the logs path; accepted).

Digest version 1.7.0 adds the optional `display_name` of a run entry, written only for a named run with a non-empty name. On read it goes through `domain.NormalizeDisplayName`; absent, blank, `null` or non-text is no name and never invalidates the file. The key is ignored on the unattributable bucket. On a duplicate run the winning copy's name is used, also when it has none, so logs (which have no name) win over a named digest.

Exporting one run (`app.ExportSession`) onto a readable digest that already holds that run and at least one other named run replaces only that run and its findings, keeps the rest (names, bucket, other findings) and writes the whole file in the current digest version; it needs `Overwrite`, and `ExportResult.OtherRuns` counts the kept runs. Every other existing target is replaced as a whole.

## Status reason codes

- **Value.** `domain.StatusReasonCodes` (on `InvocationEndFields` and `Invocation`) is either unknown (the zero value) or known: distinct codes in the `area.problem[.detail]` format, plus badly formatted values kept as written or, from a digest, only counted. Known with neither is "without a code". `ParseStatusReasonCodes` reads the raw field: absent, `null` and `[]` are without a code; any other non-list value is one badly formatted value.
- **Tying to the status** (`logread/status_reason_codes.go`). The source is the innermost JSON object with a text `status_code` around the last quoted `status_code` mention in the response text, the way the loggers take the status. Its status must equal the logged one. Every doubt (no response or status, no mention, broken JSON, different status) is unknown, never "without a code". No finding is raised and no other response text is kept.
- **Run model.** The last `invocation_end` of an instance supplies the codes with the status; unknown there is not filled from an earlier end. An open invocation also has the zero value, so check `State` before reading it as unknown.
- **Figures.** `analysis.Price` builds `domain.StatusReasonFigures` per run and across runs (`status_reason_figures.go`), so repricing updates them. A return is a closed subagent invocation. Every level of a code's path counts a return once, so costs of different reasons overlap.
- **Per-status counts** (`analysis/views_status.go`). Every group of `RunReport.ByStatus` (run and per agent type) has `StatusGroup.Reasons` (`domain.StatusReasonCounts`); it is zero in the status splits of the reason figures, and not exported in the report JSON. Counts are dispatches: each distinct full code once (no parent levels, so one dispatch can count under several codes), `Malformed` once per dispatch with any badly formatted value (in addition to its codes), `Unknown` when the codes are unknown (including returns without a status). A return without a code and an open dispatch count nowhere. `Codes` is ordered by code; the By status screen (`tui/screens/status_reasons.go`) reorders by count and draws the lines.
- **Digest 1.6.0** (`digest/reason_codes.go`). Invocation entries carry `status_reason_codes` (omitted when unknown or open, `[]` when known and none) and `malformed_reason_codes` (a number, omitted when 0). The text of a badly formatted value is never written. A missing or wrongly typed value reads as unknown and never invalidates the digest; this is decided by the key, not the version.
- **Report JSON** (`cli/json_status_reasons.go`). Added keys only, `schema_version` stays `"1"`: `status_reason_codes` per dispatch and timeline entry (`null` when open) and `status_reasons` per run object (also `unattributable`) and on `across_runs`. Lists are never null. `total` output is unchanged.

## Synthetic entries (not model calls)

Claude Code writes assistant messages of its own after a failed API call, with the model `<synthetic>` (`domain.ModelID.IsSynthetic`) and no tokens. They never count as calls.

- `logread` does not hand on a `usage_record` with this model and raises no finding about its content.
- A `turn` or `invocation_end` with this model keeps status, reason codes, role and times. Without tokens it adds no usage; with tokens (a session sum) the usage is kept without a model (`analysis/aggregate_synthetic.go`). The invocation's model is then that of the instance's last real `usage_record`, else empty.
- The Claude Code transcript reader leaves such messages out of `AssistantIDs`, so the transcript check does not expect a usage record for them.

## Field inventory

| Field | Decision | Reason |
|---|---|---|
| `status_reason_codes` in the `invocation_end.response` text | read | The only part of the response that is kept; read with the status, as above. |
| `compaction.phase` (1.5.0) | read | Drives pairing; unknown values decode as no phase. |
| Compaction written to the stream of the compacted actor (1.5.0) | relied on | Per-stream pairing and actor attribution use the stream the event came from. |
| `usage_record.source` value `otel` (1.4.0) | read | `source` is already carried verbatim as a forensic string; the new value needs no handling. |
| Unattributed stream `00_unattributed_events.jsonl` (1.4.0) | read | Read as `StreamUnattributed`; its usage records form the unattributable bucket. |
| `invocation_start.spawn_call_id` (1.4.0) | ignored | No current analysis links a dispatch to its spawning tool call; add it to the decoder when one does. |
