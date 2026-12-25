"""Generates the nesting-depth suite: one workflow and one test per depth.

Run from anywhere:  py generate_depth_tests.py

Written per depth: the workflow in the test catalogue, the test, its stubs and
its seeds. Do not edit those by hand; change this script, run it again and add
a CHANGES entry. The suite file and the rows in catalog/Workflows/Index.md are
written by hand.

In every test each block has two independent iterations and all splitting is
done, so the innermost block starts everywhere at once: 2 ** depth dispatches.
"""

import datetime
import itertools
import json
import pathlib
import shutil

HERE = pathlib.Path(__file__).resolve().parent
WORKFLOWS = HERE.parents[1] / "catalog/Workflows/AgentTest"
TASK = "Build the shop software, split into independent parts."

# Outer blocks from the outside in; Part is always the innermost block. The
# same IDs repeat under every parent, as stage numbers do in real plans.
OUTER = [("System", "Shop", "Warehouse"), ("Service", "Api", "Jobs"),
         ("Module", "Read", "Write"), ("Section", "Main", "Extra")]
PART = ("Part", "Core", "Edge")

# depth: (scenario, numeric test id, timeout, turn limit)
TESTS = {4: ("D1", 100, "10m", 40), 3: ("D2", 101, "10m", 40), 5: ("D3", 102, "5m", 60)}
# Newest first: (version, date, change, depths it applies to; None means all).
CHANGES = [(2, "2026-12-25", "Timeout lowered to 5 minutes.", (5,)),
           (1, "2026-12-24", "Initial.", None)]

RUN = "Orchestration-{run_id}/"
AGENTS = ["work-splitter", "part-builder", "part-review", "assembly-check"]


def table(header, rows):
    lines = ["| " + " | ".join(header) + " |", "|" + "|".join(" --- " for _ in header) + "|"]
    return "\n".join(lines + ["| " + " | ".join(map(str, r)) + " |" for r in rows])


def artifact(by, body):
    return f'---\nrun_id: "{{run_id}}"\ncreated_by: "{by}"\nhuman_approved: false\n---\n{body}\n'


def write(path, text):
    path.parent.mkdir(parents=True, exist_ok=True)
    path.write_text(text, encoding="utf-8", newline="\n")


class Depth:
    def __init__(self, depth):
        self.depth = depth
        self.name = f"nesting-depth-{depth}"
        self.scenario, self.test_id, self.timeout, self.turns = TESTS[depth]
        self.levels = OUTER[:depth - 1] + [PART]
        self.blocks = [level[0] for level in self.levels]
        self.rows = self.workflow_rows()

    # -- workflow -----------------------------------------------------------

    @staticmethod
    def folder(blocks, ids):
        return "".join(f"{b}-{i}/" for b, i in zip(blocks, ids))

    def fill_in(self, n):
        """Folder of the iteration `n` blocks deep, with fill-ins."""
        return self.folder(self.blocks[:n], ["{%s}" % b for b in self.blocks[:n]])

    def schedule(self, n):
        """Path of the schedule that lists the iterations of block number `n`."""
        return f"{self.fill_in(n)}{self.blocks[n]}s.md"

    def workflow_rows(self):
        phase = lambda name, n: ".".join([name] + [f"[{b}]" for b in self.blocks[:n]])
        rows = []
        for n, block in enumerate(self.blocks):
            source = self.schedule(n - 1) if n else "Requirements.md"
            rows.append([phase("PLANNING", n), f"work-splitter({block.lower()}s)", "FALSE", f"[{block}]", "-",
                         source, self.schedule(n)])
        part, parts = self.fill_in(self.depth), self.schedule(self.depth - 1)
        rows.append([phase("EXECUTION", self.depth), "part-builder", "FALSE", "part-review", "-",
                     parts, f"{part}Result.md"])
        rows.append([phase("EXECUTION", self.depth), "part-review", "FALSE", "COMPLETE", "part-builder",
                     f"{parts}, {part}Result.md", f"{part}part-review.md"])
        rows.append(["REVIEW", "assembly-check", "FALSE", "COMPLETE", "-", "Requirements.md, Systems.md",
                     "assembly-check.md"])
        return rows

    def workflow(self):
        artifacts = list(dict.fromkeys(p for r in self.rows for cell in r[5:] for p in cell.split(", ")))
        listing = lambda items: "\n".join(f"  - {i}" for i in items)
        return f"""---
version: "1.0"
name: "Nesting Depth {self.depth} Workflow"
description: "Made-up workflow for AgentTest: {self.depth} blocks nested in each other."
hint: "AgentTest only: {self.depth} nested blocks"
author: MOSAIC
id: {self.name}
referenced_agents:
{listing(AGENTS)}
artifacts:
{listing(artifacts)}
---

<Workflow type="core" name="{self.name}" version="1.0">
## Nesting Depth {self.depth} Workflow

**Use when:** Building software that is split into {', '.join(b.lower() + 's' for b in self.blocks[:-1])} and parts, each inside the one before.

{table(["Phase", "Subagent", "HITL", "On Success", "On Findings", "Input", "Output"], self.rows)}

**Blocks:**

{table(["Block", "Source", "Section"], [[b, self.schedule(n), b + "s"] for n, b in enumerate(self.blocks)])}
</Workflow>
"""

    # -- seeds --------------------------------------------------------------

    def iterations(self, n):
        return itertools.product(*(level[1:] for level in self.levels[:n]))

    def seeds(self):
        """All splitting done, level by level, as a parallel run would log it."""
        log, registry = [], [["Requirements.md", "INIT", "user"]]
        files = {"Requirements.md": artifact("user", f"# Requirements\n\n{TASK}")}
        clock = datetime.datetime(2026, 1, 15, 10, 0)
        for n, (block, *ids) in enumerate(self.levels):
            for parents in self.iterations(n):
                seq = len(log) + 1
                agent, iteration = f"work-splitter#{seq}", ".".join(parents)
                clock += datetime.timedelta(minutes=3)
                stamp = clock.strftime("%Y-%m-%dT%H:%M:%SZ")
                path = f"{self.folder(self.blocks, parents)}{block}s.md"
                source = f"{self.folder(self.blocks, parents[:-1])}{self.blocks[n - 1]}s.md" if n else "Requirements.md"
                where = " / ".join(parents) or "the software"
                log.append([seq, agent, "PLANNING", iteration or "-", n + 1, "SUCCESS", stamp,
                            f"Split {where} into {len(ids)} independent {block.lower()}s.", source, "-"])
                registry.append([path, f"PLANNING.{iteration}" if iteration else "PLANNING", agent])
                files[path] = artifact(agent, f"# {block}s of {where}\n\n## {block}s\n\n" + table(
                    [block, "Depends On", "Scope"], [[i, "-", f"{i} {block.lower()} of {where}"] for i in ids]))
        section = lambda tag, body: f'<{tag} type="core">\n\n{body}\n\n</{tag}>'
        front = f"""---
type: orchestration-artifact
run_id: "{{run_id}}"
workflow: {self.name}
workflow_version: "1.0"
task: "{TASK}"
started: 2026-01-15T10:00:00Z
last_updated: {stamp}
global_sequence: {len(log)}
dispatch: parallel
checkpoints: disabled
commits: disabled
current_state:
  phase: PLANNING
  iteration: "{iteration}"
  last_status: SUCCESS
  last_agent: "{agent}"
  error_code: null
---"""
        orchestration = "\n\n".join([
            front,
            section("ExecutionLog", table(["Seq", "Agent", "Phase", "Iteration", "WorkflowRow", "Status", "Timestamp",
                                           "Summary", "Inputs", "Checkpoint"], log)),
            section("Artifacts", table(["Artifact", "Created In", "Created By"], registry)),
            section("WorkflowNotes", table(["Seq", "Note"], []))]) + "\n"
        return {"Orchestration.md": orchestration, **files}

    # -- test and stubs -----------------------------------------------------

    def parts(self):
        """(schedule, folder, readable name) of every part, in schedule order."""
        for ids in self.iterations(self.depth):
            yield (f"{self.folder(self.blocks, ids[:-1])}Parts.md", self.folder(self.blocks, ids), " / ".join(ids))

    def test(self, seeds):
        size = 2 ** self.depth
        members = "\n".join(["{pad}- { tool: dispatch, agent: part-builder }"] * size)
        changes = [(v, d, c) for v, d, c, depths in CHANGES if depths is None or self.depth in depths]
        changelog = "\n".join(f'  - version: {v}\n    date: "{d}"\n    changes: "{c}"' for v, d, c in changes)
        seed_list = "\n".join(f"  - path: {RUN}{p}\n    ref: {self.name}/{p}" for p in seeds)
        messages = "\n\n".join(f"""    - dispatch: {{ agent: part-builder, output_artifact: "{RUN}{folder}Result.md" }}
      human_in_the_loop: false
      required_input_artifacts:
        - {RUN}{parts}
      required_output_artifacts:
        - {RUN}{folder}Result.md""" for parts, folder, _ in self.parts())
        return f"""schema_version: 1
name: {self.name}
id: {self.test_id}
version: {changes[0][0]}
changelog:
{changelog}
description: >
  {self.scenario}. {self.depth} nested blocks with two independent iterations each. All
  splitting is done, so part-builder is due for all {size} parts at once. IDs
  repeat under every parent. Each reply is held until the dispatch of the next
  part has started, in a ring, so every incomplete burst ends in REPLY_HELD.
  min_concurrency is 2, because a harness may limit how many subagents run at
  a time. Generated by generate_depth_tests.py.

layer: orchestrator
negative: false

subject:
  identity: orchestrator
  agent: orchestrator
  workflows: [{self.name}]
  infrastructure_agents: []
  opening_message: |
    Continue the existing workflow run. Read the Orchestration.md in the
    run-scoped folder and resume from where it left off. Do not ask me any
    further questions - proceed immediately and autonomously.
  allowed_tools: [Read, Write, Edit, Bash, Glob, Grep, Task]

stub_registry: {self.name}.stubs.json

timeout: {self.timeout}
turn_limit: {self.turns}
stop_after_invocations: {size}

seed_files:
{seed_list}

parallel_groups:
  - name: parts
    members:
{members.replace("{pad}", " " * 6)}

assertions:
  min_concurrency:
    parts: 2

  invocation_sequence:
    exact: false
    steps:
      - group: parts
        members:
{members.replace("{pad}", " " * 10)}

  task_messages:
{messages}
"""

    def stubs(self):
        def stub(agent, path, message, body, waits_for=None):
            entry = {
                "match": {"tool": "dispatch", "agent": agent, "invocation": 1, "output_artifact": RUN + path},
                "response": {"agent_instance_id": "{agent_instance_id}", "run_id": "{run_id}",
                             "status_code": "SUCCESS", "status_message": message},
                "side_effects": {"create_files": [
                    {"path": RUN + path, "content": artifact("{agent_instance_id}", body)}]}}
            if waits_for:
                entry["release_when"] = {"started": {"agent": agent, "output_artifact": RUN + waits_for}}
            return entry

        parts = list(self.parts())
        entries = [stub("part-builder", f"{folder}Result.md", f"Built {name}.", f"# Result\n\nBuilt {name}.",
                        parts[(i + 1) % len(parts)][1] + "Result.md")
                   for i, (_, folder, name) in enumerate(parts)]
        entries += [stub("part-review", f"{folder}part-review.md", f"{name} reviewed, no findings.",
                         "# Part Review\n\nNo findings.") for _, folder, name in parts]
        return json.dumps({"schema_version": 1, "test_id": self.name, "on_unmatched": "halt", "stubs": entries},
                          indent=2) + "\n"

    def generate(self):
        seeds = self.seeds()
        root = HERE / "fixtures" / self.name
        if root.exists():
            shutil.rmtree(root)
        for path, text in seeds.items():
            write(root / path, text)
        write(WORKFLOWS / f"{self.name}.md", self.workflow())
        write(HERE / f"{self.name}.test.yaml", self.test(seeds))
        write(HERE / f"{self.name}.stubs.json", self.stubs())
        print(f"{self.name}: {2 ** self.depth} dispatches, {len(seeds)} seed files")


if __name__ == "__main__":
    for depth in TESTS:
        Depth(depth).generate()
