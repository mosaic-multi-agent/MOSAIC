// Preload for the plugin driver: makes every attempt to write or replace the
// marker fail with EPERM, as Windows does while the file is open for reading.
// Set by environment variables:
//   MARKER_CONFLICT_PATH  the marker
//   MARKER_CONFLICT_MS    how long after the first attempt attempts fail, -1 for ever
//   MARKER_CONFLICT_LOG   receives the time of each attempt, one per line
// Writes of other files, such as a temporary file beside the marker, succeed.
import fs from "node:fs";
import { syncBuiltinESMExports } from "node:module";
import { resolve } from "node:path";

const marker = resolve(process.env.MARKER_CONFLICT_PATH);
const failMs = Number(process.env.MARKER_CONFLICT_MS);
const logPath = process.env.MARKER_CONFLICT_LOG;
const append = fs.appendFileSync;
let first = 0;

// conflict returns the error of this attempt on target, or null.
function conflict(target) {
  if (typeof target !== "string" || resolve(target) !== marker) return null;
  const now = Date.now();
  first ||= now;
  append(logPath, now + "\n");
  if (failMs >= 0 && now - first >= failMs) return null;
  const error = new Error("EPERM: operation not permitted, " + marker);
  error.code = "EPERM";
  return error;
}

const writing = (flags) => typeof flags === "string" && /[wa+]/.test(flags);

// patch wraps object[name]; targetOf picks the file the call writes.
function patch(object, name, targetOf, fail) {
  const original = object[name];
  object[name] = function (...args) {
    const error = conflict(targetOf(args));
    if (error) return fail(error, args);
    return original.apply(this, args);
  };
}

const destination = (args) => args[1];
const written = (args) => args[0];
const opened = (args) => (writing(args[1]) ? args[0] : undefined);
const throwIt = (error) => {
  throw error;
};
const rejectIt = (error) => Promise.reject(error);
const callBack = (error, args) => process.nextTick(args[args.length - 1], error);

for (const [suffix, object, fail] of [
  ["Sync", fs, throwIt],
  ["", fs.promises, rejectIt],
  ["", fs, callBack],
]) {
  patch(object, "rename" + suffix, destination, fail);
  patch(object, "copyFile" + suffix, destination, fail);
  patch(object, "writeFile" + suffix, written, fail);
  patch(object, "open" + suffix, opened, fail);
}
syncBuiltinESMExports();
