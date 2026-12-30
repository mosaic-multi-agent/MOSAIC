# LogAnalyzer Guide

How to start `mosaic-log-analyzer`, read its views, share runs and configure its pricing and analysis settings.

This guide is for **users of the log analyzer**. The tool reads the logs MOSAIC's logging hook writes (`OrchestrationLogs/`) and reports token usage, estimated cost, context size, compactions and cache behaviour per run.

---

## At a Glance

| Concept | Summary |
|---------|---------|
| **Start it** | Run `mosaic-log-analyzer` in your project folder for the interactive TUI. It loads `OrchestrationLogs/` and the `*.digest.json` files in that folder |
| **Share a run without its content** | `mosaic-log-analyzer export --out run.digest.json`, or `e` in the TUI; see [Sharing Runs](#sharing-runs-without-content) |
| **Compare many runs** | Select runs with `space` for [Across runs](#across-runs-and-run-selection), or make [run groups](#run-groups-and-group-comparison) with `g` and compare them |
| **Data for a spreadsheet** | `x` in the TUI writes one row per dispatch; see [CSV Export](#csv-export) |
| **Readable run names** | A [display name](#display-names), set when a run is exported |
| **Two config levels** | Global (your user config folder, all projects) and project (`MosaicLogAnalyzer/config/` under the folder you start the tool from) |
| **Two config files per level** | `pricing.yaml` (model prices) and `analysis.yaml` (analysis settings) |
| **Where are they?** | `mosaic-log-analyzer pricing path` and `mosaic-log-analyzer settings path`; the TUI help overlay lists them too |
| **Missing usage on VS Code GHCP Local** | `mosaic-log-analyzer ingest-otel <otel-file> --run <run-id>`. The other harnesses need no recovery |
| **Transcript format changed** | A finding on a GHCP CLI run whose transcript has assistant turns but no usage: the run's usage and cost are incomplete |
| **Currency** | One `currency` key (`USD` or `EUR`) in the pricing file; no conversion |

---

## Starting the Tool

Without a path the tool loads two things from the current directory: the `OrchestrationLogs/` folder and every `*.digest.json` file lying directly in the directory, and merges their runs (see [Sharing Runs](#sharing-runs-without-content)). With digests but no `OrchestrationLogs/` folder, they open without a prompt. The source prompt appears only when neither exists. `export` without a path reads the same default sources. To open something else, use `--path` or press `s` on the runs list. A source can be:

- an `OrchestrationLogs/` folder,
- a single run folder,
- a `.digest.json` file, or a folder of digests.

Output sent to a pipe or file skips the TUI; `--tui` forces it.

### CLI commands

| Command | What it does |
|---------|--------------|
| `report` | Full report of the source, as text or with `--format json` |
| `total --run <run-id>` | The total of one run as JSON. Reads logs, not digests |
| `export --out <file>.digest.json` | Writes a [digest](#sharing-runs-without-content); `--run <run-id>` for one run, `--name <text>` for its [display name](#display-names) (needs `--run`), `--force` to replace a file, or to update one run in a digest that holds several |
| `ingest-otel` | [Recovers usage on VS Code GHCP Local](#token-usage-on-vs-code-ghcp-local) |
| `pricing path`, `settings path` | Prints the [configuration files](#where-the-files-live) |

Every command takes `--path`.

`report --format json` also carries the [status reason codes](#status-reason-codes), as added keys:

- `status_reason_codes` on every dispatch and timeline entry: `known`, `codes`, `malformed` (badly formatted values) and `malformed_count`. It is `null` for an open invocation. `known: false` means the codes are unknown; `known: true` with no codes and a count of 0 is a return without a code.
- `status_reasons` on every run (also the `unattributable` one) and on `across_runs`: `returns`, the `tree` (each level with `code`, `runs`, `returns`, `by_status`, `reported_by`, `reported_on_models`, `likely_rework` and `children`), `without_code`, `malformed`, `unknown`, and the flags `reporters_are_not_the_source`, `costs_overlap` and `likely_rework_heuristic`, which are always `true`.

A run with a [display name](#display-names) also has `display_name` beside `run_id` in the JSON report.

The output of `total` is unchanged.

### The runs list

The first screen lists the runs of the source with their start, cost, invocations, duration and findings. `enter` opens a run. Its other keys:

| Key | Action |
|-----|--------|
| `o` | Cycle the sort order (by name, a run sorts by the text it shows) |
| `space` / `u` | [Select or unselect](#across-runs-and-run-selection) the highlighted run / clear the selection |
| `m`, then `c` | Mark two runs (A, then B) and compare them by agent type: invocations, tokens, cost and peak context, with the change from A to B |
| `a` | [Across-runs view](#across-runs-and-run-selection) over the selected runs, or all without a selection |
| `g` | Open the [run groups](#run-groups-and-group-comparison) |
| `e` / `E` | Export the highlighted run / all runs as a digest |
| `x` | [Export the selected runs, or all, as CSV](#csv-export) |
| `f` | Open the [findings overlay](#findings-overlay-and-export) |
| `p` | Enter model prices |
| `s` | Choose another log source |

Each row shows the run's [display name](#display-names), or its run ID without one, when it started (`started`), its cost, invocations, duration and markers. The start is shown as date and time to the minute in your local time zone, for example `2026-11-12 18:50`. It comes from the timestamp in the run ID or, for a run named otherwise, from the start of the run's timeline; a digest-opened run is shown the same way. When neither is known the column shows `—`. The head below shows its period in UTC, so near midnight a run's local start date can differ from the dates in the period.

On a narrow terminal columns are dropped in this order: markers, duration, invocations, started. The run name and the cost always stay; the run column keeps the width of a full run ID.

#### The head of the runs list

Above the table, three lines sum up the runs:

```
All runs  12 runs (2 in progress) · Jan 3 – Jan 9 · total $41.20 · 5.2M tokens
Per run   cost  avg $3.43 · median $2.90 · p90 $7.10   (over 9 of 12 runs)
          time  avg 14m 20s · median 11m 05s   (over 10 of 12 runs)
```

- **All runs** shows the number of runs (and how many are still in progress), the period they cover, the total cost and the total tokens. On a narrow terminal the period is dropped first.
- **Per run** shows what one run typically costs and how long it lasts. The **average** is the sum divided by the number of runs counted. The **median** is the middle value of the runs sorted by size; with an even number of runs it is the mean of the two middle values. The **p90** is the value that 90 % of the runs stay at or below (nearest rank: the run at position 0.9 times the count, rounded up). It is shown only with at least 10 priced runs.

Which runs count:

- A run still in progress counts in the run total and the period, but not in the cost and time statistics.
- A run with a model that has no price is left out of the cost statistics. A run without a timeline is left out of the time statistics.
- Usage that cannot be attributed to a run never counts in the statistics.
- When a statistic covers fewer runs than the list has, the note `(over X of Y runs)` says how many it covers. With no run to count, the line reads `no priced runs` or `no timed runs`.

#### Findings overlay and export

Press `f` on the runs list, or inside a run, to see what the log analysis found. The overlay shows one row per kind of finding: its severity (`warning` or `info`), how many findings of that kind exist, the kind, and an explanation of what it means and what it does to the figures. On the runs list the rows also say `in N runs`, the number of runs the kind occurs in.

- **Scope:** on the runs list the overlay covers every finding of the source. Inside a run it covers only that run's findings.
- **Order:** warnings before infos, then the larger count first, then the kind name.
- **Keys:** `up`/`down` scroll, `e` exports, `f` or `esc` closes. While the overlay is open it takes all keys.

`e` asks for a file name and writes the findings the overlay shows, so the file holds exactly the counted findings. The file name is pre-filled with `findings.json` on the runs list and `findings-<run>.json` inside a run. It must end in `.json` but not in `.digest.json`. A file that already exists is replaced only after you confirm.

The file has a `counts` object (findings per kind) and a `findings` list. Every finding has `kind`, `severity`, `path`, `line`, `run_id`, `actor` and `detail`; none is left out when empty. A finding of a run with a [display name](#display-names) also has `display_name`. Findings that come from a digest have an empty `detail`, because a digest does not keep it.

##### Finding kinds

| Kind | What it means |
|------|---------------|
| `malformed_line` | a log line is not valid JSON; it is skipped, so its event is missing from the figures |
| `truncated_line` | the last line of a log file was cut off mid-write; it is skipped, so its event is missing from the figures |
| `unreadable_file` | a log file could not be read; none of its events are in the figures |
| `unknown_schema_version` | a log line uses a schema version this tool does not know; it is skipped, so its event is missing from the figures |
| `unrecognised_harness` | an event comes from a harness this tool does not recognise; it is skipped, so its event is missing from the figures |
| `missing_token_usage` | a model call has no token usage; it counts as zero tokens and its cost is incomplete |
| `missing_model` | a model call names no model; its cost cannot be priced and is left out of the totals |
| `unidentified_event` | an event could not be tied to an agent or dispatch; it is counted in the totals but not attributed |
| `unrecognised_folder` | a folder in the log directory is not a run or actor folder; it is ignored |
| `missing_event_file` | a run or actor folder has no event file; nothing is read from it, so its figures are missing |
| `invalid_pricing_entry` | a pricing entry is invalid; it is ignored, so the models it covers may be unpriced |
| `invalid_settings_entry` | a settings entry is invalid; it is ignored and the default applies |
| `cross_stream_record` | the same usage record appeared in two actors' logs; counted once, for the first actor read |
| `invalid_cache_tier_split` | cache-write tokens split across tiers do not add up; the figures use the assumed tier for them |
| `assumed_cache_write_duration_missing` | a provider has no usable assumed cache-write duration; cache writes logged without a duration cannot be priced at its duration rates |
| `old_form_cache_write_price` | a price entry uses `cache_write_5m` and `cache_write_1h` although its provider has own durations; costs and labels are unchanged |
| `undeclared_cache_write_duration` | a price entry has rates for durations its provider does not state; those rates are ignored |
| `missing_cache_write_rate` | a price entry has no rate for a cache-write duration that was used; those cache writes are unpriced and the cost is partial |
| `compaction_mismatch` | a context compaction does not match the surrounding token counts; the context growth figures may be off |
| `invalid_digest` | a digest file is not valid; it is ignored, so its runs are missing from the report |
| `unsupported_digest_version` | a digest file has a version this tool does not support; it is ignored, so its runs are missing |
| `duplicate_run` | the same run was found more than once (logs and digest); it is counted once |
| `transcript_format_changed` | the transcript format differs from what this tool expects; transcript-based figures may be incomplete |
| `pricing_currency_mismatch` | a pricing entry uses a different currency than the rest; its amounts are not converted, so totals may mix currencies |
| `instance_type_mismatch` | an agent instance reports different agent types in different places; the figures use the first one seen |
| `unresolved_invocation` | an invocation could not be tied to a dispatch; it is counted but not attributed to one |
| `overlapping_invocation_start` | an invocation started while another of the same agent was still open; the overlap may blur per-invocation figures |
| `dispatch_without_invocation` | a dispatch has no matching invocation; it counts as a dispatch with no recorded work |
| `transcript_capture_gap` | part of an agent's transcript was not captured; its usage and cost may be incomplete |
| `instance_prompt_mismatch` | an agent instance received a prompt that differs from its dispatch; the figures are kept but may be mis-attributed |

The `report` command lists the same findings; new kinds appear there as additional entries.

---

## What the Views Show

A run has seven views, on keys `1` to `7`. Press `?` on any screen for its keys and a **Columns** group with one sentence per column; views with several tables have one group per table. `o` sorts a table and `esc` goes back.

| Key | View | Shows |
|-----|------|-------|
| `1` | **Dispatches** | Every dispatched instance with its status, cost, tokens, duration, peak context, cache figures and flags |
| `2` | **Overview** | Cost split, token categories, models, outcomes, wall time, waits and the cache block. `v` switches between the visual and the figures-only version |
| `3` | **By type** | Cost and context per agent type, including repeated dispatches and likely rework (a heuristic). `enter` lists a type's dispatches |
| `4` | **By status** | Dispatches and cost per returned status code, with the [reason codes counted under each status](#codes-on-by-status). `v` switches to the [reasons for the statuses](#the-reasons-page) |
| `5` | **Tools** | Tool use and [context growth](#context-growth-per-tool). `u` marks a tool as user-interaction tool |
| `6` | **Timeline** | [Lanes per actor](#timeline). `v` switches between Gantt and list, `g` groups the lanes by agent type |
| `7` | **Context** | [Context size per agent](#context) and compactions |

### Session screen

Press `enter` on a row of Dispatches, of a By type drill-down, or of Context to open the Session screen of that actor (the orchestrator or one dispatched instance). It shows:

- the **head**: who the actor is, its model, status and totals, and a **cost split** of what its calls cost. A `Reason codes:` line under the status shows the [reasons](#status-reason-codes) the instance gave, wrapped in full; the orchestrator has none,
- the **findings** about the actor, as measured facts,
- the **per-call table**: for each API call its time, model, kind (main or compaction), context, tokens, cost, the **requested tools**, and the **result growth** after the call (the tool result only, see below), with notes for the first write, compactions and rewrites,
- the **actor's tools**: the tools it used with their figures and growth.

The requested tools show `not provided` when the log does not record them (see below).

### Status reason codes

A status says what happened; the reason codes an agent returns with it say why, for example `tests.false_green` with `COMPLETED_NEEDS_ACTION`. A code is a path of two or more levels, from general to specific. Which codes exist is up to your project's agent instructions; the analyzer needs no list of them.

#### Codes of one return

The codes of a single dispatch are shown in two places: the `Reason codes:` line of its [Session screen](#session-screen), wrapped in full, and the detail lines under the [Timeline](#timeline) chart, cut to the width. The tables of dispatches and the Timeline list do not show them.

| Text | Meaning |
|------|---------|
| `tests.false_green, tests.missing_case` | The codes the instance returned |
| `badly formatted: "tests", "7"` | Values that are not in the code format, as written. Both kinds can appear, codes first, separated by `; ` |
| `2 badly formatted` | The same, from a digest, which keeps only their number |
| `codes unknown` | It cannot be told what the return carried (see below) |
| (empty) | The return was read and had no code, or the invocation is still open |

**Codes are unknown** when the logs do not give a readable answer object for the logged status: no response was logged, it has no status, its JSON is broken, or the last status named in it differs from the logged one. Runs opened from a digest written by an earlier version are unknown too. Unknown is not the same as "without a code".

#### Codes on By status

On By status (`4`), the lines under a status row count the reason codes of the dispatches with that status. They appear in the `Run` table (all dispatches of the run) and in the table of every agent type:

```text
  COMPLETED_NEEDS_ACTION       3  ...
       2  tests.false_green
       1  plan.unclear
       1  (badly formatted)
       1  (codes unknown)
```

| Line | Meaning |
|------|---------|
| number and code | How many dispatches with the status reported the code. A dispatch with several codes counts under each, so the numbers can add up to more than the dispatches of the status |
| `(badly formatted)` | How many dispatches reported at least one code in the wrong format. Such a dispatch also counts under its well-formed codes |
| `(codes unknown)` | How many dispatches returned with codes that cannot be told (see above) |

Codes are listed most frequent first, equal numbers by name, then `(badly formatted)` and `(codes unknown)`. A problem line is left out when its number is 0, and a status with nothing to count has no extra line. Dispatches that are still open are not counted. A long code continues on further lines. `o` sorts the status rows, and each row keeps its lines.

To see which codes a single dispatch returned, open its Session screen from Dispatches or a By type drill-down, or select it on the Timeline chart.

#### The reasons page

Press `v` on By status (`4`) for the run, or on Across runs (`a`) for the [runs it covers](#across-runs-and-run-selection), and `v` again to go back.

| Key | Action on the reasons page |
|-----|----------------------------|
| `up`/`down`, `k`/`j` | Select a level of the tree; past the last one, scroll the rest of the page |
| `enter` | Open the detail of the selected level |
| `o` | Cycle the sort order: returns, cost, likely rework cost, name. Children stay under their parent |
| `v` | Back to the status tables or across-runs tables |
| `esc`, `q` | From the detail, back to the tree; from the tree, leave the view |

The tree has these columns. Each level is indented under the level above it.

| Column | Meaning |
|--------|---------|
| `reason` | One level of a code |
| `returns` | Returns that gave a reason at or below this level |
| `runs` | Across runs only: how many runs had such a return |
| `cost` | What the invocations that returned the reason cost (**cost of the returns**) |
| `likely rework cost` | What the likely rework that followed those returns cost |
| `flags` | Incomplete figures, such as missing usage or an unpriced model |

On a narrow terminal `flags` is dropped first, then `likely rework cost`.

**How to read the tree:**

- A **return** is a subagent invocation that has ended. A level includes everything below it and counts an invocation once, so `tests` can be smaller than the sum of its children. A level can also have returns of its own.
- **Costs overlap.** An invocation counts in full under each of its reasons, so costs can add up to more than the total.
- **Cost of the returns** is what it cost to find and report the problem: the invocations that gave the reason. **Likely rework cost** is what was probably spent because of it afterwards: the later dispatches counted as [likely rework](#what-the-views-show) whose cause is one of those returns. The causes are the previous dispatch of the same agent type when it did not end `SUCCESS`, and the latest finished dispatch before the rework when it ended `COMPLETED_NEEDS_ACTION`. It is a heuristic, because the logs do not record the workflow step of a dispatch.
- **The agent types and models are the reporters:** those that returned the code, not those whose work was wrong. A code such as `tests.false_green` is typically reported by the reviewer of the tests, not by their author.

`enter` shows one level: its returns, runs (across runs), cost and likely rework cost, then `Statuses`, `Reported by agent type` and `Reported on model` (which counts requests).

Below the tree, each part appears only when it has something to count:

- **Returns without a code**, by status and by agent type. The agent may have had no codes defined, none may have applied, or it forgot; the logs do not tell which.
- **Badly formatted codes**: each value as written with its number of returns. They stay outside the tree. A return with both good and bad values is in the tree and here. Values from a digest are counted as `kept only as a number`.
- **Returns with unknown codes**, across runs with the number of runs that have them.

When no return has a code, a line says so instead of the tree and the returns without a code; badly formatted and unknown returns are still listed.

### Context growth per tool

The Tools view, the Session screen and the JSON report (`report`, additive `context_growth` object per tool with `samples`, `average_tokens`, `min_tokens`, `max_tokens`, `negative`, `not_measurable`) show how much the context grew after a tool was called. What it means:

- It is **measured on single-tool calls only**: an API call that requested exactly one tool, followed by the actor's next main call **in the same session** with no compaction and no user turn in between. A call that requested several tools cannot say which tool added what, so it is not a sample.
- It is **the tokens the tool's result adds to the context**, read as the difference between the two calls' contexts. It covers the **tool result only**: the tool input is counted in the calling call's output tokens, not in the growth. The columns are titled "result growth". It is **not a cost split of the run**: output of the model and everything else that changes the context between the two calls is part of the difference, and the sum over tools does not equal the run's cost or context.
- **Samples** are the calls that were measured. **Negative growth** counts samples where the context shrank (for example after a compaction) and **not measurable** counts calls whose growth could not be determined; both are left out of the average, minimum and maximum, and shown as counts so you can judge how many calls the figures rest on. With no sample the figures are empty.
- The tools each call requested are logged on every harness. **VS Code GHCP Local needs OpenTelemetry content capture** for it; without it the requested tools are `not provided` and no growth is measured. See [Token Usage on VS Code GHCP Local](#token-usage-on-vs-code-ghcp-local).

### Cache hit

The "cache hit" figure (Overview "Cache hit ratio", and the `cache hit` column of Dispatches and By type) says **how much of what could have been read from the cache actually was**. For each qualifying main call it divides the call's cache reads by the context of the previous call, and the reads are capped at that context; the figure sums this over the scope. The previous call's context is what a perfect cache would have served, so a figure of **100 %** means perfect caching.

These calls are **excluded**: the first call of a session, a call right after a compaction, a call whose model differs from the previous call's, and calls with no usable previous context. A cache that expired during a pause is **not** excluded: that call reads little and counts as a miss.

### Timeline

The Timeline draws one lane per actor. Two kinds of time are shaded, each with its own shade and a legend under the chart that names them:

| Shade | Meaning |
|-------|---------|
| `waiting on the user` | An actor waited for the user (for example for an answer to a question) |
| `between sessions` | Time between two sessions of the run in which nobody worked |

Compaction markers (logged and detected) are in the legend as well. Idle stretches **longer than 10 minutes** with nobody working (a wait on the user, or time between sessions) are collapsed: the chart does not give them their full width but marks them with their length, so a long break does not squeeze the working time into a sliver.

The [reason codes](#status-reason-codes) of a return appear in the detail strip of the selected invocation as a `Reason codes:` line, cut to the width.

### Context

The Context view shows how large each agent's context was over the run, with a compaction column group (logged, harness, detected only, unapplied, cost). Figures:

- **Peak context**, **Final context** and **First write context** (marked `*`, a heuristic) per actor. The first write is taken **per session**: an actor with several sessions shows one figure per session, separated by a slash. The orchestrator has none.
- The cache figures' **unread cache writes** (writes after which nothing was read) count the last call of **every session** of an actor.
- Only **main calls** (the agent's own conversation steps) are used for context figures. Compaction calls and harness helper calls still count for usage and cost, but not for context size.
- Every context size falls into a band, always named as text next to the figure:

| Band label | Range |
|------------|-------|
| `optimal` | below 250,000 tokens |
| `above optimal` | 250,000 to below 350,000 |
| `degraded` | 350,000 and above |

The context curve on the Session screen draws one guide per band.

### Compactions

A compaction replaces a long context with a shorter one. The Context view and the Session screen count three kinds per actor:

| Kind | Meaning |
|------|---------|
| **logged** | The harness hook wrote a `compaction` event to the MOSAIC log |
| **harness (OTel)** | No hook event, but the context drops and OTel compaction calls (API requests that summarise the context) sit around the drop. This is how compactions on VS Code GHCP Local are recognised |
| **detected only** | A context drop with no logged compaction and no compaction calls |

A drop counts as detected when the context falls by at least `detected_compaction.drop_percent` (default 30) between two consecutive calls of the **same session**; a context that is smaller in a new session is no compaction, and the first call of a session is never a detection. See [Settings](#analysis-settings-analysisyaml).

Each harness compaction line shows the context before and after, the number of compaction calls it took and their cost. Two more lines can follow:

- **Unapplied compaction calls**: count and cost of compaction calls whose result no context drop shows (the harness requested a summary but did not apply it).
- **Compaction calls in total**: count and cost of all compaction calls. This cost is already part of the actor's spend.

Where a logged compaction and a context drop disagree (no drop near a logged compaction, or no logged compaction near a drop), the run shows a data-quality finding.

### Cold rewrites

The Overview "Cache" block shows `Context rewrites` for the run and `Orchestrator rewrites` for the orchestrator alone, for example `3 (model changed 1, cold 1, partial 1)`, with the tokens rewritten, the cost and the extra cost. A call is a rewrite when it writes at least half of the previous call's context to the cache and reads less than half of it from the cache. The drill-down labels each rewrite with its cause:

| Label | Cause |
|-------|-------|
| `model changed` | The model differs from the previous call's model, so the cache did not carry over |
| `cold after N min idle` (or `cold after <1 min idle`) | Nothing was read from the cache. N is the **pause**: the minutes between this call's start and the previous call's start |
| `partial rewrite` | Part of the context was read, the rest written again |

**Extra cost** is what the cache writes cost over reading the same tokens at the cache-read rate. It is unpriced when the model has no price.

### Hidden columns

When a table does not fit the terminal width, it drops its lowest-priority columns and marks the header with `+N >` (`+N` and an arrow; the arrow is `>` in ASCII mode), where N is the number of hidden columns. Widen the terminal to see more. The Session screen shows the fields of an actor in full, so nothing is lost to the width.

---

## Comparing Many Runs

### Across runs and run selection

Across runs (`a` on the runs list) shows each run's cost, and each agent type summed over the runs with its per-run averages. `v` switches to the [reasons page](#the-reasons-page).

**Selecting runs.** `space` selects or unselects the highlighted run, and `u` clears the selection. A selected run is marked `*` in the `compare` column and the header says `N selected`. Any number of runs can be selected. The selection is independent of the two comparison marks (`m`). It lasts until a source is loaded again.

**Coverage.** With a selection, Across runs and its reasons page cover only the selected runs, and the header says for example `3 of 12 runs`. Without one they cover all named runs (`12 runs`). The unattributable usage is never included. The runs list itself and its head always cover all runs.

**Status outcomes.** Below the row of each agent type, Across runs lists how its dispatches ended:

```text
    SUCCESS 9 (75%), COMPLETED_NEEDS_ACTION 3 (25%), no status 1, open 1
```

- Each returned status has its number of dispatches and a percentage.
- **The base of the percentages is the dispatches that returned a status.** `no status` (ended without one) and `open` (not ended) are not part of it, and appear only when not 0.
- A type that returned no status shows `status —` instead of percentages.
- Percentages are whole numbers, rounded half up; a share above 0 and below 1 % reads `<1%`.

### Run groups and group comparison

A **group** is a named set of runs, for example all runs made with one version of your agent instructions. Press `g` on the runs list to open the groups screen.

| Key | Action on the groups screen |
|-----|-----------------------------|
| `n` | New group from the runs selected on the runs list |
| `a` | Add the selected runs to the highlighted group |
| `r` | Rename the highlighted group |
| `d` | Delete the group (asks `y`/`n`); in the member list, remove the run |
| `enter` | Show the members of the group |
| `space` | Choose or unchoose the group for a comparison (marked `*`) |
| `c` | Compare the chosen groups, or all groups when none is chosen |
| `esc`, `q` | From the members to the groups, then to the runs list |

A run can be in several groups. A group name is trimmed to one line and must differ from the other names (upper and lower case count). **Groups are not saved:** they live while the tool is open and **are cleared when a source is loaded**, including loading the same source again. To keep the result, [export it as CSV](#csv-export).

A comparison needs at least two groups. It has one column per group, headed by the group's number and name. When not all columns fit, `left`/`right` (or `h`/`l`) move through them and the page states which are shown, for example `groups 1-3 of 6`. `?` lists the full group names. There are three pages:

1. **Overview:** one row per agent type found in any group. A cell holds the `SUCCESS` percentage and the number of dispatches. `enter` opens the type.
2. **Detail** of one agent type. `v` opens the reason codes; `esc` returns to the overview.
3. **Reason codes** of the type. `v` or `esc` returns to the detail.

**The detail page** shows per group:

- **Size:** the runs that hold the type out of the group's runs (`3 of 5`), the dispatches and, when there are any, the runs still in progress.
- **Returned statuses:** number and percentage of each status, on the same base as above, then `no status` and `open`. Below each status is its **spread among runs**: `lowest/median/highest n=K`, the share of the status in each single run. `K` is the number of runs in which the type returned at least one status; such a run without this status counts as 0 %. A wide spread means the group figure rests on runs that differ a lot.
- **Tokens and cost:** total, average per run and average per dispatch. The token average divides by the runs that hold the type; the cost average covers the runs with a known cost and is marked incomplete when a run is left out.
- **Likely rework:** the amount, and its share of the subagent cost of the whole group (all agent types). It is an **estimate** from a [heuristic](#the-reasons-page), because the logs do not record the workflow step of a dispatch.
- **Models** used.

**The reason-code page** lists the [reason codes](#status-reason-codes) level by level, each with one line per status. A cell holds the number of returns and their percentage.

- **The base of the percentages** is the returns of the type in the group **with known codes, including those without a code**. The page also counts, per group, the returns without a code, with badly formatted codes and with unknown codes. A return without a status counts as unknown.
- **The percentages can add up to more than 100 %,** because one return can have several codes.

**Missing and incomplete figures:**

| Shown | Meaning |
|-------|---------|
| `missing` | The group has no dispatch of the agent type |
| `—` (`-` in ASCII mode) | The figure is not known or cannot be computed, for example a percentage with a base of 0, or the rework share when the group's cost or the rework cost is not known |
| `0%` | A real zero: there is a base, and none of it matched |
| `unknown` (reason-code page) | None of the group's returns of the type has known codes |
| `(partial)` and the other incomplete marks | The cost or share rests on incomplete figures, such as an unpriced model or missing usage |

---

## CSV Export

`x` writes the dispatch figures as a CSV file for a spreadsheet. It is available in the TUI only, on the runs list and Across runs (the selected runs, or all without a selection) and on every page of the group comparison (the compared groups). The suggested file name is `runs.csv` or `groups.csv`; it must end in `.csv`. An existing file is replaced only after you confirm.

The file has **one row per subagent dispatch**, open ones included, under a header row. For groups the rows are written once per group, so a run in two groups appears twice.

| Column | Content | Empty when |
|--------|---------|------------|
| `run_id` | Run ID | never |
| `display_name` | [Display name](#display-names) | the run has none |
| `group` | Group name | exported without groups |
| `agent_type` | Agent type | unknown |
| `instance` | Instance ID | not logged |
| `model` | Models of the dispatch, ascending, joined by `;` | no model known |
| `state` | `open` or `closed` | never |
| `status` | Status code as logged | open, or ended without a status |
| `status_reason_codes` | Codes joined by `;`, see below | open, or codes unknown |
| `start_time_utc` | Start, `YYYY-MM-DD HH:MM:SS` in UTC | unknown |
| `duration_seconds` | Duration in seconds, up to 3 decimals | unknown |
| `cost` | Amount | no known amount |
| `cost_state` | `complete`, `partial` (some usage unpriced), `unpriced` or `no_usage` | never |
| `currency` | `USD` or `EUR` | never |
| `input_tokens`, `cache_read_tokens`, `cache_write_tokens`, `cache_write_5m_tokens`, `cache_write_1h_tokens`, `output_tokens`, `reasoning_tokens` | Token counts | the count is not recorded |

- **Empty and `0` differ:** `0` is a recorded zero, an empty cell means the figure is not there.
- **Reason codes:** an empty cell means the codes are unknown (or the dispatch is open); `none` means the return was read and had no code. Badly formatted values appear only as the word `malformed` after the codes, never as their text.
- The 5-minute and 1-hour columns are parts of `cache_write_tokens`, and `reasoning_tokens` is part of `output_tokens`.
- The format is UTF-8 with a byte order mark, comma separated, with a decimal point. A cell that would start like a spreadsheet formula (`=`, `+`, `-`, `@`) gets a leading `'`.
- **Not in the file:** the orchestrator's own usage, the unattributable usage, prompts, responses, tool input and output, and single calls. So the costs in the file do not add up to the run totals.

---

## Display Names

A run ID such as a timestamp says little. A **display name** is a free text shown for a run wherever the TUI names it: the runs list, Across runs, comparisons, group members, export headings and the header of each run view (name, then run ID). The text report heads a named run `Run: <name> (<run ID>)`, and the JSON report and the findings file add `display_name`. Matching runs, opening them and default file names still use the run ID.

A name is stored in a [digest](#sharing-runs-without-content). **The logs are never changed**, and there is no name file of its own: you set a name when you export a run.

**In the TUI:** press `e` for one run. The prompt has a `Display name:` entry below the file path, pre-filled with the current name; `tab`, `shift+tab`, `up` and `down` switch between them, and `enter` exports. Type a new name to set or change it, and empty the entry to remove it. After the export the TUI shows the new name, keeps it while it is open (also when you load another source), and writes it in later exports.

**On the command line:**

```sh
mosaic-log-analyzer export --out run.digest.json --run <run-id> --name "Baseline, new reviewer"
mosaic-log-analyzer export --out run.digest.json --run <run-id> --name ""   # without a name
```

Without `--name` the digest gets the name the run has in the loaded source, if any. Line breaks and runs of white space in a name become one space.

**Renaming a run in a digest with several runs:** export that run into the same file.

```sh
mosaic-log-analyzer export --path runs.digest.json --out runs.digest.json --run <run-id> --name "New name" --force
```

Only that run changes; the other runs, their names and the unattributable bucket stay. Without `--force` nothing is written and the message says how many other runs the file holds. The TUI asks before it does the same.

**Which name wins:**

- When the same run is found more than once, the name of the copy that is used counts (see [merging](#sharing-runs-without-content)).
- So **logs, which have no name, win over a named digest**: with both loaded, the run shows its run ID. Load the digest on its own to see the name.

---

## Sharing Runs Without Content

A **digest** is a statistics-only copy of runs, so you can share or analyse them elsewhere without their prompts, responses, tool input or tool output.

```sh
mosaic-log-analyzer export --out run.digest.json --run <run-id>
```

Leave out `--run` to export every run; in the TUI, press `e` (one run) or `E` (all runs). The file name must end in `.digest.json`. An existing file is replaced only with `--force` or after you confirm. The exception is exporting one run into a digest that already holds that run together with other runs: that [updates the run and keeps the others](#display-names). Any other existing file is replaced as a whole, so exporting a run into a digest that does not hold it removes the runs it had. To read a digest, open it as a [source](#starting-the-tool): all views work on it.

- **What stays in a digest:** token counts, model and provider names, timestamps, agent types, status codes, status reason codes (badly formatted ones only as a number, never their text), tool names (including MCP server names), run, session and call ids, and [display names](#display-names). Check these are fine to share; **a display name you typed is part of the shared file**.
- **Costs use the reader's prices.** A digest holds tokens, not money, so the same run can show a different cost with a different `pricing.yaml`.
- **Findings** keep their kind but lose their detail text.
- **Digests beside logs are merged.** A digest in a logs folder, or in the working directory on a default start, adds its runs to the list. If a run exists twice, the logs win, then the most recently written digest; a finding reports the discarded copy.

---

## Configuration Levels

Two files exist at two levels:

| Level | Applies to | Pricing file | Settings file |
|-------|-----------|--------------|---------------|
| **Global** | all projects of your user | `pricing.yaml` | `analysis.yaml` |
| **Project** | the folder you start LogAnalyzer from | `MosaicLogAnalyzer/config/pricing.yaml` | `MosaicLogAnalyzer/config/analysis.yaml` |

### Where the files live

The global folder is `MOSAIC/LogAnalyzer` inside your operating system's user config folder:

| OS | Global folder |
|----|---------------|
| Windows | `%AppData%\MOSAIC\LogAnalyzer\` (for example `C:\Users\you\AppData\Roaming\MOSAIC\LogAnalyzer\`) |
| Linux | `$XDG_CONFIG_HOME/MOSAIC/LogAnalyzer/`, or `~/.config/MOSAIC/LogAnalyzer/` when `XDG_CONFIG_HOME` is not set |

If the operating system has no user config folder, the global level is unavailable and only the project level is used.

The project files are relative to the **working directory** LogAnalyzer is started from, for example `<your project>/MosaicLogAnalyzer/config/pricing.yaml`.

Print the exact paths and whether each file exists:

```sh
mosaic-log-analyzer pricing path
mosaic-log-analyzer settings path
```

Output is one `global:` line and one `project:` line, each marked `(exists)` or `(absent)`. The TUI help overlay shows the same four files under "Configuration files".

### Failure files

When LogAnalyzer ends with an unexpected failure (exit code 1, a failure while starting, a TUI that cannot run) or a panic, it writes a failure file named `mosaic-log-analyzer-failure-<UTC time>-<pid>.txt` into the global folder shown above. It holds the time, the tool and its version, the command line, the message and, for a panic, the stack trace. Documented outcomes (exit codes 2 to 5) and successful runs write no file.

- **CLI:** stderr is unchanged except for one last line, `failure report written to <path>`, when the file was written.
- **TUI:** the failure message and the file path are shown. On Windows the program then waits for Enter, so a console that opened just for the run does not vanish. A TUI you quit normally never waits, and neither does one interrupted from outside (for example Ctrl+Break); an analysis error screen you saw and quit still ends with exit code 1 and writes no file.

If the global folder cannot be determined or written, the message is still shown and no file is written.

### How the levels merge

- **Pricing:** entries of both files are combined. When both files price the same provider and model, the **project entry wins**.
- **Settings:** the built-in defaults come first, the global file overrides them, the project file overrides the global file. This applies per setting and, for tool lists, per harness. A harness list you write **replaces** that harness's default list, and an empty list means no tools.

### When files are created

- The **global** files are created with a commented template when LogAnalyzer starts and they are absent. An existing file is never overwritten. If creation fails, a warning is printed and the program continues.
- The **project** files are not created at start. They are created, with the same template ahead of the entry, the first time you save something at project level.
- Reading never creates a file.

### Saving asks for the level

Nothing in the CLI writes configuration. In the TUI, when you enter a missing price or mark a tool as user-interaction tool, LogAnalyzer asks "Save for all projects or for this project only?" (`All projects` = global file, `This project` = project file) and shows both file paths. When the global level is unavailable its option is disabled. Skipping the question saves nothing. The confirmation names the file written.

### Analysis settings (`analysis.yaml`)

All keys are optional; a missing key keeps the default. The template in the file lists every default tool name.

| Key | Meaning |
|-----|---------|
| `write_tools` | Tool names that write file content, per harness |
| `user_interaction_tools` | Tool names that ask the user a question, per harness |
| `detected_compaction.drop_percent` | Context fall (1 to 99 percent) between two calls that counts as a detected compaction. Default 30 |
| `default_cache_write_tier` | Per harness, the cache-write tier that prices cache writes without a tier split, for price entries with `cache_write_5m` and `cache_write_1h`. Default `5m` |

Harness keys are the names as logged: `claude-code`, `ghcp-cli`, `opencode`, `opencode-v2` (experimental), `vscode-ghcp`. Tool names are exact or patterns where `*` matches any run of characters; quote patterns.

```yaml
user_interaction_tools:
  claude-code: [AskUserQuestion, "mcp__contact-user__*"]
default_cache_write_tier:
  claude-code: 1h
detected_compaction:
  drop_percent: 30
```

#### Default cache-write tier

Some harnesses report cache writes without saying whether they used the 5-minute or the 1-hour tier. Those writes are priced with the harness's `default_cache_write_tier` (`5m` or `1h`, default `5m`). Records that carry the split are always priced as reported.

The setting applies only to price entries written with `cache_write_5m` and `cache_write_1h`. Entries with `cache_write_rates` belong to a provider with [its own durations](#providers-with-their-own-cache-write-durations) and use that provider's `assumed_cache_write_duration` instead, whatever the harness. One run can therefore show two assumed durations, for example `5m` for Anthropic and `30m` for OpenAI.

---

## Pricing (`pricing.yaml`)

Requests are priced by provider and model. Each model entry has five rates per million tokens, written as quoted strings (`input`, `cache_read`, `cache_write_5m`, `cache_write_1h`, `output`), and optionally one `long_context` tier with a `threshold`. A provider with [its own durations](#providers-with-their-own-cache-write-durations) states `cache_write_rates` instead of the two cache-write rates. The template at the head of the file shows complete examples. Lookup is strict: a request with a provider is priced only from that provider's section, a request without a provider only from the top-level `models`. A request that matches nothing is unpriced; the TUI then asks for the price. Copilot usage is priced from `github-copilot` entries you maintain yourself: the shipped file has none, so without them Copilot costs stay unpriced.

### The `currency` key

An optional top-level key states the currency of every rate in the file:

```yaml
currency: EUR
```

- Allowed values: `USD` and `EUR`. There is **no conversion**: the rates are shown and summed as stated.
- The **effective currency** of a session is the project file's currency, else the global file's, else `USD`. A file without the key is read in the effective currency.
- **Mismatch rule:** if both files state **different** currencies, the global entries are ignored (except models the project file also prices) and a warning names the ignored models. Fix it by aligning the two `currency` keys.

### Providers with their own cache-write durations

The two keys `cache_write_5m` and `cache_write_1h` fit a provider that bills 5-minute and 1-hour cache writes. They remain the normal form for such a provider, for example Anthropic in the shipped file. State the provider's own durations when it bills others, as OpenAI does with 30 minutes and 12 hours:

```yaml
providers:
  openai:
    cache_write_durations: ["30m", "12h"]
    assumed_cache_write_duration: "30m"
    models:
      example-model:
        input: "2.00"
        cache_read: "0.10"
        cache_write_rates: { 30m: "2.50", 12h: "5.00" }
        output: "10.00"
```

- **`cache_write_durations`** lists the durations the provider bills. A duration is a whole number (no leading zero) followed by `s`, `m`, `h` or `d`.
- **`assumed_cache_write_duration`** is one of them. It prices cache writes logged without a duration, and the report names it as the assumed tier.
- **`cache_write_rates`** gives one rate per duration and replaces `cache_write_5m` and `cache_write_1h`, in the `long_context` block too. An entry that uses both forms is invalid, and so is `cache_write_rates` in the top-level `models`.
- **Two levels:** each of the two provider settings comes from the project file if it states one, else from the global file.
- **Missing prices:** for such a provider the TUI asks one rate per duration.

What stays unpriced, with the cost marked partial:

| Case | Finding |
|------|---------|
| No `assumed_cache_write_duration` (or one that is not in the list): cache writes logged without a duration | `assumed_cache_write_duration_missing`, reported whenever the pricing is loaded |
| Cache writes of a duration the entry has no rate for. This includes writes logged with a 5m/1h split under a provider that bills neither | `missing_cache_write_rate` |

A rate for a duration that the provider does not state is ignored (`undeclared_cache_write_duration`). The other token categories of these requests are still priced. A partial amount is marked in every place that shows a total: `(partial)` in text output, `complete: false` in JSON, and the corresponding mark in the TUI.

#### Rewriting an old entry

The hint `old_form_cache_write_price` appears for an entry that still uses `cache_write_5m` and `cache_write_1h` although its provider states own durations, typically an OpenAI entry in your own file from an earlier version. The entry still prices as before, with the harness's `default_cache_write_tier` and the labels `5m` and `1h`. To rewrite it, replace the two keys by `cache_write_rates`, in the standard rates and in `long_context`. If you used the two keys to hold the 30-minute and 12-hour rates of OpenAI, move the values over as they are:

```yaml
# before
cache_write_5m: "2.50"
cache_write_1h: "5.00"

# after
cache_write_rates: { 30m: "2.50", 12h: "5.00" }
```

---

## Token Usage on VS Code GHCP Local

Only the **VS Code GHCP Local** target needs this. Every other target reads usage from the harness's own session data, with no setup and no recovery. If a GHCP CLI transcript's format changes so that no usage can be read, the run shows a finding instead of a silent zero.

VS Code GHCP Local reports usage through Copilot's OpenTelemetry file export, which the logging hook reads. To set it up:

1. Set the environment variable `COPILOT_OTEL_FILE_EXPORTER_PATH` to the path of a `.jsonl` file. This one variable enables both Copilot's export and MOSAIC's ingest. Do not use the VS Code user setting for the export instead: the hooks cannot read it.
2. Set it at user level (Windows user environment variables; Linux login environment), not in a single shell, and restart VS Code afterwards. VS Code started from the desktop sees only user-level variables.
3. Content capture is optional for usage and only makes the file larger, but it is needed for the tools each call requested, and so for context growth per tool. MOSAIC never copies content to the logs.

The same export also lets the hook:

- record **compaction calls** and other helper calls with their kind (this is how compactions become visible on this target), and
- complete a **failed tool call** with its end event when the harness fires no post-tool hook for it.

### Recovering missing usage

When usage is missing from a run (variable unset, file missing, session crashed, hooks did not see the variable), recover it:

```sh
mosaic-log-analyzer ingest-otel <otel-file> --run <run-id>
```

- `--run` is required; add `--path` when the logs are not in the default `OrchestrationLogs/`.
- Without the file argument, the command uses `COPILOT_OTEL_FILE_EXPORTER_PATH`.
- It ingests the whole file as a final ingest and prints `run <id>: N records written, N finalised as unattributed, N pending`.
- "Usage not fully ingested" in the views means usage of the run is still pending; the recovery ingest resolves it.
- **Unattributed** usage is usage tied to the run but not to an agent.

The OTel file is never modified, and no prompt or response content is copied to the logs.
