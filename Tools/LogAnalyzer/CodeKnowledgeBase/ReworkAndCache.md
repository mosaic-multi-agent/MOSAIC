# Rework, cache and comparison figures

Implemented in `internal/analysis/rework.go`, `cache.go` and `compare.go`; figure types in `internal/domain/views_rework.go`, `views_cache.go` and `views_compare.go`.

## Likely-rework rule

Dispatches of a run are ordered by start time ascending, then instance id; dispatches with no start time come last. A dispatch is a **repeat** when its agent type (the unknown type "" included) has an earlier dispatch in that order. Repeats include planned repeats.

A repeat with a start time is **likely rework** when either holds:

- the previous dispatch of the same type did not end `SUCCESS` (open, closed without a status, or any other status code, compared exactly as logged);
- the most recent other dispatch of any type whose end time is set and at or before the repeat's start ended `COMPLETED_NEEDS_ACTION` (when several share that end time, any one qualifies).

`Dispatch.ReworkCauses` lists every dispatch that made a condition true, from both conditions; among several at the latest end time, only those that ended `COMPLETED_NEEDS_ACTION`. A cause can be open. The status reason figures (`status_reason_figures.go`) put a rework dispatch under each level holding one of its causes, once per level, matched within one run because instance ids repeat between runs. Causes that are open, without a code, badly formatted only or unknown put the cost under no reason. See [SchemaAndCompactions.md](SchemaAndCompactions.md#status-reason-codes).

First dispatches of a type and repeats without a start time are never likely rework. The result is a heuristic: logs do not record the workflow step of a dispatch (`domain.ReworkLimitNote`), and every place that shows it must say so.

## Outcome split

Subagent dispatches only (orchestrator excluded): `Success` = closed with `SUCCESS`; `OtherStatus` = closed with any other non-empty status; `OpenOrNone` = open or closed without a status. The three costs sum to the subagent cost.

## Cache figures

Per dispatch, agent type and run (`CacheFigures`). Write tokens and write cost come from the scope's totals. The hit ratio comes from the scope's actor contexts (`analysis/cache_hit.go`). Net benefit and unread writes come from per-call records (those with a record id):

- hit ratio = sum of cache reads (each capped at the previous call's context) over the sum of previous-call contexts, over qualifying main calls of every actor in scope. A call is skipped when it is the first main call of its session, has no cache-read figure, its previous call is partial or has no positive context, its model differs from the previous call's, or a compaction (logged, detected or a compaction call) lies between the two. A cache expiry after a pause is not excluded and counts as a miss. Perfect caching gives 100 %. The Overview gauge, the dispatch table and the type table use the same figure;

- net benefit per call = (cache read at the input rate - cache read cost) - (cache write cost - cache write tokens at the input rate), each call priced at its own model and tier (`cost.RatesFor`); calls that are unpriced, including those with a cache write that has no rate, are left out and mark the figure incomplete; no contributing call gives NoData, only unpriced calls give Unpriced; negative values are valid;
- unread writes = cache-write tokens and cost of the last call of every session of each actor (`lastPerSession`); the run scope includes the orchestrator's sessions too.

## Run comparison

`analysis.CompareRuns` (reached by the TUI through `app.CompareRuns`) reads only totals, per-type groups and their dispatches, so digest-loaded runs compare. A figure a side lacks is absent. Percent needs both sides present, a non-zero base and (for cost) complete totals; direction is unknown unless both sides are present (and complete for cost). Row order: largest absolute cost change first, then rows without a known cost delta by the present side's cost, ties by type name.

## Group comparison

`analysis.CompareGroups` (`groupcompare.go` with `groupcompare_reasons.go` and `groupcompare_spread.go`, reached through `app.CompareGroups`, which requires two groups) compares any number of `domain.RunGroup`s, computed only from `domain.Report`, so log and digest sources agree. Types are in `domain/views_groupcompare.go`.

- Per group and agent type the figures equal those of `analysis.SelectAcrossRuns` over the group's runs.
- Status shares have the returned statuses as base (`domain.StatusOutcomes`). The spread is lowest, median and highest share over the single runs in which the type returned a status; a covered run without the status counts as 0.
- The rework share is the likely-rework cost of the type over the subagent cost of the whole group; rework marks are those each run carries, never recomputed over a group.
- Reason shares have the returns with known codes (with or without a code) as base; a return counts once per level, so sums can exceed 100 %.

The CSV export (`app/csvexport.go`) writes one row per subagent dispatch, once per group for groups; the bucket and the orchestrator have no rows.
