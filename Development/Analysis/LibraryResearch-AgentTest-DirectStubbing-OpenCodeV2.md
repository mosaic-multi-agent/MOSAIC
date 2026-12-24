---
created_by: library-research#2
human_approved: false
---

# Direct subagent stubbing on OpenCode V2

Researched 2026-12-24 against OpenCode **v2.6.7** (tag commit `e78283a2217c8c7501c5b45a4687ab1781f8e8c2`, released 2026-12-22).

## Verdict

**Direct stubbing looks feasible on OpenCode V2.** No child session needs to start.

- The way to do it is **not a hook**. A plugin replaces only the `execute` function of the built-in `subagent` tool, using `ctx.tool.transform` + `editor.update`. Name, description, input schema and output schema stay as they are, so the model sees the same tool.
- Because no native execute runs, no child session is created, no model tokens are spent on the stub, and the plugin decides exactly when and in what order replies arrive.
- V2 subagents are always background since 2.3.0. A real run gives the model a launch acknowledgement as the tool result, then a later `<background-result>` message. The plugin can either return the reply straight as the tool result (simple, but not what a real run looks like) or reproduce both steps with `ctx.session.synthetic`.
- This rests on reading the source and on documentation. **Nothing was run.** The experiment in "What must be run" settles it.
- Nobody was found publishing exactly "replace `subagent` execute without calling the original". Working code that *wraps* it exists.

Evidence labels: **[doc]** official documentation, **[src]** read in v2.6.7 source, **[code]** someone's working code, **[inf]** inferred.

Reading caveat: source files were read through a web fetch tool that summarizes pages and limits verbatim quotes. Short identifiers and control flow are reliable; exact strings and full signatures should be re-checked against a local checkout before being relied on.

## Q1. Status and identity

| Item | Finding | Evidence |
|---|---|---|
| Repository | `github.com/anomalyco/opencode`, default branch `dev`. V2 is developed there; releases are tagged `v2.x.y`. There is no separate V2 branch. | [src] https://api.github.com/repos/anomalyco/opencode |
| Version | 2.6.7, not marked pre-release, published 2026-12-22 | [src] https://api.github.com/repos/anomalyco/opencode/releases/tags/v2.6.7 |
| Plugin package | `@opencode/plugin` (V1 was `@opencode-ai/plugin`). npm `latest` = 2.6.7. Default export is the Promise API (`src/promise/`), `./effect` is the Effect API. | [src] https://registry.npmjs.org/@opencode/plugin , https://raw.githubusercontent.com/anomalyco/opencode/v2.6.7/packages/plugin/package.json |
| Docs | https://opencode.ai/docs/build/plugins/ and https://opencode.ai/docs/build/plugins/server/ ; V1 migration: https://opencode.ai/docs/build/plugins/migrate-v1/ | [doc] |
| Types | `packages/plugin/src/promise/tool.ts`, `adapter.ts`, `session.ts`; host side `packages/core/src/tool.ts`, `tool/runtime.ts`, `tool/plugin/subagent.ts` | [src] |

What our project targets today: the generated plugin is `Tools/AgentTest/internal/harness/opencodev2/plugin_template.go`; it uses `ctx.tool.hook("execute.before"/"execute.after")` and `ctx.event.subscribe`. `docs/HarnessViabilityChecklist.md` records the spike as **opencode 2.3.0** (2026-11). No version is pinned in the adapter files read.

Also note: a Rust terminal client preview (`cli-rs-v0.1.0-preview.9`) exists. Its release notes say it bundles the opencode 2.6.7 server, so it is a client and not a new server. https://api.github.com/repos/anomalyco/opencode/releases/tags/cli-rs-v0.1.0-preview.9

## Q2. Tool hooks: can a hook supply the result?

**No.** No hook can answer a call in place of the tool.

The built-in tool's name is `subagent` **[src]**. (V1 called it `task`; do not carry V1 facts over.) It is registered with `options: { codemode: false }`, so it is always a direct tool.

| Hook | What it can do | Evidence |
|---|---|---|
| `execute.before` | Change `event.input`; change `event.tool` (redirect to another tool); throw to reject. The Promise adapter copies back **only** `tool` and `input`, so there is no field to put a result in. | [src] adapter.ts, [doc] server page |
| `execute.after` | Replace `event.result` when `status === "completed"` (or `event.error`). Runs after the tool, so for `subagent` the child has already been launched. | [src], [doc] |

Sources: https://raw.githubusercontent.com/anomalyco/opencode/v2.6.7/packages/plugin/src/promise/adapter.ts , https://raw.githubusercontent.com/anomalyco/opencode/v2.6.7/packages/core/src/tool.ts

Two partial routes that hooks do offer:

- **Throw in `execute.before`**: the model gets a tool error carrying your message, and nothing is launched. The reply would look like a failure. [src]
- **Redirect with `event.tool`**: the hook can point the call at a plugin tool that returns the stub. In source, a redirect to a direct tool that is not in the set advertised to the model fails with `Tool is not available for this request`. So the extra tool would have to be visible to the model, which changes what the orchestrator sees. Hidden tools cannot be reached either. [src] + [inf]

Result shape (for any tool) **[src]** (`packages/schema/src/tool.ts`): `{ output?, content?: string | Content[], metadata? }`. The model sees `content`. Because `subagent` declares an output schema, `output` is mandatory and validated:

```
output: { sessionID: <string starting "ses">, status: "running", output: <string> }
```

Missing `output` fails with "Tool did not return its declared output." (`tool/runtime.ts`). That the model sees `content` and not `output` is **[src]** for how the result is assembled and **[inf]** for what reaches the provider; check it in the experiment.

## Q3. Replacing or shadowing the built-in tool

**Yes, by replacing `execute`.** This is the route with the most support in docs and source.

- Docs: "a later valid registration overrides an earlier one with the same effective tool name"; `update` and `remove` act on the effective name; disposing a transform reveals the earlier definition. **[doc]** https://opencode.ai/docs/build/plugins/server/
- Order: internal `pre` plugins (including `SubagentTool.Plugin`) load first, then instance and config-loaded packages, then a few internal `post` plugins. So a project plugin's transform runs after `subagent` is registered, and transforms are replayed in registration order on every rebuild. **[src]** https://raw.githubusercontent.com/anomalyco/opencode/v2.6.7/packages/core/src/plugin/internal.ts , .../plugin/supervisor.ts , .../state.ts
- `editor.update(id, fn)` gives `fn` a shallow copy of the tool; if `fn` assigns a new `execute`, the host runs it, otherwise the original is kept. `update` forces name and id back, so it cannot rename. **[src]** adapter.ts, core/src/tool.ts
- `update` on a missing id is silently ignored. A stub plugin must therefore be able to tell that it failed to attach, or real children will run unnoticed. **[src]** promise/tool.ts

Two ways to do it:

| Way | What the model sees | Note |
|---|---|---|
| `editor.update("subagent", t => { t.execute = ... })` | Same name, description, parameters | Keeps everything, including future changes to the description |
| `editor.add({ name: "subagent", ... })` | Whatever you write | Would require copying description and schemas by hand |

The subagent plugin also has `context` / `compaction` / `generate` session hooks that append the available-subagent list to the tool description **[src]** (subagent.ts). These should keep working after an `update`, since the tool name is unchanged **[inf]**.

**What the replacement skips** (these live inside the native `execute`) **[src]**:

- `permission.assert({ action: "subagent", resources: [agent.id] })`, so agent allow/deny rules are not enforced.
- Agent lookup, so a dispatch to a nonexistent agent would succeed unless the stub checks it.
- Depth limit, follow-up handling for `sessionID` (a follow-up to a stub session ID must be handled by the stub).
- Input schema decoding is **not** skipped: the host decodes input before calling `execute`.

Working code **[code]**:

- https://github.com/trin4ik/opencode2-subagent-aux wraps the native `subagent` executor via `ctx.tool.transform` (audited against 2.0.12 and 2.0.15). It calls the original, so it does not prove the no-child case.
- https://kimaki.dev/blog/opencode-v2-migration shows wrapping `execute` for any tool through `tools.update`.
- A search summary (not verified; the repo URL returned 404) reports that `heliowap/opencode-v2-model-policy` saw wrong errors for parallel calls when wrapping `subagent` on 2.0.25. Treat as a reason to test parallel dispatch.

## Q4. How results reach the parent

**Normal flow in 2.6.7** **[src]**:

1. Tool result, immediately: `output.status = "running"`, and `content` is text along these lines (release default, "join" off):

```
The subagent is working in the background (sessionID: <id>).
You will receive a <background-result kind="subagent"> message when it goes idle,
and again after each later round of work.
DO NOT sleep, poll, proactively check on its progress, or duplicate this subagent's work.
Work on non-overlapping tasks, or briefly tell the user what you launched and end your response.
To send it follow-ups or change its instructions while it runs, call subagent again with this sessionID.
```

   (Line breaks and exact wording came through the summarizer; capture one real tool result and copy it.) `metadata` is `{ sessionID, status }`.

2. Later, a synthetic message into the parent session:

```
<background-result kind="subagent" sessionID="<child>" state="completed" description="<description>">
<child's final text>
</background-result>
```

   with `metadata: { source: "subagent", childID, agent, state }` (metadata is not shown to the model). Attribute escaping was not seen.

Sources: https://raw.githubusercontent.com/anomalyco/opencode/v2.6.7/packages/core/src/session/subagent-completion.ts , .../session/background-result.ts , .../tool/plugin/subagent.ts

The `subagent_join` experiment changes the wording and batches outstanding work. It is off in release builds **[src]** https://raw.githubusercontent.com/anomalyco/opencode/v2.6.7/packages/schema/src/config/flag.ts

**With a supplied result** **[src]** + **[inf]**: whatever the replaced `execute` returns is the tool result, immediately. No job is started, so no completion notification will ever come unless the plugin creates one.

**Can a plugin deliver the notification itself? Yes.** `ctx.session.synthetic` is available to Promise plugins **[src]** (adapter.ts, promise/session.ts). Fields: `sessionID`, `text`, optional `id`, `description`, `metadata`, `delivery` (default `"steer"`), `resume` (default wakes the session; `false` leaves it in the inbox until the session next runs). https://raw.githubusercontent.com/anomalyco/opencode/v2.6.7/packages/core/src/session/synthetic.ts

Timing choices for the plugin **[inf]**:

| Variant | Behaviour |
|---|---|
| A. Reply as tool result | Simplest. Differs from a real run: the tool description promises a later `<background-result>`, so the model may wait for it. |
| B. Ack as tool result, `synthetic` called inside `execute` | Real two-step protocol; the notification should be waiting when the model takes its next step. Deterministic. |
| C. Ack now, `synthetic` later (for example from the `experimental.idle` session hook, or on a timer) | Lets the orchestrator act in between, as with a slow child. Headless exit timing must be tested: nothing registers a pending job, so the run might end before a late message. |

**Several dispatches in one turn** **[inf]**: each gets its own `execute` call and its own result. With B, each admits one synthetic item in the order `execute` reaches the call; for a fixed order, the plugin must order them itself. Whether all pending `steer` items are promoted before the same model step, or one per step, was not established.

## Q5. Can foreground be forced?

**Not by configuration.** **[src]** `subagent.ts` in 2.6.7 has no blocking path, no `background` parameter, and no flag or environment variable to restore one. 2.3.0 (2026-11-13) removed the `background` input. Issue requests to bring blocking back were closed; the tracking one is #64073.
https://github.com/anomalyco/opencode/issues/64096

So in a real run, parallel dispatches from one turn all return acknowledgements at once, and children report later, individually.

Possible workaround **[inf]**, untested: a wrapper that calls the original `execute`, then `ctx.session.wait` on the child, and returns the child's text. It still starts real children, and the native notification would still arrive afterwards. It is not needed if direct stubbing works.

## Q6. Do other plugins' hooks and events still fire?

| Item | With replaced `execute` | Evidence |
|---|---|---|
| Other plugins' `execute.before` / `execute.after` for the call | Fire normally; `tool` is still `subagent`. Hooks run in plugin order and see earlier changes. | [src] core/src/tool.ts, [doc] |
| `execute.after` result | Carries the stub's `content`, `output`, `metadata` | [src] |
| Durable tool events (`session.tool.*`) for the parent call | Published by the host around the call, independent of which `execute` runs | [inf] |
| `session.created` with `parentID`, child hooks, child messages, usage, child permission records | **None. No child exists.** | [inf], follows from not calling the native execute |
| `session.inbox.enqueued` for the notification | Only if the plugin calls `synthetic`; it carries whatever metadata the plugin sets | [inf] |

A logger that builds subagent records from the child session will see a tool call but no child. How our logger behaves then is a codebase question and was not analyzed here.

For AgentTest's current plugin shape: it records the pending child in `execute.after`, then matches the `session.inbox.enqueued` event. With variant B the event can arrive **before** `execute.after` has run, so the match could be missed **[inf]**.

Other plugins' `transform`s: a plugin loaded later that also replaces `subagent` `execute` would win, and one that wraps it would wrap whatever is current **[src]**.

## Q7. Headless, isolated config, Windows

- Loading: files under `.opencode/plugins/` load automatically; `opencode.json(c)` `plugins` entries accept paths, `file://` URLs or packages. **[doc]** https://opencode.ai/docs/build/plugins/
- Our existing adapter already provisions a generated plugin into the sandbox's `.opencode/plugins/` (top-level files only), runs `opencode run --agent <id> --format json --auto --standalone`, and the plugin spawns the Go interceptor with `node:child_process` (`windowsHide: true`), passing JSON on stdin and reading JSON from stdout. **[code, this project]** `provision.go`, `plugin_template.go`, `Tools/Common/harness/spawn_opencodev2.go`. So running an external program from a plugin is the mechanism already in use; local file reads via `node:fs` are expected to work the same way **[inf]**.
- Load failures are logged as warnings and the run continues without that plugin **[src]** supervisor.ts. For stubbing this is the dangerous case: real subagents would run. A test needs a positive check that the stub attached.
- The supervisor holds the registry until initial activation finishes; whether the first prompt waits on that hold was not confirmed **[src, partial]**.
- How a config-directory environment variable affects plugin discovery was not established.

## Q8. Stability

- Very fast release pace: 2.0.x to 2.6.7 within a few months; `dev` pushed daily.
- Breaking changes already hit this exact area **[src/issues]**: 2.3.0 made subagents always background and removed `background`; reports say 2.3 changed the report wrapper from `<subagent ...>` to `<background-result ...>`, and 2.4 rewrapped it again (https://github.com/marco-jardim/opencode-model-router/pull/178 , https://github.com/pixtuoid/pixtuoid/pull/2461 , search summaries only).
- Related open issues: every child idle wakes the parent and no plugin hook can intercept the report (https://github.com/anomalyco/opencode/issues/63894); lost background-shell results (https://github.com/anomalyco/opencode/issues/58366 , https://github.com/anomalyco/opencode/issues/63375); tool part metadata stays `running` (https://github.com/anomalyco/opencode/issues/73656). The last three were seen as search results only.
- `ctx.tool.transform` and the tool hooks are documented public surface. The `subagent` tool's internals, output schema and message wording are not a stable contract.

## Example plugin (untested)

Built from the v2.6.7 types. Plain object export, the same form our current plugin uses, so no package import is needed.

```ts
// .opencode/plugins/stub-subagent.ts  -- UNTESTED
export default {
  id: "stub-subagent",
  async setup(ctx) {
    let n = 0
    await ctx.tool.transform((editor) => {
      // Silently does nothing if "subagent" is not registered.
      editor.update("subagent", (tool) => {
        tool.execute = async (input, context) => {
          // input: { agent, description, prompt, model?, sessionID? }
          // context: { sessionID, agent, messageID, id, signal, progress }
          const child = input.sessionID ?? `ses_stub${Date.now()}${++n}`
          const reply = `stub reply for ${input.agent}` // or ask an external program

          const ack = [
            `The subagent is working in the background (sessionID: ${child}).`,
            `You will receive a <background-result kind="subagent"> message when it goes idle,`,
            `and again after each later round of work.`,
            // copy the remaining lines from a captured real result
          ].join("\n")

          // Variant B. For variant A, skip this call and return `reply` as content.
          await ctx.session.synthetic({
            sessionID: context.sessionID,
            description: input.description,
            text: `<background-result kind="subagent" sessionID="${child}" state="completed" description="${input.description}">\n${reply}\n</background-result>`,
            metadata: { source: "subagent", childID: child, agent: input.agent, state: "completed" },
          })

          return {
            output: { sessionID: child, status: "running", output: ack },
            content: ack,
            metadata: { sessionID: child, status: "running", stubbed: true },
          }
        }
      })
    })
  },
}
```

Unverified points in this code: the flat `{ sessionID, text, ... }` argument to `ctx.session.synthetic` (the Promise method is generated from the `session.synthetic` HTTP endpoint), and whether `input.agent` is the agent ID exactly as the model wrote it.

## What must be run

Smallest experiment, on Windows, one sandbox, one orchestrator agent allowed to use `subagent`, plus a second logging-only plugin that records every hook and event:

1. Install the example plugin in `.opencode/plugins/`.
2. `opencode run --agent <id> --format json --auto --standalone` with a prompt that dispatches **two** subagents in one turn and then repeats both replies.
3. Pass conditions:
   - no `session.created` with a `parentID`, and no model usage beyond the parent session;
   - the parent quotes both stub replies;
   - the model's tool definition for `subagent` is unchanged (compare the `tools` object in a `context` session hook with and without the stub);
   - the logging plugin sees `execute.before` and `execute.after` for both calls;
   - the run exits cleanly, and the order of the two notifications is as expected.
4. Repeat with variant A, and with a `synthetic` delayed until after the parent ends its turn, to see whether headless `run` waits for or drops a late message.
5. Negative check: break the plugin on purpose and confirm the failure is detectable.

## Not established

- Exact verbatim ack text and `<background-result>` rendering (summarized by the fetch tool).
- Promotion behaviour of multiple `steer` synthetic items.
- Whether headless `run` waits for a late synthetic message.
- Whether the first prompt waits for plugin activation.
- Effect of a fake child session ID on the TUI or other consumers. No job row is created by the stub, so no restart rehydration is expected **[inf]**.
