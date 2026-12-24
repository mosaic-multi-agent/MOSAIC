/**
 * The wrapper the harness puts around a subagent reply: both forms are removed
 * from the recorded reply, and anything else is recorded whole.
 */

import * as nodePath from "node:path";
import { describe, expect, it } from "vitest";

import { wakeUpResponse } from "../lib/invocations";
import { ROOT, RUN_A, dispatchChild, missionPrompt, userInbox, wakeUp, wrapBackgroundResult, wrapWakeUp } from "./events";
import { LOGS, invocationOf, readText } from "./log_reader";
import { eventually, useTestEnv } from "./harness";

const env = useTestEnv();
const CHILD = "ses_child00000000000000e01";
const REPLY = '{"status_code": "SUCCESS", "agent_instance_id": "worker#1"}';
const UNESCAPED = 'say "hi" & <go>';
const TAG_LIKE_REPLY = [
  "Use <b>bold</b> and a -> b.",
  '<background-result kind="subagent" description="nested">',
  "</background-result>",
  '<subagent sessionID="x">inner</subagent>',
  "done >",
].join("\n");

type Wrap = (child: string, state: string, body: string, description?: string) => string;

const FORMS: [string, Wrap][] = [
  ["<subagent>", wrapWakeUp],
  ["<background-result>", wrapBackgroundResult],
];

describe.each(FORMS)("a reply wrapped in %s", (_form, wrap) => {
  it("is returned without the wrapper", () => {
    expect(wakeUpResponse(wrap(CHILD, "completed", REPLY, "FAST step 1"))).toBe(REPLY);
  });

  it("is unwrapped when the description holds unescaped quotes, < and >", () => {
    expect(wakeUpResponse(wrap(CHILD, "completed", REPLY, UNESCAPED))).toBe(REPLY);
  });

  it("is unwrapped when a lone quote in the description is followed by >", () => {
    expect(wakeUpResponse(wrap(CHILD, "completed", REPLY, 'check 5" > 4'))).toBe(REPLY);
  });

  it("keeps tag-like text inside the reply", () => {
    expect(wakeUpResponse(wrap(CHILD, "completed", TAG_LIKE_REPLY, UNESCAPED))).toBe(TAG_LIKE_REPLY);
  });

  it("loses only the one line break next to each tag", () => {
    expect(wakeUpResponse(wrap(CHILD, "completed", "\nbody line\n"))).toBe("\nbody line\n");
  });

  it("is unwrapped when white space follows the closing tag", () => {
    expect(wakeUpResponse(`${wrap(CHILD, "completed", REPLY)}\n  \n`)).toBe(REPLY);
  });

  it("is empty when the wrapped body is empty", () => {
    expect(wakeUpResponse(wrap(CHILD, "completed", "", UNESCAPED))).toBe("");
  });

  it.each([
    ["text before the wrapper", (wrapped: string) => `note: ${wrapped}`],
    ["text after the closing tag", (wrapped: string) => `${wrapped}\nand more`],
    ["no closing tag", (wrapped: string) => wrapped.slice(0, wrapped.lastIndexOf("</"))],
  ])("is kept whole with %s", (_label, alter) => {
    const text = alter(wrap(CHILD, "completed", REPLY));
    expect(wakeUpResponse(text)).toBe(text);
  });
});

describe("text that is not a subagent reply wrapper", () => {
  it.each([
    ["plain text", "plain text without the wrapper"],
    ["a background result of another kind", `<background-result kind="shell" sessionID="${CHILD}">\n${REPLY}\n</background-result>`],
    ["a background result closed by the other form", `<background-result kind="subagent" sessionID="${CHILD}">\n${REPLY}\n</subagent>`],
    ["a subagent tag closed by the other form", `<subagent sessionID="${CHILD}">\n${REPLY}\n</background-result>`],
  ])("keeps %s whole", (_label, text) => {
    expect(wakeUpResponse(text)).toBe(text);
  });

  it("still unwraps a single-line <subagent> wrapper", () => {
    expect(wakeUpResponse(`<subagent sessionID="${CHILD}" state="completed">short</subagent>`)).toBe("short");
  });
});

describe.each(FORMS)("recording a reply wrapped in %s", (_form, wrap) => {
  it("logs only the reply in the response field, the status code and 02_output.md", async () => {
    const { host, dir } = await env.start();
    await host.emit(userInbox(dir, ROOT, "go"));
    const prompt = missionPrompt("Worker#1", RUN_A);
    await dispatchChild(host, { dir, parent: ROOT, child: CHILD, callId: "call_w1", agent: "Worker", prompt });

    await host.emit(wakeUp(ROOT, CHILD, "Worker", "completed", wrap(CHILD, "completed", REPLY, UNESCAPED)));

    await eventually(() => {
      const end = invocationOf(dir, CHILD)?.end;
      expect(end?.response).toBe(REPLY);
      expect(end?.status_code).toBe("SUCCESS");
      const output = readText(nodePath.join(dir, LOGS, RUN_A, "Worker#1", "02_output.md"));
      expect(output).toContain(`\n## Response\n\n${REPLY}\n`);
      expect(output).not.toContain(`sessionID="${CHILD}"`);
    });
  });
});
