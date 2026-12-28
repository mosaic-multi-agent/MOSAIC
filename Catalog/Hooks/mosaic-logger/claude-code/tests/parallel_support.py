"""Helpers for the tests of parallel copies of one agent.

Every piece of data an agent produces carries a marker naming that agent (tool
input, tool output, reply, transcript message id), so a folder can be checked
for data of another agent. Each dispatch prompt names its own instance id, so a
folder can be checked for the prompt of another dispatch.
"""

import json
import os
import pathlib
import sys

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))

from correlation_support import (
    RUN_ID, SESSION_ID, LinkCase, dispatch_prompt, fallback_pattern, pre_dispatch_payload,
    read_jsonl, start_payload, stop_payload, write_agent_transcript,
)
from pending_dispatch_support import entry, write_queue

TYPE = "test-writer-tdd"
FIRST = f"{TYPE}#12"
SECOND = f"{TYPE}#13"
THIRD = f"{TYPE}#14"
PLACEHOLDER = fallback_pattern(TYPE)
ALL_IDS = (FIRST, SECOND, THIRD)


def marker(agent_id):
    return f"mk-{agent_id}"


def message_id(agent_id, number=1):
    return f"msg-{agent_id}-{number}"


def reply(agent_id):
    return f"reply of {marker(agent_id)}"


class ParallelCase(LinkCase):
    """Drive several agents of one type through the hook entry point."""

    def queue_dispatch(self, instance, call_id):
        """Capture one dispatch (queue entry and record)."""
        self.capture(pre_dispatch_payload(instance, TYPE, call_id))

    def record_only(self, instance, call_id):
        """A captured dispatch that is no longer waiting: record, no queue entry."""
        self.assertTrue(self.record(
            call_id, instance, prompt=dispatch_prompt(instance), agent_type=TYPE))

    def queue_only(self, instance, call_id):
        """A waiting dispatch whose record was not written; call_id None: unknown call."""
        data = entry(instance, TYPE, run_id=RUN_ID, prompt=dispatch_prompt(instance))
        if call_id is not None:
            data["call_id"] = call_id
        write_queue(self.paths, [data], session=SESSION_ID)

    # -- transcripts -------------------------------------------------------

    def agent_transcript(self, agent_id):
        base = str(self.session_path)[:-len(".jsonl")]
        return pathlib.Path(base) / "subagents" / f"agent-{agent_id}.jsonl"

    def write_transcript(self, agent_id, count=1):
        records = [{"type": "user", "message": {"role": "user", "content": marker(agent_id)}}]
        records += [{"type": "assistant", "message": {
            "id": message_id(agent_id, n), "model": "claude-opus-4-5",
            "content": [{"type": "text", "text": marker(agent_id)}],
            "usage": {"input_tokens": 120, "output_tokens": 40}}}
            for n in range(1, count + 1)]
        write_agent_transcript(self.session_path, agent_id, records)

    # -- payloads ----------------------------------------------------------

    def _agent_payload(self, event, agent_id, **fields):
        payload = {"hook_event_name": event, "session_id": SESSION_ID,
                   "agent_id": agent_id, "agent_type": TYPE,
                   "transcript_path": str(self.session_path)}
        payload.update(fields)
        return payload

    def start_of(self, agent_id, prompt=None):
        payload = start_payload(agent_id, TYPE, prompt=prompt)
        payload["transcript_path"] = str(self.session_path)
        return payload

    def pre_tool_of(self, agent_id, number=1):
        return self._agent_payload(
            "PreToolUse", agent_id, tool_name="Read",
            tool_use_id=f"{agent_id}-tool-{number}",
            tool_input={"file_path": marker(agent_id)})

    def post_tool_of(self, agent_id, number=1):
        return self._agent_payload(
            "PostToolUse", agent_id, tool_name="Read",
            tool_use_id=f"{agent_id}-tool-{number}",
            tool_input={"file_path": marker(agent_id)}, tool_response=marker(agent_id))

    def failed_tool_of(self, agent_id, number=9):
        return self._agent_payload(
            "PostToolUseFailure", agent_id, tool_name="Read",
            tool_use_id=f"{agent_id}-tool-{number}",
            tool_input={"file_path": marker(agent_id)}, error=f"failed {marker(agent_id)}")

    def handback_of(self, agent_id):
        return self._agent_payload(
            "PostToolUse", agent_id, tool_name="SubagentHandback",
            tool_use_id=f"{agent_id}-handback",
            tool_input={"message": reply(agent_id)}, tool_response="ok")

    def compact_of(self, agent_id, phase):
        event = "PreCompact" if phase == "pre" else "PostCompact"
        return self._agent_payload(event, agent_id, trigger="auto")

    def stop_of(self, agent_id):
        return stop_payload(agent_id, TYPE, self.session_path,
                            agent_transcript=self.agent_transcript(agent_id),
                            message=reply(agent_id))

    # -- driving -----------------------------------------------------------

    def start(self, agent_id, prompt=None):
        self.replay(self.start_of(agent_id, prompt))

    def use_tool(self, agent_id, number=1):
        self.replay(self.pre_tool_of(agent_id, number), self.post_tool_of(agent_id, number))

    def stop(self, agent_id):
        if not self.agent_transcript(agent_id).exists():
            self.write_transcript(agent_id)
        self.replay(self.stop_of(agent_id))

    def start_ambiguous(self, *agent_ids):
        """Queue one dispatch per agent, then start them all."""
        for number, _ in enumerate(agent_ids):
            self.queue_dispatch(ALL_IDS[number], f"tu-{number + 1}")
        for agent_id in agent_ids:
            self.start(agent_id)

    # -- reading -----------------------------------------------------------

    def mapping(self, agent_id):
        return json.loads(self.mapping_path(agent_id).read_text("utf-8"))

    def folder_text(self, instance):
        folder = self.paths.invocation_dir(self.run_id(), instance)
        return "".join(p.read_text("utf-8", errors="replace")
                       for p in sorted(folder.iterdir()) if p.is_file())

    def run_id(self):
        return RUN_ID

    def input_text(self, instance):
        path = self.paths.invocation_input(self.run_id(), instance)
        return path.read_text("utf-8") if path.exists() else ""

    def tool_call_ids(self, instance):
        return [e["call_id"] for e in self.events(instance) if e["event"] == "tool_call_start"]

    def raw_records(self, instance):
        return read_jsonl(self.paths.invocation_raw(self.run_id(), instance))

    # -- assertions --------------------------------------------------------

    def assert_only_data_of(self, instance, agent_id, others):
        text = self.folder_text(instance)
        for other in others:
            self.assertNotIn(marker(other), text, f"{instance} holds data of {other}")
            self.assertNotIn(f"msg-{other}-", text, f"{instance} holds usage of {other}")

    def assert_prompt(self, instance, dispatched):
        """The folder shows the prompt of `dispatched` (None: no prompt at all)."""
        events = self.events(instance)
        starts = [e for e in events if e["event"] == "invocation_start"]
        turns = [e["content"] for e in events
                 if e["event"] == "turn" and e["role"] == "user"]
        self.assertEqual(1, len(starts), instance)
        expected = dispatch_prompt(dispatched) if dispatched else None
        self.assertEqual(expected, starts[0].get("prompt"), instance)
        self.assertEqual([expected] if expected else [], turns, instance)
        text = self.input_text(instance)
        for other in ALL_IDS:
            if other not in (instance, dispatched):
                self.assertNotIn(other, text)
        if expected:
            self.assertIn(expected, text)
        else:
            self.assertNotIn("## Prompt", text)

    def assert_settled(self, agent_id, instance, others=()):
        """The agent is completely under `instance` with that dispatch's prompt."""
        self.assertEqual(instance, self.mapped_instance(agent_id))
        for event in self.events(instance):
            if "agent_instance_id" in event:
                self.assertEqual(instance, event["agent_instance_id"])
        self.assert_prompt(instance, instance)
        self.assert_only_data_of(instance, agent_id, others)

    def assert_placeholder(self, agent_id, others=()):
        """The agent is under a placeholder without a prompt; returns its ID."""
        instance = self.mapped_instance(agent_id)
        self.assertRegex(instance, PLACEHOLDER)
        self.assert_prompt(instance, None)
        self.assert_only_data_of(instance, agent_id, others)
        return instance
