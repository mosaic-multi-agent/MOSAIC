# Live test: direct subagent stubbing on OpenCode V2

Tested 2026-12-24 on Windows 11 with `opencode v2.6.7`. This was a feasibility experiment with a proof-of-concept plugin. No AgentTest code was changed.

## Verdict

**It works.** A small plugin can answer every subagent dispatch itself. No subagent starts, no tokens are spent on the stub, and the orchestrator model sees the same tool as before.

- **Immediate replies:** all parallel replies were there before the model's next turn, matched to the right dispatch. This held in 4 of 4 runs.
- **Realistic two-step replies** ("started" now, the result later) also work. We choose the order and the time, so domains that progress at different speeds can be tested. Apart from the made-up session IDs, the messages have the same form as those of a genuine background subagent.
- **One addition is required for late replies.** Without it, the headless run ends before the reply arrives, loses it silently and exits with code 0. Holding the plugin's `experimental.idle` hook open until the next reply is delivered fixes this.
- **The main risk is a plugin that fails to load.** OpenCode then runs real subagents, prints nothing and exits with code 0. AgentTest must check a marker file that the plugin writes (L6).
- **Side finding:** our V2 logger does not strip the wrapper that 2.6.7 puts around subagent replies. This affects genuine runs today (L8).

| Question | Result |
|---|---|
| L1 Reply without a child session, tool unchanged | Confirmed |
| L2 Several immediate replies in one turn | Confirmed |
| L3 Two-step reply, chosen order and time | Confirmed, with the idle hold |
| L4 Hooks and events for other plugins, our logger | Confirmed for two-step; the immediate variant leaves log records without an end |
| L5 Reply from an external Windows program | Confirmed |
| L6 Detecting that the plugin did not attach | Marker file works; the case "loaded but tool not found" was not run |
| L7 Native agent checks are skipped | Confirmed; the plugin can do them itself |
| L8 Wrapper on 2.6.7 and our logger | `<background-result>`; our logger does **not** strip it |

## How it was tested

- Each run used a fresh project folder and `opencode run --agent boss --format json --auto --standalone --model opencode/deepseek-v4.1-flash-free`, with the prompt on stdin.
- `XDG_CONFIG_HOME`, `XDG_DATA_HOME`, `XDG_STATE_HOME` and `XDG_CACHE_HOME` pointed to scratch folders. `OPENCODE_DISABLE_AUTOUPDATE=1` was set.
- The free model answered without a login. Every reported cost was 0. No credentials were used.
- A second, logging-only plugin recorded all hooks and events, including the message list sent to the model (`session.context` hook). "What the model saw" below comes from that record.
- Each stub reply contained a code derived from the call ID. The model could not guess it, so a correct final answer proves both delivery and matching.
- The main prompt dispatched three subagents in one turn: `worker` twice with different prompts, and `checker` once.
- There were 23 model runs. All ended on their own, and none hit its time limit.

## L1. Reply without a child session: confirmed

**Observed** (run `direct1`, compared with genuine run `native1`):

| | Genuine | Stubbed |
|---|---|---|
| Child sessions created | 3 | 0 |
| Sessions with model steps | 4 | 1 |
| Hash of the `subagent` tool definition the model gets | `eec703fd49d1` | `eec703fd49d1` |

The hash covers name, description (including the list of available agents) and parameters. It was the same in every run where the tool was present.

The model saw exactly the text the plugin returned:

```
{"type":"tool-result","id":"call_4545...","name":"subagent","result":{"type":"text","value":"The code for ALPHA-1 is 195e0d."}}
```

## L2. Several immediate replies in one turn: confirmed

**Observed** (`direct1`, `rep-direct1` to `rep-direct3`): three dispatches in one turn, including two `worker` calls. All three results were in the model's next turn, and all codes were matched correctly. Each run had two model turns, ended with `session.execution.succeeded` and exit code 0, and took 4 to 7 seconds.

**Difference from a real run:** the tool description still promises a later `<background-result>` message, and the immediate variant never sends one. The test model did not mind. A real orchestrator might wait for it (inference).

## L3. Two-step reply: confirmed, with one addition

### What the model sees

The genuine tool result on 2.6.7 is four lines:

```
The subagent is working in the background (sessionID: ses_...). You will receive a <background-result kind="subagent"> message when it goes idle, and again after each later round of work.
DO NOT sleep, poll, proactively check on its progress, or duplicate this subagent's work.
Work on non-overlapping tasks, or briefly tell the user what you launched and end your response.
To send it follow-ups or change its instructions while it runs, call subagent again with this sessionID.
```

The genuine reply arrives later as a user message:

```
<background-result kind="subagent" sessionID="ses_d5aa96a4bffeiV7mhu7sWvVFwJ" state="completed" description="get beta">
The code for BETA-2 is real-beta-2.
</background-result>
```

The plugin sends the same text through `ctx.session.synthetic`, with the same metadata. The description is not escaped in genuine messages either: `description="say "hi" & <go>"`.

### Timing and order

| Run | Setup | Observed |
|---|---|---|
| `sync1` | Replies sent inside `execute` | All three arrive together before the next turn |
| `late1` | Replies after 4, 10 and 16 s, no idle hold | **Run ended after 5 s with exit code 0; all three replies lost** |
| `late2` | Same delays, with idle hold | Delivered at 4, 10 and 16 s, one model turn each, correct final answer |
| `order1`, `rep-order1` to `rep-order3` | One reply released each time the model ends its turn | Exactly the configured order in 4 of 4 runs, with no waiting |
| `longhold` | First reply after 100 s, then a follow-up to the same subagent | Run stayed alive; the follow-up, sent with the made-up `sessionID`, also worked |
| `chain1` | Two domains with two steps each, SLOW held back 14 s | FAST finished both steps while SLOW was still waiting on step 1 |

`chain1` is the case we care about most. The model's text over time was:

```
 6.33  Dispatched FAST step 1 and SLOW step 1 in parallel.
 9.37  Dispatched FAST step 2.
12.88  DONE FAST
21.39  Dispatched SLOW step 2.
23.02  DONE SLOW / ALL DONE
```

In `chain1`, one reply also arrived while the model was still writing. It was delivered at the start of the next turn.

### Why the hold is needed

A genuine background subagent is registered as a job, and its idle hook event lists it under `background`. For a stub that list is empty. My inference is that `run` waits for those jobs and therefore does not wait for a stub.

### Remaining difference

With genuine subagents, the parent's execution ends and restarts around each late reply (`native2`: 4 `session.execution.started` events). With the hold it stays one execution (`late2`: 1 event). The messages to the model have the same form. Only code that counts these events would notice.

## L4. Hooks, events and our logger

**Observed for the parent session, three dispatches:**

| Hook or event | Genuine (`native1`) | Immediate (`direct1`) | Two-step (`sync1`) |
|---|---|---|---|
| `execute.before`, `execute.after` | 3 each | 3 each | 3 each |
| `session.tool.called`, `session.tool.success` | 3 each | 3 each | 3 each |
| `session.tool.progress` | 3 | 0 | 3 (the plugin calls `context.progress`) |
| Synthetic `session.inbox.enqueued` | 3 | 0 | 3 |
| `permission.evaluate` | 3 | 0 | 0 (no agent check in this run) |
| `experimental.job.updated` | 6 | 0 | 0 |
| Any event of a child session | yes | none | none |

**Our logger** (`Catalog/Hooks/mosaic-logger/opencode-v2`, loaded beside the plugin):

- **Two-step (`chain1`):** complete. All four invocations had `invocation_start`, `invocation_end` with status code `SUCCESS`, `01_input.md` and `02_output.md`, in the right run folder with the right instance IDs.
- **Immediate (`rep-direct1`):** `invocation_start` only. No end record and no `02_output.md`.
- **Always missing with stubs:** the child transcript files `04_session.raw` and `04_session.meta.json`. No child exists.

## L5. Reply from an external program: confirmed

**Observed** (`chain1`): the plugin started a Go `.exe` for each dispatch, with the dispatch as JSON on stdin and `{"reply": "..."}` on stdout. The program built its reply from the run ID and instance ID in the prompt. Czech characters and quotes came through intact. In the first turn, two programs were started about 10 ms apart, and both answered correctly.

**When the program is missing** (`progmissing`): the model got a tool error (`ENOENT ... uv_spawn`), and no real subagent started. The run still exited with code 0, so AgentTest should treat such an error as a failed test setup.

## L6. Detecting that the plugin did not attach

**Observed with a plugin containing a syntax error** (`broken`): a real subagent ran, stderr was empty, and the exit code was 0. The only trace was in the server log under the data folder (`opencode/log/opencode.log`):

```
level=WARN message="failed to load plugin" target="...\.opencode\plugins\aa-stub.ts"
```

**What works:** the plugin writes `attached: true` to a marker file when it replaces the tool. In all 17 runs with a working plugin, this happened 37 to 61 ms before the parent session started. With the broken plugin, no marker appeared.

**Recommended check** (inference, not built): when the first line appears on stdout, the marker must exist with `attached: true`. If not, stop the process. In `native1` the first line came about 1.2 s before the first dispatch, so there is time to stop.

**Traps:**

- Write the marker inside the `editor.update` callback. Right after `await ctx.tool.transform(...)` the tool is not replaced yet; the callback runs about 90 ms later.
- `opencode plugin list --standalone` does not work as a pre-check. It printed "No plugins found" for working and broken plugins alike, and never ran the plugin.
- `experimental.subagent_depth: 0` does not work as a safety net. It removes the `subagent` tool from the model, also when the stub is loaded.

**Still open:** the case where the plugin loads but no `subagent` tool exists, for example after a rename. From the code, the marker would then say `attached: false`.

## L7. Unknown, primary and denied agents: confirmed

| Dispatch | Genuine | Stub without check | Stub with check |
|---|---|---|---|
| Agent does not exist | `Unknown agent: ghost` | Stub reply | `Unknown agent: ghost` |
| Agent is a primary agent | `Agent boss cannot run as a subagent` | Stub reply | `Agent boss cannot run as a subagent` |
| Agent denied by permissions | `Permission denied: subagent` | Stub reply | `Permission denied: subagent` |

The plugin does the check with `ctx.agent.list()` and `ctx.permission.assert(...)`. The messages are identical. One detail differs: for the first two, the error type is `unknown` instead of the genuine `tool.execution`.

## L8. The wrapper and our logger

**Observed:** genuine replies on 2.6.7 are wrapped in `<background-result kind="subagent" ...>`. Our logger only recognises `<subagent ...>` (`lib/invocations.ts`, `SUBAGENT_TAG_OPEN`), so the wrapper stays in the log. From the genuine run `nativechain`, file `worker#1/02_output.md`:

```
<background-result kind="subagent" sessionID="ses_d5aa70733ffem8T73yofRdzqwM" state="completed" description="FAST step 1">
{"status_code": "SUCCESS", "agent_instance_id": "worker#1"}
</background-result>
```

The `response` field of `invocation_end` has the same problem. Status codes are still extracted correctly.

A fix must allow for unescaped quotes and `>` in the description: `description="say "hi" & <go>"` is a genuine opening tag. Cutting at the first line break is safer than parsing attributes, as long as the description has no line break (inference).

## What this means for AgentTest

1. **Replace the "echo this text" rewrite with direct replies.** Late echo replies and stub token costs disappear.
2. **Use the two-step reply as the default.** It matches real runs and gives complete logs. The immediate reply suits only tests where timing does not matter.
3. **Describe reply order by turns, not by seconds.** "Release the next reply when the orchestrator ends its turn" was exact in every run and needs no waiting. Timed delays also work, but they depend on model speed.
4. **Make the marker check mandatory**, and treat stub program errors as setup failures.
5. **Do the agent checks in the plugin**, so a wrong agent name still fails as in a real run.
6. **Children leave no transcript or usage records.** Any AgentTest check that reads them needs another source.

## Where the research was wrong or incomplete

- The first part of the "started" text is one line, not three. The rest of the wording was right.
- It left open whether several waiting replies arrive together. They do, before the same model turn.
- It left open whether a headless run waits for late replies. It does not.
- It expected the reply event might arrive before `execute.after` when sent inside `execute`. In `sync1` it came after it, for all three calls. One run does not prove a guarantee.
- It did not mention that the tool is replaced only after `transform` returns (L6).
- It suggested errors tagged `Tool.Error`. They work, but reach the model with type `unknown`.

Its central claims were right: replacing only `execute`, the unchanged tool definition, `ctx.session.synthetic` with flat arguments, the skipped native checks and the silent load failure.

## Not tested

- Other models, and a real MOSAIC orchestrator with its full prompt.
- Holds longer than 100 seconds.
- Several AgentTest runs in parallel.
- Whether the model can start sessions through the `execute` tool instead of `subagent`. It lists `tools.opencode.session.create`, which this plugin does not cover.

## State after the tests

- No process from these runs is left. One `opencode serve --service` process (id 27284) was running before the tests started and was not touched.
- The log and config folders of the normal OpenCode setup contain no reference to the test folder.
- Test files and all run records are in `C:\Users\tgurt\AppData\Local\Temp\claude\s\985230102535\scratchpad\opencode-v2-direct-stub\` (`src`, `runs`).

## Plugin source, as tested

Placed in `.opencode/plugins/aa-stub.ts`. The agent and permission check was added after the first twelve model runs, and the idle hold before `late2`. Runs `checks-stub2`, `good-depth0`, `longhold`, `rep-direct1` to `rep-direct3` and `rep-order1` to `rep-order3` used exactly this version.

Example configurations:

```json
{ "mode": "direct", "checkAgent": true }
{ "mode": "two-step", "checkAgent": true, "order": ["BETA-2", "GAMMA-3", "ALPHA-1"] }
{ "mode": "two-step", "delays": { "FAST-1": 1500, "FAST-2": 3000, "SLOW-1": 14000, "SLOW-2": 1000 }, "command": ["C:/path/stubprog.exe"] }
```

```ts
// PoC: answers every new `subagent` dispatch itself. The native execute never runs.
//
// STUB_CONFIG = JSON file:
//   { "mode": "direct" | "two-step",
//     "delays": { "<token in prompt>": ms },   // two-step only; missing = 0 = inside execute
//     "keepAlive": true|false,                 // hold the run open until the last late reply
//     "checkAgent": true|false,
//     "command": ["exe", "arg", ...] }         // optional external program: JSON on stdin, JSON on stdout
// STUB_STATUS = file that receives one JSON line per lifecycle step (attached, dispatch, delivered).
import { spawn } from "node:child_process";
import { appendFileSync, readFileSync } from "node:fs";
import { createHash, randomBytes } from "node:crypto";

const TOOL = "subagent";
const cfg = JSON.parse(readFileSync(process.env.STUB_CONFIG, "utf8"));
const status = (step, data = {}) =>
  appendFileSync(process.env.STUB_STATUS, JSON.stringify({ at: new Date().toISOString(), pid: process.pid, step, ...data }) + "\n");
const sleep = (ms) => new Promise((r) => setTimeout(r, ms));

function toolError(message) {
  const e = new Error(message);
  e._tag = "Tool.Error";
  return e;
}

// Exact text of the 2.6.7 launch acknowledgement.
const ack = (child) =>
  [
    `The subagent is working in the background (sessionID: ${child}). You will receive a <background-result kind="subagent"> message when it goes idle, and again after each later round of work.`,
    "DO NOT sleep, poll, proactively check on its progress, or duplicate this subagent's work.",
    "Work on non-overlapping tasks, or briefly tell the user what you launched and end your response.",
    "To send it follow-ups or change its instructions while it runs, call subagent again with this sessionID.",
  ].join("\n");

function askProgram(command, payload) {
  return new Promise((resolve, reject) => {
    const child = spawn(command[0], command.slice(1), { stdio: ["pipe", "pipe", "pipe"], windowsHide: true });
    let out = "", err = "";
    const timer = setTimeout(() => { child.kill(); reject(new Error("stub program timed out")); }, 30000);
    child.stdout.setEncoding("utf8").on("data", (c) => (out += c));
    child.stderr.setEncoding("utf8").on("data", (c) => (err += c));
    child.stdin.on("error", () => {});
    child.on("error", (e) => { clearTimeout(timer); reject(e); });
    child.on("close", (code) => {
      clearTimeout(timer);
      if (code !== 0) return reject(new Error(`stub program exit ${code}: ${err}`));
      try { resolve(JSON.parse(out)); } catch { reject(new Error(`stub program: bad JSON: ${out}`)); }
    });
    child.stdin.end(JSON.stringify(payload));
  });
}

export default {
  id: "aa-stub",
  async setup(ctx) {
    let attached = false;
    const pending = new Set(); // timed replies not delivered yet
    const queue = []; // replies released one per parent idle
    const tokenOf = (prompt) => /\b[A-Z]+-\d+\b/.exec(prompt ?? "")?.[0] ?? "NONE";

    const execute = async (input, context) => {
      const token = tokenOf(input.prompt);
      const child = input.sessionID || `ses_stub${randomBytes(9).toString("hex")}`;
      status("dispatch", { callID: context.id, contextKeys: Object.keys(context), parent: context.sessionID, child, token, input });

      if (cfg.checkAgent) {
        const listed = await ctx.agent.list();
        const agents = Array.isArray(listed) ? listed : listed?.data ?? [];
        const agent = agents.find((a) => a.id === input.agent);
        status("agent-check", { asked: input.agent, found: !!agent, mode: agent?.mode, ids: agents.map((a) => a.id) });
        if (!agent) throw toolError(`Unknown agent: ${input.agent}`);
        if (agent.mode === "primary") throw toolError(`Agent ${input.agent} cannot run as a subagent`);
        // Same request as the native tool makes; a denial rejects and reaches the model as the native error.
        await ctx.permission.assert({
          sessionID: context.sessionID,
          agent: context.agent,
          action: TOOL,
          resources: [agent.id],
          save: [agent.id],
          source: { type: "tool", messageID: context.messageID, id: context.id },
        });
      }

      let reply = `The code for ${token} is ${createHash("sha1").update(context.id + token).digest("hex").slice(0, 6)}.`;
      if (cfg.command) reply = (await askProgram(cfg.command, { callID: context.id, parent: context.sessionID, ...input })).reply;

      if (cfg.mode === "direct") {
        status("delivered", { token, how: "tool-result", reply });
        return { output: { sessionID: child, status: "running", output: reply }, content: reply, metadata: { sessionID: child, status: "running" } };
      }

      if (context.progress && cfg.progress !== false) await context.progress({ sessionID: child, status: "running" });
      const send = async () => {
        try {
          await ctx.session.synthetic({
            sessionID: context.sessionID,
            description: input.description,
            text: `<background-result kind="subagent" sessionID="${child}" state="completed" description="${input.description}">\n${reply}\n</background-result>`,
            metadata: { source: "subagent", childID: child, agent: input.agent, state: "completed" },
          });
          status("delivered", { token, how: "synthetic", reply });
        } catch (e) { status("deliver-failed", { token, error: String(e) }); }
      };
      const delay = cfg.delays?.[token] ?? 0;
      if (cfg.order) queue.push({ parent: context.sessionID, token, send });
      else if (delay === 0) await send();
      else {
        const done = sleep(delay).then(send);
        const entry = { parent: context.sessionID, done };
        pending.add(entry);
        done.finally(() => pending.delete(entry));
      }
      return { output: { sessionID: child, status: "running", output: ack(child) }, content: ack(child), metadata: { sessionID: child, status: "running" } };
    };
    execute.mosaicStub = true;

    // The parent is about to go idle. OpenCode knows no job for a stubbed
    // dispatch, so the headless run would end here and lose the late replies.
    // Holding this hook until the next reply is in the inbox keeps it alive.
    if (cfg.keepAlive !== false)
      await ctx.session.hook("experimental.idle", async (event) => {
        // "order": release the next reply in the configured order, one per idle.
        const mine = queue.filter((q) => q.parent === event.sessionID);
        if (mine.length > 0) {
          const rank = (q) => { const i = cfg.order.indexOf(q.token); return i < 0 ? cfg.order.length : i; };
          mine.sort((a, b) => rank(a) - rank(b));
          queue.splice(queue.indexOf(mine[0]), 1);
          status("idle-release", { token: mine[0].token });
          await mine[0].send();
          return;
        }
        const waits = [...pending].filter((p) => p.parent === event.sessionID).map((p) => p.done);
        if (waits.length === 0) return;
        status("idle-hold", { open: waits.length });
        await Promise.race(waits);
        status("idle-continue");
      });

    await ctx.tool.transform((editor) => {
      attached = false;
      editor.update(TOOL, (tool) => { tool.execute = execute; attached = true; });
      status("transform", { attached });
    });
    status("setup-done", { attached });
  },
};
```
