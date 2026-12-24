/**
 * temp_dirs.ts - removal of the temp folders the test helpers create.
 *
 * Windows releases a dead process's working directory and file handles a moment
 * after the process ends, so removal is retried for a bounded time. The retry is
 * done here because `rmSync`'s own maxRetries does not cover this case.
 */

import * as nodeFs from "node:fs";

const RETRIED_CODES = ["EBUSY", "EPERM", "ENOTEMPTY"];
const RETRY_DELAY_MS = 50;

function waitSync(ms: number): void {
  Atomics.wait(new Int32Array(new SharedArrayBuffer(4)), 0, 0, ms);
}

/** Remove dir and its content. Throws the removal error if it still fails after timeoutMs. */
export function removeTempDir(dir: string, timeoutMs = 5000): void {
  const deadline = Date.now() + timeoutMs;
  for (;;) {
    try {
      nodeFs.rmSync(dir, { recursive: true, force: true });
      return;
    } catch (err) {
      const code = (err as NodeJS.ErrnoException).code ?? "";
      if (!RETRIED_CODES.includes(code) || Date.now() >= deadline) throw err;
      waitSync(RETRY_DELAY_MS);
    }
  }
}
