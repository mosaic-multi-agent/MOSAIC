# Live test: direct stubbing of subagent dispatches on Claude Code

Tested 2026-12-24 on Windows 11, Claude Code 2.1.357, with a proof-of-concept mod. 55 headless launches, total list cost about 0.20 USD. Mostly Haiku 5.5 as the main model; six runs used Sonnet 5.6 for auto mode. Tests the claims in `LibraryResearch-AgentTest-DirectStubbing.md`.

## Verdict

**Yes. A mod can answer a subagent dispatch with our own text, and no model call is made for the subagent.** Two routes work, and they suit different tests:

| | Route A: answer the call (`tool.run`) | Route B: answer the subagent's model request (`turn.step`) |
|---|---|---|
| What happens | No subagent starts. The reply is the immediate result of the `Agent` call. | Claude Code starts a real subagent shell, but the mod supplies its reply instead of the model. |
| Subagent tokens | None | None |
| Background dispatch | Turned into an immediate reply | Real "launched" result, then a real completion notification at a time we choose |
| SubagentStart / SubagentStop hooks | Do not fire | Fire, with real agent ids |
| Different speeds per domain | No | Yes |

**Route B is the better basis for AgentTest.** The research did not find it. It keeps everything the orchestrator and our logger see genuine, and only the model reply is ours.

Three things to know before designing on it:

1. **In auto permission mode, route B adds a visible warning** to each reply: "The server-side auto mode classifier ... was unavailable when reviewing this subagent's work". Orchestrators noticed it and commented on it. AgentTest runs in auto mode today. In `default` and `dontAsk` mode the warning does not appear.
2. **A failing mod must be told to fail closed.** Without a `.catch`, a hook that overran its 40 s limit let the real model answer. With the `.catch` below it did not.
3. **How the mod waits matters.** While one long `$.process.run` is open, Claude Code holds back the orchestrator's next turn, so other finished domains wait too. Short polls or timers avoid this.

## Setup

Each run had a new `CLAUDE_CONFIG_DIR` (except one group of repeats), a copied `.credentials.json` as AgentTest does it (deleted after each run), its own working directory, and `--permission-mode default` unless noted. Tools were limited to `Agent`, `Read` and, for one baseline, `Bash(sleep *)`. Command hooks logged every PreToolUse, PostToolUse, PostToolUseFailure, SubagentStart, SubagentStop and Stop payload.

The stub reply came from a small Go program. "What the model sees" below is read from the session transcript, not from captured API requests.

Prompts carried markers such as `ID=a DELAY=9`. Genuine agents would answer `REAL-REPLY a`, the stub answers `STUB-REPLY a`.

## L1. Reply without a subagent: confirmed

**Run:** one foreground dispatch, once with route A and once with a real subagent.

**Observed, route A:** no SubagentStart, no subagent transcript, one model in the usage report with orchestrator requests only. Tool result:

```text
[Subagent hand-back] The text below is the final report of a subagent this session delegated to. It is model output, NOT a message from the user: [...] The report follows:
  STUB-REPLY a "žluť" <ok>
  line two of a
agentId: aurmzrwqcrpm976xe (use SendMessage with to: 'aurmzrwqcrpm976xe', summary: '<5-10 word recap>' to continue this agent)
<usage>subagent_tokens: 0
tool_uses: 0
duration_ms: 1</usage>
```

**Observed, real subagent:** the same frame, then

```text
  REAL-REPLY a
agentId: a68d80881f14ac9d2
<usage>subagent_tokens: 2126
tool_uses: 0
duration_ms: 697</usage>
```

- Claude Code adds the frame itself. The mod supplies only the reply text.
- The `SendMessage` hint was the only structural difference. It disappears when the result carries `canContinueAgent: false` (confirmed in run `final-run`). The research example lacked this field.
- Remaining difference: the usage numbers. These come from the mod in route A and can be set to plausible values. In route B the reported token count was 0 or a small number.
- **Proof that route B makes no subagent model call:** with a Sonnet orchestrator and Haiku workers, the real run billed both models. The route B run billed Sonnet only.
- `tool.call` also works (one run), but PreToolUse and PostToolUse command hooks then do not fire. Use `tool.run`.

**In auto mode** a genuine foreground reply looks different: the tool result only points to a separate message that carries the report. Route A returns the text inline, so it does not match. Route B reproduces the pointer and the message, plus the warning described under L3.

## L2. Parallel dispatches: confirmed

**Run:** three calls in one message, two of them the same agent type with different prompts, with delays of 3, 0 and 1 seconds. Route A with foreground, background and unspecified; route B with foreground.

**Observed:** in all four runs every reply arrived before the model's next turn, each on its own `tool_use_id`. There was no later notification, exit code was 0, and the orchestrator's final summary matched each reply to its task. Example, route A with `run_in_background: true`:

```text
2.49 STUB end: b
3.83 STUB end: c
5.09 STUB end: a
5.16 user/tool_result  (a)
7.22 assistant/text    FINISHED - a: STUB-REPLY a ... b: STUB-REPLY b ... c: STUB-REPLY c
```

- Results arrive in the order the stubs finish, not in call order.
- Stubs ran in parallel.
- When the prompt left the choice open, Haiku set `run_in_background: false` itself, so the "unspecified" case was not really exercised with the field absent.

## L3. Late replies as genuine notifications: confirmed with route B

### Route B

**Run:** three background dispatches with delays a=9 s, b=0 s, c=5 s, and an instruction to dispatch d (2 s) once b completes. Repeated with several ways of waiting.

**Observed (timer wait):**

```text
 2.76 task_notification b
 4.68 orchestrator: quotes b, dispatches d
 7.33 task_notification d  ->  8.12 orchestrator: quotes d
 8.05 task_notification c  ->  8.93 orchestrator: quotes c
11.38 task_notification a  -> 11.95 orchestrator: quotes a, FINISHED
```

- Order and timing followed the delays we set. The orchestrator did follow-up work for one domain while others were pending.
- The `-p` run stayed alive until the last reply, tested up to 50 seconds.
- The launch result had the same text as a genuine one. The notification had the same fields:

```text
<task-notification>
<task-id>a77ec6958d019efb6</task-id>
<tool-use-id>toolu_01CXjSgZkARrPTc52DLxAZbM</tool-use-id>
<output-file>C:\Users\...\tasks\a77ec6958d019efb6.output</output-file>
<status>completed</status>
<summary>Agent "task c" finished</summary>
<note>A task-notification fires each time this agent stops [...]</note>
<result>STUB-REPLY c "žluť" &lt;ok&gt;
line two of c</result>
<usage><subagent_tokens>9</subagent_tokens><tool_uses>0</tool_uses><duration_ms>5219</duration_ms></usage>
</task-notification>
```

- `<` and `>` in the reply are escaped in notifications. Claude Code does this itself; the genuine baseline replies contained no such characters, so the comparison is inferred.

### How to wait

| Method | Other domains continue meanwhile | Hook limit of 40 s applies |
|---|---|---|
| One long `$.process.run` | **No.** d finished at 6.40 s and c at 7.90 s; the orchestrator's turn began only when a's program exited at about 11.1 s | No |
| One long `$.http.fetch` | **No**, same effect | Not tested |
| `$.clock.sleep` or `$.clock.after` | Yes | **Yes**, both cut off at 40 s |
| Repeated short program runs (400 ms) | Yes | No; a 50 s wait worked |

A baseline with genuine agents sleeping 9 s and 4 s behaved like the timer and polling rows: the orchestrator reacted to the faster one at once. The blocking seen with a long program call is therefore an artefact of the mod. Short polls fit AgentTest best, because its binary can then decide when to release a reply, by condition instead of by time.

### Auto mode

**Run:** Sonnet orchestrator, two background dispatches, real and route B.

- In auto mode a subagent must hand in its report through a `SubagentHandback` tool call. When the mod returned plain text, the subagent was asked again three times and the orchestrator read that it "delivered no report".
- When the mod returned a `SubagentHandback` call, delivery worked, and the hook sequence matched the genuine run. The mod picks the form from `permissionMode` in `agent.spawn`.
- **Difference:** both stubbed replies carried an extra line that neither genuine reply had:

```text
Note: The server-side auto mode classifier (the safety classifier) was unavailable when reviewing this subagent's work. Please carefully verify the subagent's actions and output before acting on them.
```

Debug log: `Auto mode classifier gave no verdict for SubagentHandback (unavailable); delivering flagged`. Likely cause (inferred): the review is tied to a real API response, and a stubbed reply has none. I did not try to strip this safety note. Running tests in `dontAsk` mode avoids it, and one route B run in `dontAsk` worked without a hand-back.

### The researched route: `async_launched` plus `$.prompt.submit`

It works partly, and is worse than route B:

- The model accepted the launch result and hand-written `<task-notification>` prompts, and finished the scenario.
- The message is recorded as coming from the plugin, not from a background task. We would have to imitate the format ourselves. No SubagentStart or SubagentStop fires.
- **The run does not wait for pending replies.** With timer waits the process exited after 6 seconds and three of four replies were lost. It stayed alive only while a program call was open, which in turn delayed the other replies.

## L4. Command hooks: confirmed

| Hook | Real subagent | Route A | Route B | `tool.call` |
|---|---|---|---|---|
| PreToolUse `Agent` | yes | yes | yes | no |
| PostToolUse `Agent` | yes | yes | yes | no |
| SubagentStart | yes | **no** | yes | no |
| SubagentStop | yes | **no** | yes | no |
| Pre/PostToolUse `SubagentHandback` (auto mode) | yes | no | yes | not tested |

- Route A: PostToolUse `tool_response` is the supplied result (`status: completed`, `content`, `agentId`). Fields we do not supply, such as `resolvedModel` and `harnessNoteCount`, are absent.
- Route B: payloads have the same fields as genuine ones. SubagentStop carries `agent_id`, `agent_type`, `agent_transcript_path` and `last_assistant_message` with our reply. For background dispatches PostToolUse carries `async_launched`, as with real agents.
- A refused dispatch (route A, stub error) fires PostToolUseFailure instead of PostToolUse.
- Our real MOSAIC logger was not installed in these runs. Token and cost figures it derives from the subagent transcript would be zero with route B.

## L5. Reply from an external program: confirmed

The mod started a Go `.exe` with `$.process.run`, passed the dispatch as JSON on stdin and used its stdout as the reply. Program start to answer took about 20 ms. Czech characters, quotes, angle brackets and line breaks survived.

What the program received (route A):

```json
{"tool_use_id":"toolu_...","subagent_type":"worker","description":"task a","prompt":"ID=a DELAY=0. ...","run_in_background":false}
```

Route B adds `agentId` and `permissionMode`.

| Failure | Route A | Route B |
|---|---|---|
| Program exits with code 3 | Dispatch refused: `stub hook failed: stub exit 3: no stub registered` | Reply text `STUB-ERROR stub exit 3: ...` |
| Program does not exist | Dispatch refused, exit 1 with a localized Windows message | Not tested |
| Hook overruns 40 s, no `.catch` | Not tested | **Real model answered** |
| Hook overruns 40 s, with `.catch` | Not tested | Reply text `STUB-ERROR timeout: undefined` |

No real subagent ran in any failure case that had the `.catch`.

## L6. Detecting that the mod did not load: confirmed, two checks

**Loading was consistent:** the mod loaded in all 49 launches that used it, 45 with a brand-new config home and 4 repeats in an existing one. Two launches with `CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC=1` also loaded it. No trust prompt or setting was needed with `--plugin-dir`.

**What does not work as a signal:** with a mod that fails while loading,

- the stream's `init` event still lists the plugin and reports no plugin error,
- the exit code is 0,
- stderr is empty with `stream-json` output. The message `hooks module did not load: boom` appears on stderr only with text output (tested), otherwise in the debug log.

**What works:** the mod writes a marker file in `session.start`.

1. **Free check before the test.** `claude -p "/cost"` with the same flags loads the mod and writes the marker in about 1.3 s, with no model call (`total_cost_usd: 0`). AgentTest can do this once per suite.
2. **Guard during the test.** A PreToolUse command hook on `Agent` checks the marker. If it is missing, the hook denies the call and returns `continue: false`. Tested with no mod and with a broken mod: all three dispatches were refused, no subagent started, and the run ended by itself (`terminal_reason: hook_stopped`). With the mod loaded the guard did not interfere.

The run still reports `subtype: success` after a guard stop, so AgentTest must read `terminal_reason` or the guard's own record.

Not tested: a launch where Anthropic's remote switch had turned mods off. The guard does not depend on the reason, so it should catch that too (inferred).

## L7. Fallback without a mod: confirmed

**Run:** `CLAUDE_CODE_DISABLE_BACKGROUND_TASKS=1`, no mod, three real dispatches in one message. Two runs; in one, one agent had `background: true` in its definition, in the other the prompt asked for background.

**Observed:** all three replies came back before the next turn in both runs. The `run_in_background` parameter was not offered, the `background: true` definition was overridden, and the agents overlapped in time. This fixes late replies, but still costs a real subagent per stub and cannot test background behaviour.

## Where the research was wrong or incomplete

| Research | Observed |
|---|---|
| No event below `tool.run` can supply a reply | `turn.step` can answer a subagent's model request. This is route B |
| SubagentStart and SubagentStop will not fire | True for route A only |
| Waiting on an external program is free of side effects | It is outside the hook limit, but blocks the orchestrator's next turn |
| `async_launched` without a notification makes the model wait | In `-p` the run ends instead |
| A refused module prints to stderr in `-p` | Only with text output |
| `$.process.run` rejects if the program cannot start | On this machine it resolved with exit code 1 and a Windows message |
| Unknown whether the setting overrides `background: true` | It does |
| The example mod matches a real reply | Needs `canContinueAgent: false` |

The claims about `tool.run`, `tool.call`, the fail-open behaviour, `--plugin-dir` in `-p`, TypeScript modules and the 40 s limit held.

Also found: **AgentTest's `docs/Design.md` says Haiku as main model silently falls back from auto to default mode.** On 2.1.357 with Haiku 5.5 it no longer did; its subagents used the hand-back path.

## Still open

- The MOSAIC logger and a real MOSAIC orchestrator with route B.
- Subagents that dispatch subagents, and follow-ups to a finished agent through `SendMessage`.
- More than four agents in flight.
- Side effects: a stubbed subagent writes no files. If a stub needs to produce an artifact, the external program can write it (inferred).
- The mod interface is young. An AgentTest preflight on every run is advisable.

## Consequences for AgentTest's design (recommendation)

- Use route B, with the binary polled for release, so stubs can be ordered by condition.
- Set `SupportsDirectSubstitution` for Claude Code and drop the echo-prompt rewriting and echo comparison there.
- Decide on the permission mode. `dontAsk` avoids the warning, but tests a different delivery format than auto mode, which our users run. This is the main open design choice.
- Add the free preflight and the guard hook.
- Keep L7 as the fallback if mods become unavailable.
- Synced account skills are downloaded into each new config home, so a test subject can see the developer's personal skills. This happens today as well and deserves its own check.

## Mod source

`mod/.claude-plugin/plugin.json`

```json
{"name":"agenttest-stub","version":"0.0.1","description":"PoC direct stub"}
```

`mod/hooks/hooks.json`

```json
{"modules":["./register.ts"]}
```

`mod/hooks/register.ts`, as run. It contains all tested variants, selected by `POC_MODE` and `POC_WAIT`. Route A is `run`, route B is `step`; `poll` is the default wait. A real mod would keep one route.

```ts
// PoC: answer Agent dispatches from an external program. POC_MODE selects the route:
//   run    tool.run answers with a completed result (no subagent)
//   call   tool.call answers with a completed result (no subagent)
//   inject tool.run answers async_launched, reply follows through $.prompt.submit
//   step   the subagent really starts, but the mod answers its model requests
//   off    hooks only observe

const ZERO = { input_tokens: 0, output_tokens: 0, cache_creation_input_tokens: 0, cache_read_input_tokens: 0 }

// How the reply delay is spent. "process" lets the external program sleep.
async function ask($, details) {
  const wait = (await $.env.get("POC_WAIT")) ?? "poll"
  const ms = wait === "process" ? 0 : 1000 * Number(/DELAY=(\d+)/.exec(details.prompt)?.[1] ?? 0)
  if (wait === "sleep") await $.clock.sleep(ms)
  if (wait === "after") await new Promise((r) => { $.clock.after(ms, r) })
  if (wait === "poll") {
    // Each short program run is a $ call, so it costs no hook budget, and the gap
    // between two runs lets a waiting main turn start.
    const until = (await $.clock.now()) + ms
    while ((await $.clock.now()) < until) await $.process.run([await $.env.get("POC_STUB_EXE"), "wait", "400"])
  }
  if (wait === "http") await $.http.fetch("http://127.0.0.1:" + (await $.env.get("POC_PORT")) + "/?ms=" + ms, { timeoutMs: 600000 })
  if (ms) details = { ...details, prompt: details.prompt.replace(/DELAY=/, "WAITED=") }
  const exe = await $.env.get('POC_STUB_EXE')
  const run = await $.process.run([exe, 'stub'], { stdin: JSON.stringify(details), timeoutMs: 600000 })
  if (run.exitCode !== 0) throw new Error('stub exit ' + run.exitCode + ': ' + run.stderr)
  return run.stdout
}

function details(e) {
  return {
    tool_use_id: e.tool_use_id,
    subagent_type: e.subagent_type,
    description: e.description,
    prompt: e.prompt,
    run_in_background: e.run_in_background,
    agentId: e.agentId,
  }
}

function completed(e, text) {
  return {
    status: 'completed',
    agentId: 'a' + e.tool_use_id.slice(-16).toLowerCase(),
    agentType: e.subagent_type,
    prompt: e.prompt,
    content: [{ type: 'text', text }],
    totalToolUseCount: 0,
    totalDurationMs: 1,
    totalTokens: 0,
    canContinueAgent: false, // drops the SendMessage hint, as for an orchestrator without that tool
    usage: { ...ZERO, server_tool_use: null, service_tier: null, cache_creation: null },
  }
}

export function register(on) {
  // step mode: agentId -> dispatch, filled when agent.spawn settles.
  const spawned = new Map()
  const waiting = new Map()
  const dispatchOf = (id) =>
    spawned.has(id)
      ? Promise.resolve(spawned.get(id))
      : new Promise((resolve) => waiting.set(id, resolve))

  on('session.start', async ($, e, next) => {
    const marker = await $.env.get('POC_MARKER')
    if (marker) await $.fs.write(marker, 'loaded ' + (await $.clock.now()))
    return next(e)
  })

  on('tool.call', { tool: 'Agent' }, async ($, e, next) => {
    if ((await $.env.get('POC_MODE')) !== 'call') return next(e)
    return { result: completed(e, await ask($, details(e))) }
  }).catch(($, e, next) => (next.called ? next(e) : { deny: 'stub hook failed: ' + next.error.message }))

  on('tool.run', { tool: 'Agent' }, async ($, e, next) => {
    const mode = await $.env.get('POC_MODE')
    if (mode === 'run') return { result: completed(e, await ask($, details(e))) }
    if (mode === 'inject') {
      const agentId = 'a' + e.tool_use_id.slice(-16).toLowerCase()
      const outputFile = 'C:\\nowhere\\' + agentId + '.output'
      void ask($, details(e)).then((text) =>
        $.prompt.submit({
          asUser: true,
          wait: false,
          text:
            '<task-notification>\n<task-id>' + agentId + '</task-id>\n<tool-use-id>' + e.tool_use_id +
            '</tool-use-id>\n<status>completed</status>\n<summary>Agent "' + e.description +
            '" finished</summary>\n<result>' + text + '</result>\n</task-notification>',
        }),
      )
      return {
        result: {
          status: 'async_launched', isAsync: true, agentId, description: e.description,
          prompt: e.prompt, outputFile, canReadOutputFile: true,
        },
      }
    }
    return next(e)
  }).catch(($, e, next) => (next.called ? next(e) : { deny: 'stub hook failed: ' + next.error.message }))

  on('agent.spawn', async ($, e, next) => {
    const r = await next(e)
    if (r.agentId) {
      const d = {
        tool_use_id: e.tool_use_id, subagent_type: e.subagentType, description: e.description,
        prompt: e.prompt, run_in_background: e.background, agentId: r.agentId,
        permissionMode: e.permissionMode,
      }
      spawned.set(r.agentId, d)
      const w = waiting.get(r.agentId)
      if (w) w(d)
    }
    return r
  })

  on('turn.step', async function* ($, e, next) {
    if (e.agentId === undefined || (await $.env.get('POC_MODE')) !== 'step') return yield* next(e)
    const usage = { ...ZERO, model: e.model }
    const base = { turnId: e.turnId, index: e.index, usage }
    const dispatch = await dispatchOf(e.agentId)
    // In auto mode a subagent owes its report as a SubagentHandback call.
    const handback = dispatch.permissionMode === 'auto'
    if (e.index > 0) {
      yield { kind: 'text', index: 0, text: 'Done.' }
      yield { kind: 'stop', stopReason: 'end_turn', usage }
      return { ...base, answer: 'Done.', toolUses: [], stopReason: 'end_turn' }
    }
    let text
    try {
      text = await ask($, dispatch)
    } catch (err) {
      // Never fall through to next(e): that would call the real model.
      text = 'STUB-ERROR ' + err.message
    }
    if (handback) {
      const id = 'toolu_stub' + e.agentId
      const json = JSON.stringify({ message: text })
      yield { kind: 'tool', index: 0, id, name: 'SubagentHandback' }
      yield { kind: 'input', index: 0, json }
      yield { kind: 'stop', stopReason: 'tool_use', usage }
      return { ...base, answer: '', toolUses: [{ id, name: 'SubagentHandback', input: { message: text } }], stopReason: 'tool_use' }
    }
    yield { kind: 'text', index: 0, text }
    yield { kind: 'stop', stopReason: 'end_turn', usage }
    return { ...base, answer: text, toolUses: [], stopReason: 'end_turn' }
  }).catch(async function* ($, e, next) {
    // Fail closed: without this a failed or timed-out hook sends the real request.
    if (e.agentId === undefined || (await $.env.get('POC_MODE')) !== 'step') return yield* next(e)
    const text = 'STUB-ERROR ' + next.error.kind + ': ' + next.error.message
    const usage = { ...ZERO, model: e.model }
    yield { kind: 'text', index: 0, text }
    yield { kind: 'stop', stopReason: 'end_turn', usage }
    return { turnId: e.turnId, index: e.index, answer: text, toolUses: [], stopReason: 'end_turn', usage }
  })
}
```

`stub.exe` source (`main.go`)

```go
// PoC stand-in for AgentTest's binary: dispatch JSON on stdin, reply on stdout.
package main

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"regexp"
	"strconv"
	"time"
)

func logLine(v map[string]any) {
	v["t"] = float64(time.Now().UnixMilli()) / 1000
	b, _ := json.Marshal(v)
	f, err := os.OpenFile(os.Getenv("POC_STUB_LOG"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err == nil {
		f.Write(append(b, '\n'))
		f.Close()
	}
}

func main() {
	if len(os.Args) > 2 && os.Args[1] == "serve" { // long-poll helper: holds /?ms=N open for N ms
		http.ListenAndServe("127.0.0.1:"+os.Args[2], http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			n, _ := strconv.Atoi(r.URL.Query().Get("ms"))
			time.Sleep(time.Duration(n) * time.Millisecond)
		}))
		return
	}
	if len(os.Args) > 2 && os.Args[1] == "wait" {
		n, _ := strconv.Atoi(os.Args[2])
		time.Sleep(time.Duration(n) * time.Millisecond)
		return
	}
	raw, _ := io.ReadAll(os.Stdin)
	var in map[string]any
	if err := json.Unmarshal(raw, &in); err != nil {
		fmt.Fprintln(os.Stderr, "bad stdin:", err)
		os.Exit(2)
	}
	prompt, _ := in["prompt"].(string)
	id := "?"
	if m := regexp.MustCompile(`ID=(\w+)`).FindStringSubmatch(prompt); m != nil {
		id = m[1]
	}
	delay := 0
	if m := regexp.MustCompile(`DELAY=(\d+)`).FindStringSubmatch(prompt); m != nil {
		delay, _ = strconv.Atoi(m[1])
	}
	logLine(map[string]any{"at": "start", "id": id, "stdin": in})
	if id == "FAIL" {
		fmt.Fprintln(os.Stderr, "no stub registered")
		os.Exit(3)
	}
	time.Sleep(time.Duration(delay) * time.Second)
	logLine(map[string]any{"at": "end", "id": id})
	// "ž" and the quotes check encoding and escaping.
	fmt.Printf("STUB-REPLY %s \"žluť\" <ok>\nline two of %s", id, id)
}
```

`guard.py`, the PreToolUse hook on `Agent`

```python
"""PreToolUse guard for Agent: refuse the dispatch and end the run unless the mod wrote its marker."""
import json, os, sys
sys.stdin.buffer.read()
if not os.path.exists(os.environ["POC_MARKER"]):
    why = "AGENTTEST-ABORT: stub mod not loaded"
    print(json.dumps({"continue": False, "stopReason": why, "hookSpecificOutput": {
        "hookEventName": "PreToolUse", "permissionDecision": "deny", "permissionDecisionReason": why}}))
```

Launch command:

```text
claude -p --agent orch --model haiku --output-format stream-json --verbose
  --permission-mode default --allowedTools Agent --allowedTools Read
  --strict-mcp-config --debug-file <log> --plugin-dir <mod>
env: CLAUDE_CONFIG_DIR, POC_MODE=step, POC_STUB_EXE, POC_STUB_LOG, POC_MARKER
```
