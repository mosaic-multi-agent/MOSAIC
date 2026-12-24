/**
 * The shared test setup itself: tests never reach the `opencode` installed on
 * the machine, PATH is restored afterwards, and temp folder removal tolerates a
 * folder that Windows releases late without hiding one that stays locked.
 */

import { spawn, type ChildProcess } from "node:child_process";
import * as nodeFs from "node:fs";
import * as nodeOs from "node:os";
import * as nodePath from "node:path";
import { afterAll, describe, expect, it } from "vitest";

import { useFakeOpencode } from "./fake_opencode";
import { STAND_IN_MARKER, useTestEnv } from "./harness";
import { removeTempDir } from "./temp_dirs";

const WINDOWS = process.platform === "win32";

/** The file a shell would start for `name`, found by looking only; nothing is run. */
function resolveOnPath(name: string): string | undefined {
  const extensions = WINDOWS ? (process.env.PATHEXT ?? ".COM;.EXE;.BAT;.CMD").split(";") : [""];
  for (const dir of (process.env.PATH ?? "").split(nodePath.delimiter).filter(Boolean)) {
    for (const extension of extensions) {
      const file = nodePath.join(dir, name + extension);
      if (nodeFs.existsSync(file) && nodeFs.statSync(file).isFile()) return file;
    }
  }
  return undefined;
}

describe("the shared test environment", () => {
  const pathBefore = process.env.PATH;
  afterAll(() => {
    expect(process.env.PATH).toBe(pathBefore);
  });

  describe("on its own", () => {
    useTestEnv();

    it("resolves `opencode` to a stand-in, not to an installed command", () => {
      const found = resolveOnPath("opencode");

      expect(found).toBeDefined();
      expect(nodeFs.readFileSync(found as string, "utf-8")).toContain(STAND_IN_MARKER);
    });
  });

  describe("followed by the transcript stand-in", () => {
    useTestEnv();
    useFakeOpencode();

    it("leaves the transcript stand-in in front", () => {
      const found = resolveOnPath("opencode");

      expect(found).toBeDefined();
      expect(nodeFs.readFileSync(found as string, "utf-8")).toContain("fake_opencode.mjs");
    });
  });
});

/** A process whose working directory is `dir`, which keeps Windows from removing it until it ends. */
async function holdFolder(dir: string, lifetimeMs: number): Promise<ChildProcess> {
  const script = `process.stdout.write("up"); setTimeout(() => {}, ${lifetimeMs});`;
  const child = spawn(process.execPath, ["-e", script], { cwd: dir, stdio: ["ignore", "pipe", "ignore"] });
  await new Promise((resolve) => child.stdout?.once("data", resolve));
  return child;
}

async function end(child: ChildProcess): Promise<void> {
  if (child.exitCode !== null || child.signalCode !== null) return;
  const exited = new Promise((resolve) => child.once("exit", resolve));
  child.kill();
  await exited;
}

// Only Windows refuses to remove a folder that is a process's working directory.
describe.skipIf(!WINDOWS)("temp folder removal", () => {
  const newFolder = (): string => nodeFs.mkdtempSync(nodePath.join(nodeOs.tmpdir(), "mosaic-v2-held-"));

  it("removes a folder that is released shortly after removal starts", async () => {
    const dir = newFolder();
    const child = await holdFolder(dir, 700);
    try {
      removeTempDir(dir);

      expect(nodeFs.existsSync(dir)).toBe(false);
    } finally {
      await end(child);
      removeTempDir(dir);
    }
  }, 30000);

  it("gives up with the error when the folder stays locked", async () => {
    const dir = newFolder();
    const child = await holdFolder(dir, 60000);
    try {
      expect(() => removeTempDir(dir, 500)).toThrow(/EBUSY|EPERM/);
    } finally {
      await end(child);
      removeTempDir(dir);
    }
  }, 30000);
});
