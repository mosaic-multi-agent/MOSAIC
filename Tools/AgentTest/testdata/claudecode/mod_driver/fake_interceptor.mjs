// Fake interceptor executable. argv[2] is the scenario directory. It logs its
// arguments and stdin to <dir>/log.jsonl and answers a release call according
// to <dir>/script-<tool_use_id>.json:
//
//   reply    text delivered once the dispatch is open
//   gate     answer "wait" until the file <dir>/open-<tool_use_id> exists
//   stdout   written verbatim instead of a generated answer
//   exit     exit code; stderr, and stdout if given, are written first
//   stderr   text written to stderr when exit is not 0
//   sleepMs  delay before anything is answered
//   waits    answer "wait" this many times first; the rest applies afterwards
//
// A "wait" answer is held back for the --wait-hold duration, as the real
// interceptor does.
import { readFileSync, appendFileSync, existsSync } from "node:fs";
import { join } from "node:path";

const args = process.argv.slice(2);
const dir = args[0];
const option = (name) => (args.indexOf(name) >= 0 ? args[args.indexOf(name) + 1] : "");

const sleep = (ms) => new Promise((resolve) => setTimeout(resolve, ms));

// Go duration text such as "500ms" or "0.5s".
function millis(duration) {
  const match = /^([0-9.]+)(ms|s)$/.exec(duration);
  if (!match) return 0;
  return Number(match[1]) * (match[2] === "s" ? 1000 : 1);
}

let stdin = "";
for await (const chunk of process.stdin) stdin += chunk;
appendFileSync(join(dir, "log.jsonl"), JSON.stringify({ args, phase: option("--phase"), stdin }) + "\n");

let token = "";
try {
  token = JSON.parse(stdin).tool_use_id;
} catch {
  // An unreadable payload has no script; the default answer applies.
}
const scriptFile = join(dir, "script-" + token + ".json");
const script = existsSync(scriptFile) ? JSON.parse(readFileSync(scriptFile, "utf8")) : {};

// The log already holds this call.
const callNumber = () =>
  readFileSync(join(dir, "log.jsonl"), "utf8")
    .split("\n")
    .filter((line) => line && JSON.parse(line).stdin === stdin).length;
const stillWaiting = script.waits > 0 && callNumber() <= script.waits;

if (script.sleepMs && !stillWaiting) await sleep(script.sleepMs);

if (stillWaiting) {
  await sleep(millis(option("--wait-hold")));
  process.stdout.write(JSON.stringify({ decision: "wait" }));
} else if (script.exit) {
  process.stderr.write(script.stderr || "");
  process.stdout.write(script.stdout || "");
  process.exitCode = script.exit;
} else if (script.stdout !== undefined) {
  process.stdout.write(script.stdout);
} else if (script.gate && !existsSync(join(dir, "open-" + token))) {
  await sleep(millis(option("--wait-hold")));
  process.stdout.write(JSON.stringify({ decision: "wait" }));
} else {
  process.stdout.write(JSON.stringify({ decision: "deliver", reply: script.reply ?? "" }));
}
