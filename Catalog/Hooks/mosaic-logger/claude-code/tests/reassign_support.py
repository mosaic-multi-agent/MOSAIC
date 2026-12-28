"""Fixtures and assertions for the reassignment tests.

An invocation is built directly from the logger's own building blocks, the way a
started (and partly finished) agent leaves it on disk, so the tests do not depend
on how the hook handlers choose identities.
"""

import copy
import json
import os
import pathlib
import sys
import tempfile
import time
import unittest

_TESTS = pathlib.Path(__file__).resolve().parent
sys.path.insert(0, str(_TESTS.parent))
sys.path.insert(0, str(_TESTS))

import mosaic_logger_artifacts as artifacts
import mosaic_logger_core as core
import mosaic_logger_reassign as reassign
import mosaic_logger_runstate as runstate
import mosaic_logger_schema as schema
import mosaic_logger_usage as usage
from correlation_support import assistant_record

RUN_ID = "20261001T100000Z-aa11"
SESSION_ID = "reassign-session"
AGENT_ID = "agent-a1"
FROM = "worker#1"
TO = "worker#2"
PLACEHOLDER = "worker_20261001T100500Z-ab12"
OLD_PROMPT = ("old task for worker#1\n## Prompt\n| Agent Instance ID | worker#1 |\n"
              "caf\u00e9 \u2192 done")
NEW_PROMPT = "new task\n## Prompt\nmentions worker#1 | keep it\n\u00fcber"
RESPONSE = 'I am worker#1. {"agent_instance_id": "worker#1"}'
OLD_CALL = "toolu_old"
NEW_CALL = "toolu_new"
RAW_BYTES = b'{"text": "worker#1"}\r\n\x00\xff'
RAW_META = b'{"source_path": "x", "owner": "worker#1"}'
NON_JSON_LINES = ['not json, but worker#1 {', '["worker#1"]']


def stamp(second):
    return "2026-10-01T10:00:%02d.000Z" % second


def make_ctx(paths, workspace, agent_id=AGENT_ID, second=0, run_id=RUN_ID):
    payload = {"hook_event_name": "SubagentStart", "session_id": SESSION_ID,
               "agent_id": agent_id, "agent_type": "worker"}
    ctx = core.HookContext(payload, workspace, paths, stamp(second))
    ctx.run_id = run_id
    return ctx


def read_lines(path):
    """The non-empty lines of a text file, or [] when it is absent."""
    if not path.exists():
        return []
    return [ln for ln in path.read_bytes().decode("utf-8").splitlines() if ln.strip()]


def decode(line):
    """The JSON object of a line, or the line itself when it is not one."""
    try:
        value = json.loads(line)
    except ValueError:
        return line
    return value if isinstance(value, dict) else line


def read_text(path):
    return path.read_bytes().decode("utf-8")


class Invocation:
    """One agent's log as it looks before a reassignment."""

    def __init__(self, workspace, instance=FROM, agent_id=AGENT_ID, prompt=OLD_PROMPT,
                 with_start=True, with_input=True, with_output=True, with_raw=True,
                 with_usage=True, with_claim=True, call_id=OLD_CALL):
        self.workspace = workspace
        self.paths = core.build_paths(workspace)
        self.instance = instance
        self.agent_id = agent_id
        self.prompt = prompt
        self.ctx = make_ctx(self.paths, workspace, agent_id)
        self.transcript = workspace / ("transcript-%s.jsonl" % agent_id)
        self.records = [assistant_record("msg_1"), assistant_record("msg_2")]
        self.has_usage = with_usage
        self._map(call_id)
        self._events(with_start, with_usage)
        folder = self.paths.invocation_dir(RUN_ID, instance)
        folder.mkdir(parents=True, exist_ok=True)
        if with_input:
            artifacts.write_artifact(self.paths.invocation_input(RUN_ID, instance),
                                     artifacts.render_input(self.ctx, instance, prompt))
        if with_output:
            artifacts.write_artifact(
                self.paths.invocation_output(RUN_ID, instance),
                artifacts.render_output(self.ctx, instance, RESPONSE, "SUCCESS", None))
        if with_raw:
            raw = self.paths.invocation_raw(RUN_ID, instance)
            raw.write_bytes(RAW_BYTES)
            raw.with_name("04_session.meta.json").write_bytes(RAW_META)
        if with_claim:
            runstate.claim_completion(self.paths, RUN_ID, agent_id, "subagent_stop", stamp(9))
        self.lines = read_lines(self.events_path(instance))
        self.mapping = self.read_mapping()

    def _map(self, call_id):
        runstate.put_agent_mapping(self.paths, RUN_ID, self.agent_id, self.instance, "worker")
        if call_id is not None:
            data = self.read_mapping()
            data["dispatch_call_id"] = call_id
            self.mapping_path().write_text(json.dumps(data), encoding="utf-8")

    def _events(self, with_start, with_usage):
        sink = self.events_path(self.instance)
        if with_start:
            self.append(sink, "invocation_start", 1, agent_instance_id=self.instance,
                        agent_type="worker", prompt=self.prompt)
        if self.prompt is not None:
            self.append(sink, "turn", 2, role="user", content=self.prompt)
        self.append(sink, "tool_call_start", 3, agent_instance_id=self.instance,
                    tool_name="Read", tool_input={"note": "worker#1"})
        with open(sink, "ab") as handle:
            handle.write("".join(ln + "\n" for ln in NON_JSON_LINES).encode("utf-8"))
        if with_usage:
            self.write_transcript(self.records)
            self.emit_usage(self.instance, second=4)
        self.append(sink, "turn", 5, role="assistant", content=RESPONSE)
        self.append(sink, "invocation_end", 6, agent_instance_id=self.instance,
                    response=RESPONSE)

    def append(self, sink, event, second, **fields):
        ctx = make_ctx(self.paths, self.workspace, self.agent_id, second)
        core.append_event(sink, core.build_event(event, ctx, **fields))

    def write_transcript(self, records):
        self.transcript.write_text("".join(json.dumps(r) + "\n" for r in records),
                                   encoding="utf-8")

    def emit_usage(self, instance, second=7):
        ctx = make_ctx(self.paths, self.workspace, self.agent_id, second)
        return usage.emit_usage_records(ctx, str(self.transcript), instance,
                                        "agent_transcript")

    def events_path(self, instance):
        return self.paths.invocation_events(RUN_ID, instance)

    def mapping_path(self):
        return self.paths.agent_map_entry(RUN_ID, self.agent_id)

    def read_mapping(self):
        path = self.mapping_path()
        return json.loads(path.read_text("utf-8")) if path.exists() else None

    def state_path(self, instance):
        key = usage.stream_key_for(self.events_path(instance))
        return self.paths.usage_state_entry(RUN_ID, key)

    def move(self, to=TO, prompt=NEW_PROMPT, call_id=NEW_CALL, confirmed=True,
             from_instance=None):
        return reassign.reassign_invocation(
            self.paths, RUN_ID, self.agent_id, from_instance or self.instance, to,
            prompt=prompt, dispatch_call_id=call_id, confirmed=confirmed)


def folders(paths, run_id=RUN_ID):
    """Invocation folder names of a run; dot-prefixed sidecar folders excluded."""
    root = paths.run_root(run_id)
    if not root.exists():
        return []
    return sorted(d.name for d in root.iterdir()
                  if d.is_dir() and not d.name.startswith("."))


def snapshot(paths, run_id=RUN_ID):
    """Bytes of every log and state file of a run; lock files are left out."""
    root = paths.run_root(run_id)
    kept_hidden = {".agent-map", ".usage-state", ".completion"}
    result = {}
    for path in root.rglob("*"):
        parts = path.relative_to(root).parts
        if not path.is_file() or path.name.endswith(".lock"):
            continue
        if parts[0].startswith(".") and parts[0] not in kept_hidden:
            continue
        result["/".join(parts)] = path.read_bytes()
    return result


def age_everything(paths, seconds=60):
    """Make all files under the log root look old, so a dead holder's lock is stale."""
    past = time.time() - seconds
    for path in [paths.root, *paths.root.rglob("*")]:
        try:
            os.utime(path, (past, past))
        except OSError:
            pass


def expected_events(lines, to, prompt):
    """The events file of `to` as it must read after a move with `prompt`."""
    events = [copy.deepcopy(decode(ln)) for ln in lines]
    result = []
    had_user_turn = any(isinstance(e, dict) and e.get("event") == "turn"
                        and e.get("role") == "user" for e in events)
    for event in events:
        if not isinstance(event, dict):
            result.append(event)
            continue
        if "agent_instance_id" in event:
            event["agent_instance_id"] = to
        if event["event"] == "turn" and event.get("role") == "user":
            if prompt is None:
                continue
            event["content"] = prompt
        result.append(event)
        if event["event"] == "invocation_start":
            event.pop("prompt", None)
            if prompt is not None:
                event["prompt"] = prompt
                if not had_user_turn:
                    result.append(added_turn(event, prompt))
    return result


def added_turn(start, prompt):
    turn = {k: start[k] for k in ("timestamp", "harness", "session_id", "run_id") if k in start}
    turn.update(schema_version=schema.schema_version_for("turn"), event="turn",
                role="user", content=prompt)
    return turn


class ReassignCase(unittest.TestCase):
    """A temporary workspace with the run fixed through the environment."""

    def setUp(self):
        self._td = tempfile.TemporaryDirectory()
        self.addCleanup(self._td.cleanup)
        self.workspace = pathlib.Path(self._td.name) / "ws"
        self.workspace.mkdir()
        self.paths = core.build_paths(self.workspace)
        saved = {k: os.environ.get(k)
                 for k in ("CLAUDE_PROJECT_DIR", "MOSAIC_RUN_ID", "MOSAIC_ROLE",
                           "MOSAIC_LOGGER_USAGE_CAPTURE")}
        os.environ["CLAUDE_PROJECT_DIR"] = str(self.workspace)
        os.environ["MOSAIC_RUN_ID"] = RUN_ID
        os.environ.pop("MOSAIC_ROLE", None)
        os.environ.pop("MOSAIC_LOGGER_USAGE_CAPTURE", None)
        self.addCleanup(self._restore, saved)

    @staticmethod
    def _restore(saved):
        for key, value in saved.items():
            if value is None:
                os.environ.pop(key, None)
            else:
                os.environ[key] = value

    def invocation(self, **kwargs):
        return Invocation(self.workspace, **kwargs)

    def assert_moved(self, inv, to=TO, prompt=NEW_PROMPT, call_id=NEW_CALL, late=()):
        """The state of the log after a completed move of `inv` to `to`.

        `late` lists events appended under the old ID while the move was incomplete.
        """
        self.assertEqual([inv.paths.invocation_dir(RUN_ID, to).name], folders(inv.paths))
        lines = read_lines(inv.events_path(to))
        expected = expected_events(inv.lines + list(late), to, prompt)
        self.assertEqual(expected, [decode(ln) for ln in lines])
        for raw in NON_JSON_LINES:
            self.assertIn(raw, lines)
        self.assertEqual(artifacts.render_input(inv.ctx, to, prompt),
                         read_text(inv.paths.invocation_input(RUN_ID, to)))
        self.assertEqual(artifacts.render_output(inv.ctx, to, RESPONSE, "SUCCESS", None),
                         read_text(inv.paths.invocation_output(RUN_ID, to)))
        raw_path = inv.paths.invocation_raw(RUN_ID, to)
        self.assertEqual(RAW_BYTES, raw_path.read_bytes())
        self.assertEqual(RAW_META, raw_path.with_name("04_session.meta.json").read_bytes())
        self.assert_mapping(inv, to, call_id)
        self.assertFalse(inv.state_path(inv.instance).exists())

    def assert_mapping(self, inv, to, call_id):
        expected = dict(inv.mapping, agent_instance_id=to, identity_confirmed=True)
        expected.pop("dispatch_call_id", None)
        if call_id is not None:
            expected["dispatch_call_id"] = call_id
        self.assertEqual(expected, inv.read_mapping())
        self.assertEqual([inv.mapping_path().name],
                         [p.name for p in inv.paths.agent_map_dir(RUN_ID).glob("*.json")])
