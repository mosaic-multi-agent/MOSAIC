"""Full flows with every hook firing in its own process, released together."""

import json
import os
import pathlib
import subprocess
import sys
import unittest

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))

from correlation_support import RUN_ID
from parallel_support import FIRST, PLACEHOLDER, SECOND, ParallelCase, message_id

_ENTRY_POINT = str(pathlib.Path(__file__).resolve().parent.parent / "mosaic_logger.py")
_TIMEOUT_SECONDS = 90


class _ProcessCase(ParallelCase):

    def run_hooks(self, payloads):
        """One hook process per payload, all started before any is waited for."""
        env = {**os.environ, "CLAUDE_PROJECT_DIR": str(self.workspace),
               "MOSAIC_RUN_ID": RUN_ID}
        env.pop("MOSAIC_ROLE", None)
        procs = []
        for payload in payloads:
            proc = subprocess.Popen(
                [sys.executable, _ENTRY_POINT], stdin=subprocess.PIPE,
                stdout=subprocess.PIPE, stderr=subprocess.PIPE, env=env)
            self.addCleanup(self._end, proc)
            procs.append(proc)
        for proc, payload in zip(procs, payloads):
            proc.stdin.write(json.dumps(payload).encode())
            proc.stdin.close()
            proc.stdin = None
        for proc in procs:
            _, err = proc.communicate(timeout=_TIMEOUT_SECONDS)
            self.assertEqual(0, proc.returncode, err)

    @staticmethod
    def _end(proc):
        if proc.poll() is None:
            proc.kill()
            proc.communicate()

    def all_events_of(self, *agent_ids):
        payloads = []
        for agent_id in agent_ids:
            payloads += [self.pre_tool_of(agent_id, 1), self.post_tool_of(agent_id, 1),
                         self.pre_tool_of(agent_id, 2), self.handback_of(agent_id)]
        return payloads

    def assert_complete(self, agent_id, instance, other):
        self.assert_settled(agent_id, instance, others=[other])
        self.assert_own_events(agent_id, instance)

    def assert_own_events(self, agent_id, instance):
        """Everything the agent did is in its folder, exactly once."""
        self.assertEqual(sorted([f"{agent_id}-tool-1", f"{agent_id}-tool-2"]),
                         sorted(self.tool_call_ids(instance)))
        self.assertEqual(1, self.names(instance).count("invocation_end"))
        self.assertEqual([message_id(agent_id)], self.usage_ids(instance))


class TestParallelHookProcesses(_ProcessCase):

    def test_reversed_copies_with_events_arriving_together(self):
        self.queue_dispatch(FIRST, "tu-1")
        self.queue_dispatch(SECOND, "tu-2")
        self.run_hooks([self.start_of("agt-b"), self.start_of("agt-a")])
        # Checked before any link exists: whichever start ran first must not have
        # taken a dispatch, so the outcome does not depend on process order.
        for agent_id in ("agt-a", "agt-b"):
            self.assertRegex(self.mapped_instance(agent_id), PLACEHOLDER)
        self.assertEqual([FIRST, SECOND], self.queued_ids())
        for agent_id, call_id in (("agt-a", "tu-1"), ("agt-b", "tu-2")):
            self.write_transcript(agent_id)
            self.link(agent_id, call_id)

        self.run_hooks(self.all_events_of("agt-a", "agt-b"))
        self.run_hooks([self.stop_of("agt-b"), self.stop_of("agt-a")])

        self.assertEqual([FIRST, SECOND], self.folders())
        self.assert_complete("agt-a", FIRST, "agt-b")
        self.assert_complete("agt-b", SECOND, "agt-a")

    def test_wrong_holder_and_owner_checked_together(self):
        self.queue_dispatch(SECOND, "tu-2")
        self.run_hooks([self.start_of("agt-a")])
        self.run_hooks([self.start_of("agt-b")])
        for agent_id, call_id in (("agt-a", "tu-own"), ("agt-b", "tu-2")):
            self.write_transcript(agent_id)
            self.link(agent_id, call_id)

        self.run_hooks(self.all_events_of("agt-a", "agt-b"))
        self.run_hooks([self.stop_of("agt-a"), self.stop_of("agt-b")])

        instance = self.mapped_instance("agt-a")
        self.assertEqual(sorted([instance, SECOND]), self.folders())
        self.assert_placeholder("agt-a", others=["agt-b"])
        self.assert_own_events("agt-a", instance)
        self.assert_complete("agt-b", SECOND, "agt-a")


if __name__ == "__main__":
    unittest.main()
