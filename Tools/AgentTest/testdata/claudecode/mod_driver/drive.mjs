// Test driver: loads a generated Claude Code mod under a fake host, replays a
// scripted scenario against the registered handlers and writes a JSON result
// file. Usage:
//   node drive.mjs <modDir> <scenarioPath> <resultPath>
//
// It imitates the host behaviour that matters for safety:
//   - a handler that throws or overruns is replaced by its .catch handler, and
//     without one the real model answers (fail open);
//   - a .catch handler that itself throws is skipped the same way (fail open);
//   - with the scenario's failFaultWrites, writing a harness fault file
//     rejects; with failLog, $.ui.log throws;
//   - the time limit counts a handler's own time only, not time inside $ calls
//     (clock.sleep does count);
//   - $.process.run is limited by the smaller of its timeoutMs and the
//     scenario's processLimitMs, and rejects when it is exceeded;
//   - with the scenario's abortCalls, one chosen $.process.run of a dispatch
//     rejects, as when the host ends the waiting call.
import { readFileSync, writeFileSync, existsSync, mkdirSync, statSync, readdirSync } from "node:fs";
import { basename, dirname, join } from "node:path";
import { spawn } from "node:child_process";
import { pathToFileURL } from "node:url";

const [modDir, scenarioPath, resultPath] = process.argv.slice(2);
const scenario = JSON.parse(readFileSync(scenarioPath, "utf8"));

const sleep = (ms) => new Promise((resolve) => setTimeout(resolve, ms));

const result = {
  events: [],
  turns: {},
  modelCalls: [],
  toolCalls: [],
  markerAttempts: [],
  markerWrites: 0,
  markerWriteFailures: 0,
  rejectedFaultWrites: [],
  loadError: "",
  stepError: "",
};

// ---- registration ----------------------------------------------------------

const registry = {};
function on(event, matcher, handler) {
  const entry = {
    handler: typeof matcher === "function" ? matcher : handler,
    matcher: typeof matcher === "function" ? null : matcher,
    catcher: null,
  };
  (registry[event] ||= []).push(entry);
  const chain = {
    catch(fn) {
      entry.catcher = fn;
      return chain;
    },
  };
  return chain;
}

// ---- the $ object ----------------------------------------------------------

const callCounts = {};

// abortFor returns the scripted rejection of this process call, if any.
function abortFor(stdin = "") {
  for (const abort of scenario.abortCalls || []) {
    if (!stdin.includes(abort.toolUseID)) continue;
    callCounts[abort.toolUseID] = (callCounts[abort.toolUseID] || 0) + 1;
    if (callCounts[abort.toolUseID] !== abort.onCall) return null;
    const error = new Error(abort.message || "");
    if (abort.name) error.name = abort.name;
    return error;
  }
  return null;
}

function runProcess(argv, options = {}) {
  const abort = abortFor(options.stdin);
  if (abort) return Promise.reject(abort);
  const limit = Math.min(options.timeoutMs ?? 30000, scenario.processLimitMs ?? 20000);
  return new Promise((resolve, reject) => {
    const child = spawn(argv[0], argv.slice(1), {
      cwd: options.cwd,
      env: { ...process.env, ...(options.env || {}) },
    });
    let stdout = "";
    let stderr = "";
    let timedOut = false;
    const timer = setTimeout(() => {
      timedOut = true;
      child.kill();
    }, limit);
    child.stdout.on("data", (chunk) => (stdout += chunk));
    child.stderr.on("data", (chunk) => (stderr += chunk));
    child.stdin.on("error", () => {});
    const settle = (exitCode) => {
      clearTimeout(timer);
      if (timedOut) reject(new Error("process.run: timed out after " + limit + " ms"));
      else resolve({ exitCode, stdout, stderr, isStdoutTruncated: false, isStderrTruncated: false });
    };
    child.on("error", (error) => {
      clearTimeout(timer);
      if (scenario.rejectUnstartable) reject(error);
      else resolve({ exitCode: 1, stdout: "", stderr: String(error.message), isStdoutTruncated: false, isStderrTruncated: false });
    });
    child.on("close", settle);
    if (options.stdin !== undefined) child.stdin.end(options.stdin);
    else child.stdin.end();
  });
}

const isMarker = (path) => /[\\/]plugin-active\.json$/.test(path);

// failMarkerWrite records each write of the marker and rejects it for the
// scenario's markerFailMs after the first one, -1 for ever.
function failMarkerWrite(path) {
  if (!isMarker(path) || !scenario.markerFailMs) return;
  const now = Date.now();
  result.markerAttempts.push(now);
  if (scenario.markerFailMs < 0 || now - result.markerAttempts[0] < scenario.markerFailMs) {
    throw new Error("fs.write: EPERM: operation not permitted");
  }
}

function writeFile(path, content) {
  failMarkerWrite(path);
  if (scenario.failFaultWrites && /[\\/]harness-faults[\\/]/.test(path)) {
    result.rejectedFaultWrites.push(basename(path));
    throw new Error("fs.write: permission denied");
  }
  mkdirSync(dirname(path), { recursive: true });
  writeFileSync(path, content);
}

// countedWrite is writeFile, counting how the writes of the marker end.
function countedWrite(path, content) {
  try {
    writeFile(path, content);
  } catch (error) {
    if (isMarker(path)) result.markerWriteFailures++;
    throw error;
  }
  if (isMarker(path)) result.markerWrites++;
}

// makeHost returns the $ object of one handler invocation. meter.calls counts
// the $ calls in flight, during which no own time passes.
function makeHost(meter) {
  const call = async (work) => {
    meter.calls++;
    try {
      return await work();
    } finally {
      meter.calls--;
    }
  };
  return {
    process: { run: (argv, options) => call(() => runProcess(argv, options)) },
    fs: {
      write: (path, content) => call(() => countedWrite(path, content)),
      read: (path) => call(() => readFileSync(path, "utf8")),
      exists: (path) => call(() => existsSync(path)),
      stat: (path) => call(() => statSync(path)),
      list: (path) => call(() => readdirSync(path)),
    },
    env: { get: (name) => call(() => process.env[name]) },
    clock: {
      now: () => call(() => Date.now()),
      sleep: (ms) => sleep(ms), // counts as own time
      after: (ms, fn) => setTimeout(fn, ms),
    },
    ui: {
      log: () => {
        if (scenario.failLog) throw new Error("ui.log: unavailable");
      },
    },
  };
}

// ---- invocation ------------------------------------------------------------

class Overrun extends Error {}

// watchdog rejects when the handler's own time exceeds the hook limit or when
// the scenario forces an overrun.
function watchdog(meter, forcedAfterMs) {
  let timer;
  const started = Date.now();
  const promise = new Promise((_, reject) => {
    let own = 0;
    timer = setInterval(() => {
      if (meter.calls === 0 && !meter.inNext) own += 20;
      const forced = forcedAfterMs && Date.now() - started >= forcedAfterMs;
      if (forced || own > (scenario.budgetMs ?? 40000)) reject(new Overrun("hook exceeded its time limit"));
    }, 20);
  });
  promise.catch(() => {});
  return { promise, stop: () => clearInterval(timer) };
}

function failure(error) {
  return {
    kind: error instanceof Overrun ? "timeout" : "error",
    message: error instanceof Overrun ? undefined : String((error && error.message) || error),
  };
}

// drain runs a turn.step handler or generator to its end, collecting chunks.
async function drain(value, chunks, guard) {
  if (value && typeof value.next === "function") {
    for (;;) {
      const step = await (guard ? Promise.race([value.next(), guard]) : value.next());
      if (step.done) return step.value;
      chunks.push(step.value);
    }
  }
  return guard ? Promise.race([value, guard]) : value;
}

async function invokeTurn(entries, index, e, record, forcedAfterMs) {
  const model = async function* () {
    result.modelCalls.push({ agentId: e.agentId ?? "" });
    record.modelCalled = true;
    yield { kind: "text", index: 0, text: "REAL-MODEL" };
    return { turnId: e.turnId, index: e.index, answer: "REAL-MODEL", toolUses: [], stopReason: "end_turn" };
  };
  if (index >= entries.length) return model();

  const entry = entries[index];
  const meter = { calls: 0, inNext: false };
  const next = (ev = e) => {
    next.called = true;
    return (async function* () {
      meter.inNext = true;
      try {
        return yield* await invokeTurn(entries, index + 1, ev, record);
      } finally {
        meter.inNext = false;
      }
    })();
  };
  next.called = false;

  return (async function* () {
    const chunks = [];
    const guard = watchdog(meter, forcedAfterMs);
    let outcome;
    try {
      outcome = await drain(entry.handler(makeHost(meter), e, next), chunks, guard.promise);
    } catch (error) {
      chunks.length = 0;
      if (entry.catcher) {
        next.error = failure(error);
        try {
          outcome = await drain(entry.catcher(makeHost(meter), e, next), chunks);
        } catch {
          chunks.length = 0;
          outcome = await drain(next(e), chunks);
        }
      } else {
        outcome = await drain(next(e), chunks);
      }
    } finally {
      guard.stop();
    }
    yield* chunks;
    return outcome;
  })();
}

// invokePlain runs the handlers of an event that is not a stream.
async function invokePlain(entries, index, e, base) {
  if (index >= entries.length) return base(e);
  const entry = entries[index];
  const next = (ev = e) => {
    next.called = true;
    return invokePlain(entries, index + 1, ev, base);
  };
  next.called = false;
  const meter = { calls: 0, inNext: false };
  try {
    return await entry.handler(makeHost(meter), e, next);
  } catch (error) {
    if (!entry.catcher) return next(e);
    next.error = failure(error);
    try {
      return await entry.catcher(makeHost(meter), e, next);
    } catch {
      return next(e);
    }
  }
}

// ---- scenario steps --------------------------------------------------------

const pending = {};
let finished = 0;

function startTurn(step) {
  const e = {
    turnId: "turn-" + step.name,
    index: step.index ?? 0,
    model: "subject-model",
    messages: [],
  };
  if (step.agentId) e.agentId = step.agentId;
  const record = { text: "", answer: "", modelCalled: false, order: 0, done: false, error: "" };
  result.turns[step.name] = record;
  pending[step.name] = (async () => {
    try {
      const chunks = [];
      const stream = await invokeTurn(registry["turn.step"] || [], 0, e, record, step.overrunAfterMs);
      const outcome = await drain(stream, chunks);
      record.text = chunks.filter((c) => c.kind === "text").map((c) => c.text).join("");
      record.answer = (outcome && outcome.answer) || "";
      record.stopReason = (outcome && outcome.stopReason) || "";
    } catch (error) {
      record.error = String((error && error.stack) || error);
    }
    record.done = true;
    record.order = ++finished;
  })();
}

function spawnAgent(step) {
  const e = {
    tool_use_id: step.toolUseID,
    subagentType: step.agentType,
    description: "do the work",
    prompt: "do the work",
    background: !!step.background,
    permissionMode: "dontAsk",
  };
  const run = observe("agent.spawn", e, async () => {
    if (step.settleAfterMs) await sleep(step.settleAfterMs);
    return { model: "subject-model", agentId: step.agentId };
  });
  return step.settleAfterMs ? undefined : run;
}

// observe runs the handlers of one non-stream event and records whether the event
// reached the host, and the host's result came back, unchanged.
async function observe(event, e, host) {
  const sent = JSON.stringify(e);
  let forwarded;
  let returned;
  const outcome = await invokePlain(registry[event] || [], 0, e, async (ev) => {
    forwarded = JSON.stringify(ev);
    const value = await host(ev);
    returned = JSON.stringify(value);
    return value;
  });
  result.toolCalls.push({
    event,
    forwardedUnchanged: forwarded === sent,
    resultUnchanged: returned !== undefined && JSON.stringify(outcome) === returned,
  });
}

const logLines = () =>
  existsSync(scenario.logPath) ? readFileSync(scenario.logPath, "utf8").split("\n").filter(Boolean) : [];

const callsFor = (toolUseID) =>
  logLines().filter((line) => JSON.parse(line).stdin.includes(toolUseID)).length;

async function runStep(step) {
  switch (step.kind) {
    case "sessionStart":
      await observe("session.start", { source: "startup" }, async () => ({ started: true }));
      break;
    case "spawn":
      await spawnAgent(step);
      break;
    case "turn":
      startTurn(step);
      break;
    case "await": {
      const limit = sleep(20000).then(() => {
        throw new Error("turn " + step.name + " did not finish");
      });
      await Promise.race([pending[step.name], limit]);
      break;
    }
    case "waitCalls": {
      const deadline = Date.now() + 20000;
      while (callsFor(step.toolUseID) < step.count) {
        if (Date.now() > deadline) throw new Error("too few calls for " + step.toolUseID);
        await sleep(20);
      }
      break;
    }
    case "sleep":
      await sleep(step.ms);
      break;
    case "open":
      writeFileSync(join(dirname(scenario.logPath), "open-" + step.toolUseID), "");
      break;
    case "tool": {
      // The dispatch tool itself must reach the host, and answer, unchanged.
      for (const event of ["tool.call", "tool.run"]) {
        const e = { tool: "Agent", tool_use_id: step.toolUseID, subagent_type: "Worker", prompt: "do the work" };
        await observe(event, e, async () => ({ result: "genuine" }));
      }
      break;
    }
    default:
      throw new Error("unknown step " + step.kind);
  }
}

try {
  try {
    const hooksDir = join(modDir, "hooks");
    const declared = JSON.parse(readFileSync(join(hooksDir, "hooks.json"), "utf8")).modules;
    for (const name of declared) {
      const loaded = await import(pathToFileURL(join(hooksDir, name)).href);
      loaded.register(on);
    }
  } catch (error) {
    result.loadError = String((error && error.code) || "") + " " + String((error && error.message) || error);
  }
  if (!result.loadError) {
    result.events = Object.keys(registry);
    try {
      for (const step of scenario.steps) await runStep(step);
    } catch (error) {
      result.stepError = String((error && error.stack) || error);
    }
  }
} finally {
  writeFileSync(resultPath, JSON.stringify(result));
  process.exit(0);
}
