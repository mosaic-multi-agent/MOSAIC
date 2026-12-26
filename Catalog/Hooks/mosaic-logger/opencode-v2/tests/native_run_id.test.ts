/**
 * Native-mode run identity from the environment: a valid MOSAIC_RUN_ID names the
 * run of a root session from its first record until a MOSAIC dispatch binds the
 * session to a run. The variable alone never selects Runner mode.
 */

import * as nodeFs from "node:fs";
import * as nodePath from "node:path";
import { describe, expect, it, vi } from "vitest";

import { readNativeRunId, readRunnerMode } from "../lib/runner_mode";
import { ROOT, RUN_A, RUN_B, beforePayload, dispatchChild, execution, located, missionPrompt, userInbox } from "./events";
import { useFakeOpencode } from "./fake_opencode";
import type { FakeHost } from "./fake_host";
import { eventually, quiet, useTestEnv } from "./harness";
import {
  allRecords,
  byEvent,
  envelopeProblems,
  invocationOf,
  orchestratorStream,
  runFolders,
  UNKNOWN_RUN,
  type LogRecord,
} from "./log_reader";
import { stepEnded, stepStarted, tokens, toolAfter, toolBefore } from "./step_events";
import { PARENT, PARENT_EXPORT, readBytes, runDir } from "./transcript_support";

vi.setConfig({ testTimeout: 30000 });

const env = useTestEnv();
const fake = useFakeOpencode();

const RUN_C = "20261117T150200Z-1234";
const CHILD = "ses_child0000000000000000001";
const OTHER_ROOT = "ses_root0000000000000000002";

async function startWithRunId(value: string = RUN_A, dir?: string) {
  process.env.MOSAIC_RUN_ID = value;
  return env.start(dir ? { dir } : {});
}

async function modelCall(host: FakeHost, dir: string, messageId: string, session: string = ROOT): Promise<void> {
  await host.emit(stepStarted(dir, session, messageId));
  await host.emit(stepEnded(dir, session, messageId, "tool-calls", tokens(10, 5)));
}

/** A subagent dispatch seen only at its before hook. */
async function dispatch(host: FakeHost, callId: string, prompt: string): Promise<void> {
  await host.fireBefore(beforePayload(ROOT, callId, { agent: "Worker", description: "d", prompt }));
}

const events = (records: LogRecord[]) => records.map((r) => r.event);
const usageIds = (records: LogRecord[]) => byEvent(records, "usage_record").map((r) => r.record_id);
const runsOf = (records: LogRecord[], event: string) => byEvent(records, event).map((r) => r.run_id);

describe("readNativeRunId", () => {
  it("returns a valid run id when no role is set", () => {
    expect(readNativeRunId({ MOSAIC_RUN_ID: RUN_A })).toBe(RUN_A);
  });

  it("treats a blank role as no role", () => {
    expect(readNativeRunId({ MOSAIC_ROLE: "   ", MOSAIC_RUN_ID: RUN_A })).toBe(RUN_A);
  });

  it("reads the process environment when none is given", () => {
    process.env.MOSAIC_RUN_ID = RUN_A;

    expect(readNativeRunId()).toBe(RUN_A);
  });

  it.each(["orchestrator", "subagent", "something-else"])("returns undefined under the role %s", (role) => {
    expect(readNativeRunId({ MOSAIC_ROLE: role, MOSAIC_RUN_ID: RUN_A })).toBeUndefined();
  });

  it.each([
    ["missing", undefined],
    ["empty", ""],
    ["not a run id", "not-a-run"],
    ["upper-case suffix", "20261117T150000Z-ABCD"],
    ["leading space", ` ${RUN_A}`],
    ["trailing newline", `${RUN_A}\n`],
    ["a path", `../${RUN_A}`],
  ])("returns undefined when the value is %s", (_label, value) => {
    expect(readNativeRunId({ MOSAIC_RUN_ID: value })).toBeUndefined();
  });

  it("returns undefined instead of throwing when the environment cannot be read", () => {
    const unreadable = new Proxy({} as Record<string, string | undefined>, {
      get() {
        throw new Error("unreadable");
      },
    });

    expect(readNativeRunId(unreadable)).toBeUndefined();
  });

  it("does not select Runner mode", () => {
    expect(readRunnerMode({ MOSAIC_RUN_ID: RUN_A })).toBeUndefined();
    expect(readNativeRunId({ MOSAIC_RUN_ID: RUN_A })).toBe(RUN_A);
  });
});

describe("session with a run id from the environment, before any dispatch", () => {
  it("puts every record and all usage of several model calls in that run, with no unknown-run folder", async () => {
    const { host, dir } = await startWithRunId();
    await host.emit(userInbox(dir, ROOT, "go"));
    for (const id of ["msg_1", "msg_2", "msg_3"]) await modelCall(host, dir, id);
    await host.fireBefore(toolBefore(ROOT, "call_read", "read", { path: "a" }));
    await host.fireAfter(toolAfter(ROOT, "call_read", "read", "completed"));

    await eventually(() => {
      const records = orchestratorStream(dir, RUN_A);
      expect(usageIds(records)).toEqual(["msg_1", "msg_2", "msg_3"]);
      expect(byEvent(records, "tool_call_end")).toHaveLength(1);
      expect(records.filter((r) => r.run_id !== RUN_A)).toEqual([]);
      expect(records.flatMap(envelopeProblems)).toEqual([]);
    });
    expect(runFolders(dir)).toEqual([RUN_A]);
  });

  it.each([
    ["a user message", async (host: FakeHost, dir: string) => host.emit(userInbox(dir, ROOT, "go"))],
    ["a model step", async (host: FakeHost, dir: string) => modelCall(host, dir, "msg_1")],
    ["a tool call", async (host: FakeHost) => host.fireBefore(toolBefore(ROOT, "call_read", "read", {}))],
  ])("writes run_start then session_start ahead of everything when the first signal is %s", async (_label, signal) => {
    const { host, dir } = await startWithRunId();

    await signal(host, dir);

    await eventually(() => {
      const records = orchestratorStream(dir, RUN_A);
      expect(events(records).slice(0, 2)).toEqual(["run_start", "session_start"]);
      expect(records[0].run_id).toBe(RUN_A);
      expect(records[1].session_id).toBe(ROOT);
      expect(byEvent(records, "run_start")).toHaveLength(1);
      expect(byEvent(records, "session_start")).toHaveLength(1);
    });
    expect(runFolders(dir)).toEqual([RUN_A]);
  });

  it("carries adapter_version on run_start even when the first signal follows activation at once", async () => {
    const workspace = env.workspace();
    nodeFs.mkdirSync(nodePath.join(workspace, ".mosaic"));
    nodeFs.writeFileSync(
      nodePath.join(workspace, ".mosaic", "manifest.yaml"),
      "- ref:\n    kind: hook\n    key: mosaic-logger\n  version: 1.13.0\n",
    );
    const { host, dir } = await startWithRunId(RUN_A, workspace);

    await host.emit(userInbox(dir, ROOT, "go"));

    await eventually(() => {
      expect(byEvent(orchestratorStream(dir, RUN_A), "run_start")[0]?.adapter_version).toBe("1.13.0");
    });
  });

  it("uses the value read at setup, not a later change of the environment", async () => {
    const { host, dir } = await startWithRunId();
    process.env.MOSAIC_RUN_ID = RUN_B;

    await host.emit(userInbox(dir, ROOT, "go"));

    await eventually(() => {
      expect(byEvent(orchestratorStream(dir, RUN_A), "session_start")).toHaveLength(1);
    });
    expect(runFolders(dir)).toEqual([RUN_A]);
  });

  it("gives each root session of the process its own start entries in that run", async () => {
    const { host, dir } = await startWithRunId();

    await host.emit(userInbox(dir, ROOT, "one"));
    await host.emit(userInbox(dir, OTHER_ROOT, "two"));

    await eventually(() => {
      const records = orchestratorStream(dir, RUN_A);
      expect(byEvent(records, "session_start").map((r) => r.session_id)).toEqual([ROOT, OTHER_ROOT]);
      expect(runsOf(records, "run_start")).toEqual([RUN_A, RUN_A]);
    });
    expect(runFolders(dir)).toEqual([RUN_A]);
  });
});

describe("session that ends without a dispatch", () => {
  it.each([
    ["a terminal execution event", "session.execution.succeeded", (_dir: string) => execution(ROOT, "succeeded")],
    ["session deletion", "session.deleted", (dir: string) => located(dir, "session.deleted", { sessionID: ROOT })],
  ])("logs the run starting and ending at %s", async (_label, reason, endEvent) => {
    const { host, dir } = await startWithRunId();
    await host.emit(userInbox(dir, ROOT, "go"));
    await modelCall(host, dir, "msg_1");

    await host.emit(endEvent(dir));

    await eventually(() => {
      const records = orchestratorStream(dir, RUN_A);
      expect(events(records)).toEqual(["run_start", "session_start", "turn", "usage_record", "session_end", "run_end"]);
      expect(records[4].reason).toBe(reason);
      expect(records[5].run_id).toBe(RUN_A);
      expect(records.flatMap(envelopeProblems)).toEqual([]);
    });
    expect(runFolders(dir)).toEqual([RUN_A]);
  });

  it("writes one end pair per quiescent point, with a single start pair", async () => {
    const { host, dir } = await startWithRunId();
    await host.emit(userInbox(dir, ROOT, "round one"));
    await host.emit(execution(ROOT, "succeeded"));

    await host.emit(userInbox(dir, ROOT, "round two"));
    await host.emit(execution(ROOT, "failed"));

    await eventually(() => {
      expect(events(orchestratorStream(dir, RUN_A))).toEqual([
        "run_start",
        "session_start",
        "turn",
        "session_end",
        "run_end",
        "turn",
        "session_end",
        "run_end",
      ]);
    });
  });
});

describe("subagent started from a session with a run id from the environment", () => {
  it.each([
    ["an instance id but no run id", missionPrompt("Worker#1", undefined)],
    ["no MOSAIC identity at all", "Please do the work."],
  ])("logs the records and usage of a subagent whose prompt has %s in the root's run", async (_label, prompt) => {
    const { host, dir } = await startWithRunId();
    await host.emit(userInbox(dir, ROOT, "go"));

    await dispatchChild(host, { dir, parent: ROOT, child: CHILD, callId: "call_1", agent: "Worker", prompt });
    await modelCall(host, dir, "msg_child", CHILD);

    await eventually(() => {
      const invocation = invocationOf(dir, CHILD);
      expect(invocation?.run).toBe(RUN_A);
      expect(invocation?.start?.run_id).toBe(RUN_A);
      expect(usageIds(invocation?.records ?? [])).toEqual(["msg_child"]);
    });
    expect(runFolders(dir)).toEqual([RUN_A]);
    expect(runsOf(allRecords(dir), "run_start")).toEqual([RUN_A]);
  });

  it("uses the run of its own dispatch when that names a run without binding the root", async () => {
    const { host, dir } = await startWithRunId();
    await host.emit(userInbox(dir, ROOT, "go"));

    await dispatchChild(host, {
      dir,
      parent: ROOT,
      child: CHILD,
      callId: "call_1",
      agent: "Worker",
      prompt: `run_id: ${RUN_B}\n\nWork.`,
    });
    await modelCall(host, dir, "msg_root");

    await eventually(() => {
      expect(invocationOf(dir, CHILD)?.run).toBe(RUN_B);
      expect(usageIds(orchestratorStream(dir, RUN_A))).toEqual(["msg_root"]);
    });
    expect(runFolders(dir)).toEqual([RUN_A, RUN_B]);
  });
});

describe("dispatch precedence over the environment run id", () => {
  it("adds no start entry for a dispatch naming the same run, and ends the run once", async () => {
    const { host, dir } = await startWithRunId();
    await host.emit(userInbox(dir, ROOT, "go"));

    await dispatch(host, "call_1", missionPrompt("Worker#1", RUN_A));
    await host.emit(execution(ROOT, "succeeded"));

    await eventually(() => {
      expect(events(orchestratorStream(dir, RUN_A)).slice(-2)).toEqual(["session_end", "run_end"]);
    });
    for (const event of ["run_start", "session_start", "session_end", "run_end"]) {
      expect(byEvent(allRecords(dir), event)).toHaveLength(1);
    }
    expect(runFolders(dir)).toEqual([RUN_A]);
  });

  it("is bound by a dispatch naming the same run, so a later dispatch for another run changes nothing", async () => {
    const { host, dir } = await startWithRunId();
    await host.emit(userInbox(dir, ROOT, "go"));
    await dispatch(host, "call_1", missionPrompt("Worker#1", RUN_A));

    await dispatch(host, "call_2", missionPrompt("Worker#2", RUN_B));
    await modelCall(host, dir, "msg_1");

    await eventually(() => {
      expect(usageIds(orchestratorStream(dir, RUN_A))).toEqual(["msg_1"]);
    });
    expect(runsOf(allRecords(dir), "run_start")).toEqual([RUN_A]);
    expect(byEvent(allRecords(dir), "run_end")).toEqual([]);
    expect(runFolders(dir)).toEqual([RUN_A]);
  });

  it("moves to the run of the first dispatch naming a different one, closing the environment run", async () => {
    const { host, dir } = await startWithRunId();
    await host.emit(userInbox(dir, ROOT, "go"));
    await modelCall(host, dir, "msg_before");

    await dispatch(host, "call_1", missionPrompt("Worker#1", RUN_B));
    await modelCall(host, dir, "msg_after");

    await eventually(() => {
      expect(usageIds(orchestratorStream(dir, RUN_B))).toEqual(["msg_after"]);
    });
    const environmentRun = orchestratorStream(dir, RUN_A);
    expect(events(environmentRun).slice(0, 4)).toEqual(["run_start", "session_start", "turn", "usage_record"]);
    expect(events(environmentRun).at(-1)).toBe("run_end");
    expect(byEvent(environmentRun, "session_end")).toEqual([]);
    expect(usageIds(environmentRun)).toEqual(["msg_before"]);
    const boundRun = orchestratorStream(dir, RUN_B);
    expect(events(boundRun).filter((e) => e === "run_start" || e === "session_start")).toEqual(["run_start", "session_start"]);
    expect(events(boundRun).slice(0, 2)).toEqual(["run_start", "session_start"]);
    expect(runFolders(dir)).toEqual([RUN_A, RUN_B]);
  });

  it("writes the end pair in the bound run, and no second run_end in the environment run", async () => {
    const { host, dir } = await startWithRunId();
    await host.emit(userInbox(dir, ROOT, "go"));
    await dispatch(host, "call_1", missionPrompt("Worker#1", RUN_B));

    await host.emit(execution(ROOT, "succeeded"));

    await eventually(() => {
      expect(events(orchestratorStream(dir, RUN_B)).slice(-2)).toEqual(["session_end", "run_end"]);
    });
    expect(byEvent(orchestratorStream(dir, RUN_A), "run_end")).toHaveLength(1);
    expect(byEvent(allRecords(dir), "session_end")).toHaveLength(1);
  });

  it("starts and closes the environment run first when the dispatch is the session's first signal", async () => {
    const { host, dir } = await startWithRunId();

    await dispatch(host, "call_1", missionPrompt("Worker#1", RUN_B));

    await eventually(() => {
      expect(events(orchestratorStream(dir, RUN_A))).toEqual(["run_start", "session_start", "run_end"]);
      expect(events(orchestratorStream(dir, RUN_B)).slice(0, 2)).toEqual(["run_start", "session_start"]);
    });
    expect(runFolders(dir)).toEqual([RUN_A, RUN_B]);
  });

  it("ignores a later dispatch naming a third run", async () => {
    const { host, dir } = await startWithRunId();
    await host.emit(userInbox(dir, ROOT, "go"));
    await dispatch(host, "call_1", missionPrompt("Worker#1", RUN_B));

    await dispatch(host, "call_2", missionPrompt("Worker#2", RUN_C));
    await modelCall(host, dir, "msg_1");

    await eventually(() => {
      expect(usageIds(orchestratorStream(dir, RUN_B))).toEqual(["msg_1"]);
    });
    expect(runsOf(allRecords(dir), "run_start")).toEqual([RUN_A, RUN_B]);
    expect(runsOf(allRecords(dir), "run_end")).toEqual([RUN_A]);
    expect(runFolders(dir)).toEqual([RUN_A, RUN_B]);
  });

  it("logs a subagent started without a run id in the bound run", async () => {
    const { host, dir } = await startWithRunId();
    await host.emit(userInbox(dir, ROOT, "go"));
    await dispatch(host, "call_1", missionPrompt("Worker#1", RUN_B));

    await dispatchChild(host, {
      dir,
      parent: ROOT,
      child: CHILD,
      callId: "call_2",
      agent: "Worker",
      prompt: missionPrompt("Worker#2", undefined),
    });

    await eventually(() => {
      expect(invocationOf(dir, CHILD)?.run).toBe(RUN_B);
    });
    expect(runFolders(dir)).toEqual([RUN_A, RUN_B]);
  });
});

describe("missing or malformed value", () => {
  it.each([
    ["missing", undefined],
    ["empty", ""],
    ["not a run id", "not-a-run"],
    ["upper-case suffix", "20261117T150000Z-ABCD"],
    ["surrounded by spaces", ` ${RUN_A} `],
  ])("logs to unknown-run until a dispatch binds when the value is %s", async (_label, value) => {
    if (value !== undefined) process.env.MOSAIC_RUN_ID = value;
    const { host, dir } = await env.start();
    await host.emit(userInbox(dir, ROOT, "go"));
    await modelCall(host, dir, "msg_before");
    await quiet();
    expect(runFolders(dir)).toEqual([UNKNOWN_RUN]);
    expect(byEvent(allRecords(dir), "run_start")).toEqual([]);

    await dispatch(host, "call_1", missionPrompt("Worker#1", RUN_B));
    await modelCall(host, dir, "msg_after");

    await eventually(() => {
      expect(usageIds(orchestratorStream(dir, RUN_B))).toEqual(["msg_after"]);
    });
    expect(usageIds(orchestratorStream(dir, UNKNOWN_RUN))).toEqual(["msg_before"]);
    expect(runsOf(allRecords(dir), "run_start")).toEqual([RUN_B]);
    expect(byEvent(allRecords(dir), "run_end")).toEqual([]);
  });
});

describe("what the variable does not change", () => {
  it("exports the orchestrator transcript of a never-dispatching session under the known-run names", async () => {
    fake.serve(PARENT, PARENT_EXPORT);
    const { host, dir } = await startWithRunId();
    await host.emit(userInbox(dir, PARENT, "talk"));

    await host.emit(execution(PARENT, "succeeded"));

    const raw = nodePath.join(runDir(dir), "00_orchestrator_session.raw");
    await eventually(() => expect(readBytes(raw)?.equals(PARENT_EXPORT)).toBe(true), 8000);
    expect(runFolders(dir)).toEqual([RUN_A]);
  });

  it("writes no run entries under a Runner role", async () => {
    process.env.MOSAIC_ROLE = "orchestrator";
    const { host, dir } = await startWithRunId();

    await host.emit(userInbox(dir, ROOT, "consult"));
    await host.emit(execution(ROOT, "succeeded"));

    await eventually(() => {
      expect(byEvent(orchestratorStream(dir, RUN_A), "session_end")).toHaveLength(1);
    });
    expect(byEvent(allRecords(dir), "run_start")).toEqual([]);
    expect(byEvent(allRecords(dir), "run_end")).toEqual([]);
  });
});
