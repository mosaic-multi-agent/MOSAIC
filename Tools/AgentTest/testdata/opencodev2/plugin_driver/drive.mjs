// Test driver: loads a generated V2 interceptor plugin under a fake host,
// replays a scripted scenario and writes a JSON result file. Usage:
//   node drive.mjs <pluginPath> <scenarioPath> <resultPath>
//
// The fake host offers tool replacement (ctx.tool.transform) of the subagent
// and execute tools, execute.before hooks, an agent list,
// a permission check, message delivery (ctx.session.synthetic) and the idle
// hook that decides when a session ends.
import { readFileSync, writeFileSync, renameSync, existsSync } from "node:fs";
import { dirname, join } from "node:path";
import { pathToFileURL } from "node:url";

const [pluginPath, scenarioPath, resultPath] = process.argv.slice(2);
const scenario = JSON.parse(readFileSync(scenarioPath, "utf8"));
const scenarioDir = dirname(scenario.logPath);

// Anything the plugin writes to stdout or stderr is recorded, not printed.
const writes = [];
for (const stream of [process.stdout, process.stderr]) {
  stream.write = (chunk) => {
    writes.push(String(chunk));
    return true;
  };
}

// With clampMs set, every long timer of the plugin fires after clampMs, so
// that its time limits can be reached without waiting for them.
const realSetTimeout = globalThis.setTimeout;
if (scenario.clampMs > 0) {
  globalThis.setTimeout = (fn, ms, ...args) =>
    realSetTimeout(fn, ms >= 5000 ? scenario.clampMs : ms, ...args);
}

const sleep = (ms) => new Promise((resolve) => realSetTimeout(resolve, ms));
async function waitFor(condition, timeoutMs) {
  const deadline = Date.now() + timeoutMs;
  while (!condition() && Date.now() < deadline) await sleep(20);
  return condition();
}
const logCount = () =>
  existsSync(scenario.logPath)
    ? readFileSync(scenario.logPath, "utf8").split("\n").filter(Boolean).length
    : 0;
const copy = (value) => (value === undefined ? null : JSON.parse(JSON.stringify(value)));
const message = (e) => (e && e.message !== undefined ? String(e.message) : String(e));

const result = {
  steps: [],
  executions: {},
  deliveries: [],
  permissions: [],
  nativeCalls: 0,
  executeToolRuns: [],
  markerBeforeReplace: false,
  markerAtReplace: "",
  writes,
  importError: "",
};

// The subagent tool as the host defines it.
const definition = () => ({
  name: "subagent",
  description: "Launch a subagent. Available agents: worker, checker.",
  parameters: { type: "object", properties: { agent: { type: "string" }, prompt: { type: "string" } } },
});
const nativeExecute = async () => {
  result.nativeCalls++;
  return { output: { sessionID: "ses_native", status: "running", output: "native" }, content: "native" };
};
const subagentTool = { ...definition(), execute: nativeExecute };
result.definitionBefore = definition();

// The code mode tool, which runs a program that can call the host's API.
const executeTool = {
  name: "execute",
  description: "Run a program.",
  parameters: { type: "object", properties: { code: { type: "string" } } },
  execute: async (input) => {
    result.executeToolRuns.push(copy(input));
    return { output: "ran", content: "ran" };
  },
};

const executeDefinition = () => {
  const { execute: _, ...definitionOnly } = executeTool;
  return copy(definitionOnly);
};
result.executeDefinitionBefore = executeDefinition();

const markerText = () =>
  scenario.markerPath && existsSync(scenario.markerPath) ? readFileSync(scenario.markerPath, "utf8") : "";

const beforeHooks = [];
const idleHooks = [];
// How many times the editor callback has run.
let edits = 0;
const ctx = {
  agent: {
    list: async () => (scenario.wrappedAgentList ? { data: copy(scenario.agents) } : copy(scenario.agents)),
  },
  permission: {
    assert: async (request) => {
      result.permissions.push(copy(request));
      if ((request.resources || []).some((r) => (scenario.denied || []).includes(r))) {
        throw new Error("Permission denied: subagent");
      }
    },
  },
  session: {
    synthetic: async (args) => {
      result.deliveries.push(copy(args));
    },
    hook: async (name, callback) => {
      if (name === "experimental.idle") idleHooks.push(callback);
      return {};
    },
  },
  event: {
    subscribe: (options) => ({
      async *[Symbol.asyncIterator]() {
        await new Promise((resolve) => {
          if (options && options.signal) options.signal.addEventListener("abort", resolve);
        });
      },
    }),
  },
};
if (!scenario.noToolHost) {
  ctx.tool = {
    hook: async (name, callback) => {
      if (name === "execute.before") beforeHooks.push(callback);
      return {};
    },
    // The host runs the editor callback some time after transform returns.
    // Updating a tool it does not have is silently ignored.
    transform: async (edit) => {
      if (scenario.transformNeverRuns) return {};
      realSetTimeout(() => {
        result.markerBeforeReplace = markerText() !== "";
        edit({
          update: (name, change) => {
            if (name === "subagent" && !scenario.noSubagentTool) change(subagentTool);
            if (name === "execute") change(executeTool);
          },
        });
        result.markerAtReplace = markerText();
        edits++;
      }, scenario.transformDelayMs ?? 90);
      return {};
    },
  };
}

const idles = {};

async function execute(step) {
  const record = { threw: null, result: null };
  result.executions[step.label] = record;
  const context = {
    sessionID: step.sessionID,
    id: step.id,
    agent: "orchestrator",
    messageID: "msg_1",
    progress: async () => {},
  };
  // A sessionID of the form "$label" means the session that dispatch reported.
  const input = copy(step.input);
  if (typeof input.sessionID === "string" && input.sessionID.startsWith("$")) {
    const earlier = result.executions[input.sessionID.slice(1)];
    input.sessionID = earlier?.result?.metadata?.sessionID ?? "ses_unresolved";
  }
  let settled = false;
  const run = (async () => subagentTool.execute(input, context))().then(
    (value) => {
      record.result = copy(value);
      settled = true;
    },
    (e) => {
      record.threw = message(e);
      settled = true;
    },
  );
  await Promise.race([run, sleep(30000)]);
  if (!settled) record.threw = "execute did not return";
}

// runCode makes one call of the execute tool as the host does: the before hooks
// may change the input or reject the call, then the tool runs.
async function runCode(step) {
  const record = { threw: null, result: null };
  result.executions[step.label] = record;
  const context = { sessionID: step.sessionID, id: step.id, agent: "orchestrator", messageID: "msg_1", progress: async () => {} };
  const event = { tool: "execute", ...context, callID: step.id, input: copy(step.input) };
  try {
    for (const hook of beforeHooks) await hook(event);
    record.result = copy(await executeTool.execute(event.input, context));
  } catch (e) {
    record.threw = message(e);
  }
}

function startIdle(step) {
  const entry = { resolved: false };
  idles[step.label] = entry;
  Promise.all(idleHooks.map((hook) => hook({ sessionID: step.sessionID }))).then(
    () => (entry.resolved = true),
    () => (entry.resolved = true),
  );
}

async function runStep(step, cleanup) {
  const record = { kind: step.kind, resolved: false };
  if (step.kind === "execute") {
    await execute(step);
  } else if (step.kind === "code") {
    await runCode(step);
  } else if (step.kind === "release") {
    // Renamed into place, so that a polling fake never reads a partial file.
    const target = join(scenarioDir, "release-" + step.id);
    writeFileSync(target + ".tmp", step.answer);
    renameSync(target + ".tmp", target);
    if (step.deliveries > 0) await waitFor(() => result.deliveries.length >= step.deliveries, 15000);
  } else if (step.kind === "awaitDeliveries") {
    await waitFor(() => result.deliveries.length >= step.deliveries, 30000);
  } else if (step.kind === "idle") {
    startIdle(step);
  } else if (step.kind === "waitIdle") {
    await waitFor(() => idles[step.label].resolved, step.ms);
    record.resolved = idles[step.label].resolved;
  } else if (step.kind === "sleep") {
    await sleep(step.ms);
  } else if (step.kind === "cleanup") {
    if (typeof cleanup === "function") await cleanup();
  }
  record.calls = logCount();
  record.deliveries = result.deliveries.length;
  return record;
}

try {
  let plugin;
  try {
    plugin = (await import(pathToFileURL(pluginPath).href)).default;
  } catch (e) {
    result.importError = String((e && e.code) || "") + " " + String((e && e.message) || e);
  }
  if (plugin) {
    result.id = plugin.id;
    let cleanup;
    try {
      cleanup = await plugin.setup(ctx);
    } catch (e) {
      result.setupError = message(e);
    }
    const replaceable = !scenario.noToolHost && !scenario.noSubagentTool && !scenario.transformNeverRuns;
    if (replaceable) await waitFor(() => subagentTool.execute !== nativeExecute, 2000);
    else await sleep(500);
    result.replaced = subagentTool.execute !== nativeExecute;
    result.logAfterSetup = logCount();
    // Sets the plugin up again, so that its marker is written again each time.
    for (let i = 0; i < (scenario.repeatSetups ?? 0); i++) {
      const before = edits;
      await plugin.setup(ctx);
      await waitFor(() => edits > before, 10000);
    }
    result.edits = edits;
    for (const step of scenario.steps) result.steps.push(await runStep(step, cleanup));
    const { execute: _, ...after } = subagentTool;
    result.definitionAfter = after;
    result.executeDefinitionAfter = executeDefinition();
  }
} finally {
  writeFileSync(resultPath, JSON.stringify(result));
  process.exit(0);
}
