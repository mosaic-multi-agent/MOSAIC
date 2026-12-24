---
created_by: library-research#1
human_approved: false
---

# Direct stubbing of subagent dispatches (Claude Code; OpenCode)

Researched 2026-12-24. Latest Claude Code in the changelog: 2.1.357 (2026-12-23). Nothing here was run; all findings come from docs, the published type file, and GitHub issues. No run_id was supplied for this dispatch, so none is stamped.

Evidence tags: **[D]** documented (official docs or the official types), **[R]** reported by users (issues, community repos), **[I]** inferred by me.

## Verdict

**Direct stubbing is feasible on Claude Code by documented API. It has not been proven by a run, and it has three conditions.**

A mod (plugin hooks module) can answer the built-in `Agent` tool with its own result, so no subagent starts. The docs state this for built-in tools in general [D]. I found no public code that does it for `Agent` and no run confirming the model-visible behaviour.

The better hook point for this use is `tool.run`, not `tool.call`: it fires after PreToolUse and the permission check, and a PostToolUse hook still sees the supplied result as a success [D].

Conditions:

1. **SubagentStart and SubagentStop will not fire**, because no subagent exists [I]. A logger that relies on them loses those records for stubbed dispatches.
2. **Anthropic can switch installed mods off remotely** (a server-side rollout flag). This has happened to users [D, R].
3. **It fails open.** If the mod does not load, or the hook throws or times out without a `.catch`, the real subagent runs [D].

## Q1. Can a mod answer `Agent` without a subagent?

**Yes [D].** "Answer the call yourself: return an object with a `result` field, without calling `next`, and for a built-in tool, give `result` the shape that tool's own result has ... No permission prompt appears and the tool doesn't run, so the result you return is all Claude learns about what happened."
Source: https://code.claude.com/docs/en/plugins/mods/events.md (current, needs 2.1.287+)

### Result shapes [D]

`ToolCallResult` in the types has three forms:

| Form | Fields | Effect |
|---|---|---|
| Deny | `deny: string` | Model receives the text as an error result |
| Answer | `result`, optional `content`, `context`, `isEnd` | Stands in for the tool's result |
| Error | `isError: true`, `result` | Set by core; reports a tool error |

- "Core validates a hook's answer against the tool's output schema when it has one". A wrong shape counts as a hook failure.
- `content` is honoured "At `tool.run` alone": it is what the model reads in place of `result`. This gives exact control of the model-visible text.
- `context` is extra text the model reads after the result.

Source: https://raw.githubusercontent.com/anthropics/claude-code/main/mods/types/claude-code.d.ts (main branch; may differ from an installed build)

`Agent` output shape, completed variant [D] (https://code.claude.com/docs/en/agent-sdk/typescript.md):

```ts
{
  status: "completed";
  agentId: string;
  agentType?: string;
  content: Array<{ type: "text"; text: string }>;
  resolvedModel?: string;
  totalToolUseCount: number;
  totalDurationMs: number;
  totalTokens: number;
  usage: {
    input_tokens: number; output_tokens: number;
    cache_creation_input_tokens: number | null; cache_read_input_tokens: number | null;
    server_tool_use: { web_search_requests: number; web_fetch_requests: number } | null;
    service_tier: string | null;
    cache_creation: { ephemeral_1h_input_tokens: number; ephemeral_5m_input_tokens: number } | null;
  };
  prompt: string;
}
```

Other variants: `async_launched` (`agentId`, `description`, `prompt`, `outputFile`) and `remote_launched`.

### What the model sees

The result is delivered as the tool result of that `tool_use`. Without `content`, Claude Code formats `result` as it would a real Agent result, which for a real run includes a trailer carrying the agent id and usage [I]. The exact text for a synthetic result needs a run. A follow-up `SendMessage` to an invented `agentId` would find no agent [I].

### Other events

| Event | Suitability |
|---|---|
| `tool.call` | Fires first; can answer; skips non-managed PreToolUse hooks and the permission check [D] |
| `tool.run` | "Fires when a call has been allowed and is about to run"; `{ result, context? }` "answers in its place, a success PostToolUse sees" [D] |
| `agent.spawn` | Can only return `{ model }`/`{ model, agentId }` or `{ deny }`, or rewrite `prompt`/`model`. Cannot supply a reply [D] |
| `agent.report` | Rewrites or consumes the report of a real agent. Does not prevent the run [D] |

`tool.run` and `tool.call` receive the tool arguments as flat fields (`e.prompt`, `e.subagent_type`, `e.description`, `e.run_in_background`), plus `e.tool`, `e.tool_use_id` and, inside a subagent, `e.agentId` [D]. `tool_use_id` is therefore available at the point of answering.

## Q2. Foreground, background, parallel

- The hook answers at the tool level, before anything is launched, so no background task is created and no completion notification can follow [I].
- Returning `status: "completed"` for a call with `run_in_background: true` should give the model the reply immediately [I]. The output schema is a union not tied to the input, but no source confirms that core accepts this pairing.
- Returning `status: "async_launched"` would make the model wait for a notification that never arrives [I]. Real background results "arrive as a completion notification in a later turn" [D] (https://code.claude.com/docs/en/sub-agents.md). Imitating that would need a separately injected message (for example `$.prompt.submit`, which is prefixed as coming from the mod unless `asUser: true`) [D for the API; I for this use].
- Several `Agent` calls in one message: each raises its own event with its own `tool_use_id`, and all tool results go back before the model's next request [I].
- Default: a subagent spawned from the main conversation "starts in the background"; in `claude -p` "Claude can wait for a subagent on its own judgment" [D].

**Settled only by running**: experiment E1 below.

## Q3. Headless, config home, loading, limits

| Topic | Finding |
|---|---|
| `claude -p` | Mod hooks run in `claude -p` and the Agent SDK; nothing is drawn [D, mods overview] |
| Minimum version | 2.1.287 in the terminal. On by default. `CLAUDE_CODE_ENABLE_FUNCTION_HOOKS` is ignored since then [D] |
| Supplying | `--plugin-dir <dir>` [D]; `CLAUDE_CODE_PLUGIN_DIRS` (2.1.280+, `;` separated on Windows, absolute or `~` paths, relative ones skipped) [D]; or marketplace install |
| Separate `CLAUDE_CONFIG_DIR` | All settings and plugins live under it [D]. Nothing says mods behave differently. The flag cache lives in that home's `.claude.json` [R/I] |
| Trust prompt | The trust dialog is never shown in `-p`; settings hooks are used in never-trusted folders [D, permissions page]. The mods troubleshooting page says an interactive user must accept trust for a new directory before mods load; it does not mention `-p`. That `--plugin-dir` mods load in `-p` without trust is [I] |
| Windows | No platform limit stated for user mods (only the built-in charts mod is macOS/Linux) [D] |
| Language | `.ts` is an accepted module extension (also js, mjs, cjs, jsx, mts, cts, tsx); ES module [D] |
| Disabled by | `disableAllHooks`, `--bare`, `--safe-mode`, managed `allowManagedHooksOnly` / `allowManagedModsOnly` [D] |
| Org guard | On Team/Enterprise login or managed settings, the built-in `sec-default` guard restricts user mods, for example `classic.*` hooks do not run and mods cannot run the model's call before it is allowed [D] |

Sources: https://code.claude.com/docs/en/plugins/mods/overview.md , https://code.claude.com/docs/en/plugins/mods/troubleshoot.md , https://code.claude.com/docs/en/plugins/mods/reference.md , https://code.claude.com/docs/en/env-vars.md , https://code.claude.com/docs/en/permissions.md

### Running an external program or reading files [D]

- `$.process.run(argv, { stdin, cwd, env, timeoutMs })` returns `{ exitCode, stdout, stderr, isStdoutTruncated, isStderrTruncated }`. No shell. Default timeout 30 s, max 10 min, 4 MiB per stream. Rejects if the program cannot start or times out.
- `$.fs.read/write/exists/stat/list` (4 MiB per file). `$.env.get('NAME')` (name must be a string literal). `$.http.fetch`.
- The module has no Node.js APIs.
- Time limit: a hook's own time is 40 s on 2.1.339+ (10 s before), not counting time inside `next` or `$` calls other than `$.clock.sleep`. So waiting on an external binary does not consume the budget.

Sources: https://code.claude.com/docs/en/plugins/mods/api.md , reference.md, types file (`ProcessRunInit`)

### The rollout flag (most important operational risk)

- Flag `tengu_plugin_hooks_modules`; client default on; a server value is cached in `.claude.json` and can override it [R].
- Official refusal messages: "the rollout switch served off" and "saved off by an earlier session" [D]. In `-p`, a refused module prints `hooks module not loaded` to stderr [D]. `claude plugin test`, run in a directory without a mod, reports whether mods can load [D].
- Reports: off despite docs on 2.1.288-2.1.295, including in `-p` (#99130, closed as completed 2026-11-29); flipping between launches on 2.1.287; off again for synced plugins from 2026-12-03 on 2.1.335, Windows (#113797, open).
- The debug log line on success is `hooks module <name>@inline loaded (...); events: ...` [D].

Sources: https://github.com/anthropics/claude-code/issues/99130 , https://github.com/anthropics/claude-code/issues/113797 , https://github.com/kagamiurayama/claude-code-roof-mod/issues/1 , https://github.com/notdp/hive/pull/255

## Q4. Classic hooks when the mod answers

| Classic hook | Answer at `tool.call` | Answer at `tool.run` |
|---|---|---|
| PreToolUse, managed settings | Fires (runs before mods) [D] | Fires [D] |
| PreToolUse, user/project/local/plugin | **Does not fire** [D] | Fires (already ran) [D] |
| Permission check | Skipped [D] | Already ran [D] |
| PostToolUse | Probably not [I] | Fires, sees a success [D]; `tool_response` should be the supplied result [I] |
| SubagentStart / SubagentStop | No [I] | No [I] |

Quote: "`PreToolUse` hooks from every other settings file and from plugins' `hooks/hooks.json`: run after the last mod calls `next` ... A mod that answers `tool.call` without calling `next` keeps them from running."
Source: https://code.claude.com/docs/en/plugins/mods/events.md

Issues about `classic.*` events not reaching *modules* (#96831, #100869, #114153) concern mods listening to classic events, not settings-file command hooks. #96831 also reports that settings hooks did fire in `--bg` sessions where modules got nothing.

## Q5. Can classic command hooks do it now?

**No way to supply a successful result without running the tool [D].**

- PreToolUse outputs: `permissionDecision` (allow/deny/ask/defer), `permissionDecisionReason`, `updatedInput`, `additionalContext`. No result field.
- `deny` does stop the subagent, and the model reads `permissionDecisionReason`, but as a blocked call, not as a subagent reply.
- PostToolUse `updatedToolOutput` replaces what Claude sees for built-in tools too; it must match the tool's output shape, else Claude can get the original. The tool has already run. For a background `Agent` call PostToolUse sees only `async_launched` metadata, not the final report.
- `updatedToolOutput` for all tools is reported to date from 2.1.121 (April 2026) [R: https://www.claudeupdates.dev/version/2.1.121 ; a bug that it was not honoured for Bash: #54196].

Recent hook changes seen in the changelog (partial read, 2.1.347-2.1.357 only): 2.1.352 fixed refusals when a managed PreToolUse `updatedInput` had unknown fields; 2.1.354 keeps failed calls as errors when managed PostToolUse rewrites output, and reverted a 2.1.353 SubagentStop change. None adds result substitution. Older changelog entries were not reviewed.

Sources: https://code.claude.com/docs/en/hooks.md , https://code.claude.com/docs/en/changelog.md

## Q6. Stability of mods

**Status:** officially documented, on by default, not labelled experimental on the pages read [D]. Previously early access behind an env var. Young and changing fast; the published types "can describe a newer or older Claude Code version than you run" [D].

**Behaviour changes so far [D]:** env var ignored from 2.1.287; hook budget 10 s to 40 s (2.1.339); matcher rules for UI events changed (2.1.323); several events gained fields or fire points (2.1.299, 2.1.304).

**Known issues (none found about answering `Agent` specifically):**

| Issue | Summary | State when read |
|---|---|---|
| #99130, #113797 | Rollout flag turns mods off | closed / open |
| #113292 (2.1.333) | 10 s budget applied to a mod's own tool; concerns old budget | open |
| #118150 (2.1.336, 2.1.351) | In `-p`, seeded or sync-installed plugins load after the first request (`--plugin-dir` not tested) | open |
| #107988 | Auto mode refuses calls a `tool.call` hook rewrote (rewrite, not answer) | open (title only read) |
| #102008 (2.1.296/299) | Own `tool.call` hook misses agents spawned from a timer | title/snippet only |

Public mods that hook `tool.call` on `Agent` mostly observe: `Eigenwise/eigenwise-toolshed` `plugins/sidequest/hooks/register.tsx` only records and calls `next` (it notes auto mode refused Agent calls whose input a hook changed). The `subagent-tuner` and `token-pilot` files in the leads returned 404, so their claimed behaviour is unconfirmed.

## Q7. `CLAUDE_CODE_DISABLE_BACKGROUND_TASKS=1`

**Still documented [D]:** "remove the `run_in_background` parameter from the Bash, PowerShell, and subagent tools ... Claude Code then also stops moving subagents ... to the background automatically." The subagents page: "Claude waits for subagents to finish before continuing."
Sources: https://code.claude.com/docs/en/env-vars.md , https://code.claude.com/docs/en/sub-agents.md

- Side effects: also disables background Bash, Ctrl+B, background forked skills. MCP tasks and Monitor still run in the background [D].
- Parallel foreground calls from one message all return before the next turn [I].
- Caveats: #69030 reported it ineffective for fork subagents on 2.1.179 (closed as duplicate; current state unverified) [R]. Whether it overrides `background: true` in agent frontmatter is not stated; test it.
- Related: fork mode is on by default; `CLAUDE_CODE_FORK_SUBAGENT=0` turns it off [D].

## Q8. OpenCode (brief)

- **v1:** a plugin or custom tool with the same name as a built-in "takes precedence", so a custom `task` tool replaces the built-in [D, via a docs mirror: https://github.com/mudrii/opencode-docs/blob/main/docs/official/plugins.md ]. Not confirmed for `task` specifically; the replacement must present its own description and schema.
- **v2:** the built-in is named `subagent`. Docs say "A later valid registration overrides the same effective tool name" (plugin `ctx.tool.transform`); they do not explicitly say this covers built-ins [D: https://opencode.ai/docs/custom-tools , https://opencode.ai/v2/docs/tools/ ].
- No `skip`/`result` field on the before-execute hook. Throwing there rejects the call and the model gets the error text (v2.0.29+) [R: https://github.com/anomalyco/opencode/issues/52837 , closed 2026-10-17].

## Minimal example mod (untested)

Built from the documented API and types; not validated. Check with `claude plugin validate <dir>`.

```text
agenttest-stub/
  .claude-plugin/plugin.json    {"name":"agenttest-stub","version":"0.0.1"}
  hooks/hooks.json              {"modules":["./register.ts"]}
  hooks/register.ts
```

```ts
export function register(on) {
  on('tool.run', { tool: 'Agent' }, async ($, e) => {
    const exe = await $.env.get('AGENTTEST_STUB_EXE') // hypothetical variable
    const run = await $.process.run([exe, 'stub'], {
      stdin: JSON.stringify(e),
      timeoutMs: 60000,
    })
    if (run.exitCode !== 0) return { deny: 'stub failed: ' + run.stderr }
    const content = [{ type: 'text', text: run.stdout }]
    return {
      result: {
        status: 'completed',
        agentId: 'stub-' + e.tool_use_id,
        agentType: e.subagent_type,
        prompt: e.prompt,
        content,
        totalToolUseCount: 0,
        totalDurationMs: 0,
        totalTokens: 0,
        usage: {
          input_tokens: 0, output_tokens: 0,
          cache_creation_input_tokens: 0, cache_read_input_tokens: 0,
          server_tool_use: null, service_tier: null, cache_creation: null,
        },
      },
      content, // model reads exactly this (tool.run only)
    }
  }).catch(async ($, e, next) => ({ deny: 'stub hook failed: ' + next.error.kind }))
}
```

The `.catch` makes hook failures refuse the call instead of running a real subagent [D]. It does not help if the module never loads.

## Experiments that would settle the open points

**E1 (core).** Separate `CLAUDE_CONFIG_DIR` on Windows. Settings hooks that append stdin to a file for PreToolUse, PostToolUse, SubagentStart, SubagentStop. Run `claude -p --plugin-dir <mod> --output-format stream-json --verbose --debug-file dbg.log` with a prompt asking for two background `Agent` calls in one message. Check:

1. `dbg.log` shows the module loaded with `tool.run`.
2. No subagent activity and no subagent token usage in the stream.
3. The exact `tool_result` text for each call, and that no schema refusal or "hook skipped" line appears.
4. No later task notification; the run ends normally.
5. Which of the four settings hooks fired, and the PostToolUse `tool_response`.

**E2.** Same with `tool.call` in place of `tool.run`, to confirm the Q4 differences.

**E3 (rollout flag).** In a brand-new config home, run `claude plugin test` and then E1 several times, including with any traffic/telemetry-disabling variables the test tool sets (`CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC` disables flag fetching [D]; its effect on mod loading is unknown).

**E4 (fallback).** With `CLAUDE_CODE_DISABLE_BACKGROUND_TASKS=1`, dispatch two agents in one message, one with `background: true` frontmatter; check both results precede the next assistant message.

## Limits of this research

- The type file is about 1 MB and was read through a summarising fetcher in chunks; quoted doc comments are short excerpts. Confirm against the types Claude Code writes for your installed build.
- Issue states reflect the pages as fetched on 2026-12-24.
