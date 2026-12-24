// Fake interceptor executable. argv[2] is the scenario directory. It logs its
// arguments and stdin to <dir>/log.jsonl and then, for the phase it was
// started for:
//   - hangs when <dir>/hang-<phase> exists (answering validly after 90 s)
//   - on "release", prints <dir>/release-<id> when that file exists
//   - otherwise prints <dir>/reply-<phase> when that file exists
//   - exits with the code in <dir>/exit-<phase> (default 0)
// A release call with neither file is answered "wait".
import { readFileSync, appendFileSync, existsSync } from "node:fs";
import { join } from "node:path";

const args = process.argv.slice(2);
const dir = args[0];
const phase = args[args.indexOf("--phase") + 1];

let stdin = "";
for await (const chunk of process.stdin) stdin += chunk;
appendFileSync(join(dir, "log.jsonl"), JSON.stringify({ args, phase, stdin }) + "\n");

if (existsSync(join(dir, "hang-" + phase))) {
  // Stays alive far longer than the driver waits, and then answers validly, so
  // that only a kill by the caller counts as a failure. It still ends on its
  // own, so that no process is left behind for good if nobody kills it.
  const late = phase === "release" ? { decision: "deliver", reply: "late answer" } : { decision: "accept" };
  setTimeout(() => process.stdout.write(JSON.stringify(late)), 90000);
} else {
  let replyFile = join(dir, "reply-" + phase);
  if (phase === "release") {
    const own = join(dir, "release-" + JSON.parse(stdin).id);
    if (existsSync(own)) replyFile = own;
  }
  if (existsSync(replyFile)) process.stdout.write(readFileSync(replyFile, "utf8"));
  else if (phase === "release") process.stdout.write('{"decision":"wait"}');
  const exitFile = join(dir, "exit-" + phase);
  process.exitCode = existsSync(exitFile) ? Number(readFileSync(exitFile, "utf8")) : 0;
}
