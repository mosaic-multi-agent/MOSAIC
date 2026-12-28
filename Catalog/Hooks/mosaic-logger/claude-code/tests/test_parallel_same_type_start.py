"""Identity given at SubagentStart: one, several and no waiting dispatches."""

import os
import sys
import unittest

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))

from correlation_support import dispatch_prompt
from parallel_support import FIRST, PLACEHOLDER, SECOND, TYPE, ParallelCase


class TestOneWaitingDispatch(ParallelCase):

    def test_the_agent_gets_the_dispatch_id_and_prompt(self):
        self.queue_dispatch(FIRST, "tu-1")

        self.start("agt-a")

        self.assert_settled("agt-a", FIRST)
        self.assertEqual([], self.queued_ids())

    def test_the_call_of_the_dispatch_is_kept_and_the_identity_is_not_confirmed(self):
        self.queue_dispatch(FIRST, "tu-1")

        self.start("agt-a")

        mapping = self.mapping("agt-a")
        self.assertEqual("tu-1", mapping.get("dispatch_call_id"))
        self.assertFalse(mapping.get("identity_confirmed", False))


class TestSeveralWaitingDispatches(ParallelCase):

    def test_each_start_gets_its_own_placeholder_without_a_prompt(self):
        self.start_ambiguous("agt-a", "agt-b")

        first = self.assert_placeholder("agt-a", others=["agt-b"])
        second = self.assert_placeholder("agt-b", others=["agt-a"])
        self.assertNotEqual(first, second)
        self.assertEqual(sorted([first, second]), self.folders())

    def test_no_waiting_dispatch_is_used_up(self):
        self.start_ambiguous("agt-a", "agt-b")

        self.assertEqual([FIRST, SECOND], self.queued_ids())

    def test_a_placeholder_has_no_dispatch_call(self):
        self.start_ambiguous("agt-a", "agt-b")

        self.assertRegex(self.mapped_instance("agt-a"), PLACEHOLDER)
        self.assertNotIn("dispatch_call_id", self.mapping("agt-a"))

    def test_an_id_named_in_the_task_message_does_not_replace_the_placeholder(self):
        self.queue_dispatch(FIRST, "tu-1")
        self.queue_dispatch(SECOND, "tu-2")

        self.start("agt-a", prompt=dispatch_prompt(FIRST))

        instance = self.mapped_instance("agt-a")
        self.assertRegex(instance, PLACEHOLDER)
        started = self.events(instance)[0]
        self.assertEqual(dispatch_prompt(FIRST), started.get("prompt"))
        self.assertEqual([FIRST, SECOND], self.queued_ids())

    def test_an_agent_already_known_keeps_its_invocation_when_started_again(self):
        self.queue_dispatch(FIRST, "tu-1")
        self.start("agt-a")
        self.queue_dispatch(SECOND, "tu-2")
        self.queue_dispatch(f"{TYPE}#14", "tu-3")
        # A link naming another captured dispatch: a start must not settle to it.
        self.link("agt-a", "tu-2")

        self.start("agt-a")

        self.assertEqual(FIRST, self.mapped_instance("agt-a"))
        self.assertEqual([FIRST], self.folders())
        self.assertEqual(1, self.names(FIRST).count("invocation_start"))


class TestNoWaitingDispatch(ParallelCase):

    def test_an_id_in_the_task_message_is_used(self):
        self.start("agt-a", prompt=dispatch_prompt(FIRST))

        self.assertEqual(FIRST, self.mapped_instance("agt-a"))
        self.assertNotIn("dispatch_call_id", self.mapping("agt-a"))

    def test_otherwise_a_placeholder_is_given(self):
        self.start("agt-a")

        self.assert_placeholder("agt-a")


if __name__ == "__main__":
    unittest.main()
