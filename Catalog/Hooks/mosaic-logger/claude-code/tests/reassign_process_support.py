"""Parallel processes that write, move or hold guards during a reassignment."""

import pathlib
import subprocess
import sys
import time

ADAPTER_DIR = pathlib.Path(__file__).resolve().parent.parent
WAIT_SECONDS = 90

_ACTOR = r'''
import json, os, pathlib, sys, time
adapter, workspace, run_id, control, name, mode = sys.argv[1:7]
args = sys.argv[7:]
sys.path.insert(0, adapter)
import mosaic_logger_core as core
import mosaic_logger_reassign as reassign
import mosaic_logger_runstate as runstate
paths = core.build_paths(pathlib.Path(workspace))
control = pathlib.Path(control)

def wait_for(flag):
    deadline = time.time() + 60
    while not (control / flag).exists() and time.time() < deadline:
        time.sleep(0.002)

def write(agent_id, marker, pause=0.0):
    iid = runstate.get_agent_mapping(paths, run_id, agent_id)["agent_instance_id"]
    time.sleep(pause)
    core.append_event(paths.invocation_events(run_id, iid),
                      {"event": "marker", "marker": marker, "agent_instance_id": iid})

(control / ("ready-" + name)).write_text("1")
wait_for("go")
result = None
if mode == "write":
    agent_id, count = args[0], int(args[1])
    result = True
    for index in range(count):
        with reassign.holding_invocation(paths, run_id, agent_id) as held:
            result = result and held is True
            # The pause widens the gap between resolving the ID and appending.
            write(agent_id, "%s-%d" % (name, index), pause=0.003)
        time.sleep(0.01)
elif mode == "move":
    agent_id, source, targets = args[0], args[1], args[2:]
    result = []
    for target in targets:
        time.sleep(0.08)
        result.append(reassign.reassign_invocation(paths, run_id, agent_id, source, target))
        source = target
elif mode == "hold":
    agent_id = args[0]
    if agent_id:
        guard = reassign.holding_invocation(paths, run_id, agent_id)
    else:
        guard = reassign.holding_assignments(paths, run_id)
    with guard as held:
        (control / ("held-" + name)).write_text(str(held))
        wait_for("release-" + name)
        if agent_id and runstate.get_agent_mapping(paths, run_id, agent_id):
            write(agent_id, name)
        if len(args) > 1:
            # Give another agent an ID while still holding the guard.
            runstate.put_agent_mapping(paths, run_id, args[1], args[2], "worker")
    result = held
elif mode == "die":
    first = reassign.holding_invocation(paths, run_id, args[0])
    second = reassign.holding_assignments(paths, run_id)
    result = [first.__enter__(), second.__enter__()]
    print(json.dumps(result), flush=True)
    os._exit(0)
print(json.dumps(result))
'''


class Actors:
    """Start actor processes on one workspace and control them through flag files."""

    def __init__(self, case, workspace, run_id):
        self.workspace = pathlib.Path(workspace)
        self.run_id = run_id
        self.control = self.workspace / ".actors"
        self.control.mkdir(parents=True, exist_ok=True)
        self.procs = {}
        case.addCleanup(self._kill_all)

    def start(self, name, mode, *args):
        self.procs[name] = subprocess.Popen(
            [sys.executable, "-c", _ACTOR, str(ADAPTER_DIR), str(self.workspace),
             self.run_id, str(self.control), name, mode, *[str(a) for a in args]],
            stdout=subprocess.PIPE, stderr=subprocess.PIPE)
        self._await("ready-" + name, name)

    def go(self):
        self.signal("go")

    def signal(self, flag):
        (self.control / flag).write_text("1")

    def await_held(self, name):
        self._await("held-" + name, name)

    def _await(self, flag, name):
        deadline = time.time() + WAIT_SECONDS
        proc = self.procs[name]
        while not (self.control / flag).exists():
            if proc.poll() is not None or time.time() > deadline:
                if (self.control / flag).exists():
                    return
                raise AssertionError(f"actor {name} never reached {flag}: {self._errors(proc)}")
            time.sleep(0.01)

    @staticmethod
    def _errors(proc):
        if proc.poll() is None:
            return "still running"
        return proc.stderr.read().decode(errors="replace")[-600:]

    def result(self, name):
        """Wait for the actor to end and return its decoded output."""
        import json
        proc = self.procs[name]
        out, err = proc.communicate(timeout=WAIT_SECONDS)
        if proc.returncode != 0:
            raise AssertionError(f"actor {name} failed: {err.decode(errors='replace')[-600:]}")
        return json.loads(out.decode().strip().splitlines()[-1])

    def _kill_all(self):
        for proc in self.procs.values():
            if proc.poll() is None:
                proc.kill()
            proc.communicate()
