"""Full flows: copies of one agent start and finish in another order than captured."""

import json
import os
import sys
import unittest

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))

from parallel_support import (
    FIRST, SECOND, THIRD, ParallelCase, message_id, reply,
)

_OWN = {"agt-a": (FIRST, "tu-1"), "agt-b": (SECOND, "tu-2"), "agt-c": (THIRD, "tu-3")}


class _FlowCase(ParallelCase):

    def launch(self, *start_order):
        """Capture in dispatch order, start in start_order, then let links appear."""
        for agent_id in sorted(start_order):
            self.queue_dispatch(*_OWN[agent_id])
        for agent_id in start_order:
            self.start(agent_id)
        for agent_id in start_order:
            self.write_transcript(agent_id)
            self.link(agent_id, _OWN[agent_id][1])

    def assert_each_has_its_own_folder(self, *agent_ids):
        self.assertEqual(sorted(_OWN[a][0] for a in agent_ids), self.folders())
        for agent_id in agent_ids:
            instance = _OWN[agent_id][0]
            others = [a for a in agent_ids if a != agent_id]
            self.assert_settled(agent_id, instance, others=others)
            self.assertEqual(1, self.names(instance).count("invocation_end"), instance)
            output = self.paths.invocation_output(self.run_id(), instance).read_text("utf-8")
            self.assertIn(reply(agent_id), output)
            self.assertEqual([message_id(agent_id)], self.usage_ids(instance))
            self.assertIn(message_id(agent_id), json.dumps(self.raw_records(instance)))


class TestReversedOrder(_FlowCase):

    def test_two_copies_start_and_finish_reversed(self):
        self.launch("agt-b", "agt-a")
        for agent_id in ("agt-a", "agt-b"):
            self.use_tool(agent_id)
        for agent_id in ("agt-b", "agt-a"):
            self.replay(self.handback_of(agent_id))
            self.stop(agent_id)

        self.assert_each_has_its_own_folder("agt-a", "agt-b")
        for agent_id in ("agt-a", "agt-b"):
            self.assertEqual([f"{agent_id}-tool-1"], self.tool_call_ids(_OWN[agent_id][0]))

    def test_three_copies_interleaved(self):
        self.launch("agt-c", "agt-a", "agt-b")
        self.use_tool("agt-b", 1)
        self.use_tool("agt-c", 1)
        self.stop("agt-b")
        self.use_tool("agt-a", 1)
        self.stop("agt-c")
        self.stop("agt-a")

        self.assert_each_has_its_own_folder("agt-a", "agt-b", "agt-c")

    def test_agents_that_use_no_tools(self):
        self.launch("agt-b", "agt-a")

        self.stop("agt-b")
        self.stop("agt-a")

        self.assert_each_has_its_own_folder("agt-a", "agt-b")

    def test_agents_that_finish_after_the_queue_age_limit(self):
        self.launch("agt-b", "agt-a")
        path = self.paths.pending_dispatch_entry("correlation-session")
        aged = [dict(json.loads(line), created_at="2020-01-01T00:00:00.000Z")
                for line in self.queue_lines()]
        path.write_text("".join(json.dumps(e) + "\n" for e in aged), encoding="utf-8")

        self.stop("agt-a")
        self.stop("agt-b")

        self.assert_each_has_its_own_folder("agt-a", "agt-b")


if __name__ == "__main__":
    unittest.main()
