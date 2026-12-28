"""Correcting a '#' ID given at start: contradicted by the link, withdrawn, held
by the wrong agent, or dispatched twice."""

import os
import sys
import unittest

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))

from correlation_support import dispatch_prompt
from parallel_support import FIRST, SECOND, ParallelCase, message_id


class TestContradictedId(ParallelCase):
    """agt-a's own dispatch no longer waits, so it takes the other one at start."""

    def setUp(self):
        super().setUp()
        self.record_only(FIRST, "tu-1")
        self.queue_dispatch(SECOND, "tu-2")
        self.start("agt-a")
        self.link("agt-a", "tu-1")

    def test_the_agent_moves_to_the_id_its_link_names(self):
        self.assertEqual(SECOND, self.mapped_instance("agt-a"))

        self.use_tool("agt-a")

        self.assert_settled("agt-a", FIRST)
        self.assertEqual([FIRST], self.folders())

    def test_the_owner_of_the_taken_dispatch_gets_its_own_id(self):
        self.use_tool("agt-a")
        self.start("agt-b")
        self.link("agt-b", "tu-2")

        self.use_tool("agt-b")

        self.assert_settled("agt-a", FIRST, others=["agt-b"])
        self.assert_settled("agt-b", SECOND, others=["agt-a"])
        self.assertEqual([FIRST, SECOND], self.folders())

    def test_a_displaced_holder_still_gets_its_own_id(self):
        self.start("agt-b")
        self.link("agt-b", "tu-2")
        self.use_tool("agt-b")
        self.assert_placeholder("agt-a", others=["agt-b"])
        self.assertFalse(self.mapping("agt-a").get("identity_confirmed", False))

        self.use_tool("agt-a")

        self.assert_settled("agt-a", FIRST, others=["agt-b"])
        self.assert_settled("agt-b", SECOND, others=["agt-a"])
        self.assertEqual([FIRST, SECOND], self.folders())


class TestOwnDispatchNeverCaptured(ParallelCase):
    """Only agt-b's dispatch was captured; agt-a takes it at start."""

    def setUp(self):
        super().setUp()
        self.queue_dispatch(SECOND, "tu-2")
        self.start("agt-a")
        self.link("agt-a", "tu-own")

    def test_the_hash_id_is_withdrawn_with_the_other_prompt(self):
        self.use_tool("agt-a")

        instance = self.assert_placeholder("agt-a")
        self.assertEqual([instance], self.folders())
        self.assertNotIn(SECOND, self.folder_text(instance))
        self.assertNotIn("dispatch_call_id", self.mapping("agt-a"))
        self.assertIs(True, self.mapping("agt-a").get("identity_confirmed"))

    def start_owner(self):
        self.start("agt-b")
        self.link("agt-b", "tu-2")

    def assert_owner_has_its_id_and_the_other_a_placeholder(self):
        self.assert_settled("agt-b", SECOND, others=["agt-a"])
        instance = self.assert_placeholder("agt-a", others=["agt-b"])
        self.assertEqual(sorted([instance, SECOND]), self.folders())

    def test_owner_checked_after_the_wrong_holder(self):
        self.use_tool("agt-a")
        self.start_owner()

        self.use_tool("agt-b")

        self.assert_owner_has_its_id_and_the_other_a_placeholder()
        self.assert_wrong_holder_kept_its_tool_calls()

    def test_owner_checked_first(self):
        self.start_owner()

        self.use_tool("agt-b")
        self.use_tool("agt-a")

        self.assert_owner_has_its_id_and_the_other_a_placeholder()
        self.assert_wrong_holder_kept_its_tool_calls()

    def assert_wrong_holder_kept_its_tool_calls(self, *numbers):
        expected = [f"agt-a-tool-{n}" for n in numbers or (1,)]
        self.assertEqual(expected, self.tool_call_ids(self.mapped_instance("agt-a")))

    def test_wrong_holder_without_any_event_is_displaced(self):
        self.start_owner()

        self.use_tool("agt-b")

        self.assert_owner_has_its_id_and_the_other_a_placeholder()

    def test_wrong_holder_finishes_first(self):
        self.stop("agt-a")
        self.start_owner()

        self.stop("agt-b")

        self.assert_owner_has_its_id_and_the_other_a_placeholder()
        instance = self.mapped_instance("agt-a")
        self.assertEqual(1, self.names(instance).count("invocation_end"))
        self.assertEqual([message_id("agt-a")], self.usage_ids(instance))

    def test_owner_finishes_while_the_wrong_holder_still_runs(self):
        self.use_tool("agt-a", 1)
        self.start_owner()
        self.stop("agt-b")

        self.use_tool("agt-a", 2)
        self.stop("agt-a")

        self.assert_owner_has_its_id_and_the_other_a_placeholder()
        self.assert_wrong_holder_kept_its_tool_calls(1, 2)


class TestIdDispatchedTwice(ParallelCase):

    def setUp(self):
        super().setUp()
        self.queue_dispatch(FIRST, "tu-1")
        self.start("agt-a")
        self.link("agt-a", "tu-1")
        self.use_tool("agt-a")
        self.record_only(FIRST, "tu-again")

    def test_the_holder_keeps_the_id_and_the_later_placeholder_stays(self):
        self.queue_dispatch(SECOND, "tu-2")
        self.queue_dispatch(f"{SECOND}0", "tu-3")
        self.queue_dispatch(FIRST, "tu-again")
        self.start("agt-b")
        self.link("agt-b", "tu-again")

        self.use_tool("agt-b")

        self.assert_settled("agt-a", FIRST, others=["agt-b"])
        self.assert_placeholder("agt-b", others=["agt-a"])
        self.assertFalse(self.mapping("agt-b").get("identity_confirmed", False))
        self.assertEqual([SECOND, f"{SECOND}0"], self.queued_ids())

    def test_a_later_agent_with_another_hash_id_moves_to_a_placeholder(self):
        self.queue_dispatch(SECOND, "tu-2")
        self.start("agt-b")
        self.link("agt-b", "tu-again")

        self.use_tool("agt-b")

        self.assert_settled("agt-a", FIRST, others=["agt-b"])
        self.assert_placeholder("agt-b", others=["agt-a"])
        self.assertFalse(self.mapping("agt-b").get("identity_confirmed", False))


class TestUnconfirmedHolderThroughAnotherCall(ParallelCase):
    """agt-a holds the ID and has had no event; agt-b links a second dispatch of it."""

    def link_the_second_dispatch_of_the_id(self):
        self.record_only(FIRST, "tu-again")
        self.queue_dispatch(SECOND, "tu-2")
        self.start("agt-b")
        self.link("agt-b", "tu-again")

        self.use_tool("agt-b")

    def assert_holder_untouched(self):
        self.assert_settled("agt-a", FIRST, others=["agt-b"])
        self.assert_placeholder("agt-b", others=["agt-a"])
        self.assertFalse(self.mapping("agt-b").get("identity_confirmed", False))

    def test_a_holder_from_a_dispatch_is_not_displaced(self):
        self.queue_dispatch(FIRST, "tu-1")
        self.start("agt-a")

        self.link_the_second_dispatch_of_the_id()

        self.assert_holder_untouched()
        self.assertEqual("tu-1", self.mapping("agt-a").get("dispatch_call_id"))

    def test_a_holder_from_its_task_message_is_not_displaced(self):
        self.start("agt-a", prompt=dispatch_prompt(FIRST))

        self.link_the_second_dispatch_of_the_id()

        self.assert_holder_untouched()


class TestUncapturedLinkKeepsAnIdOfTheSameOrAnUnknownCall(ParallelCase):
    """The agent's dispatch was queued but its record was not written."""

    def settle_against_the_uncaptured_link(self, queued_call_id):
        self.queue_only(FIRST, queued_call_id)
        self.start("agt-a")
        self.link("agt-a", "tu-own")

        self.use_tool("agt-a")

        self.assert_settled("agt-a", FIRST)
        self.assertEqual([FIRST], self.folders())
        self.assertIs(True, self.mapping("agt-a").get("identity_confirmed"))

    def test_an_id_from_the_same_call_stays(self):
        self.settle_against_the_uncaptured_link("tu-own")

        self.assertEqual("tu-own", self.mapping("agt-a").get("dispatch_call_id"))

    def test_an_id_from_an_entry_without_a_call_stays(self):
        self.settle_against_the_uncaptured_link(None)

        self.assertNotIn("dispatch_call_id", self.mapping("agt-a"))


class TestUncapturedLinkKeepsAnExplicitId(ParallelCase):

    def test_an_id_from_the_agents_own_task_message_stays(self):
        self.start("agt-a", prompt=dispatch_prompt(FIRST))
        self.link("agt-a", "tu-own")

        self.use_tool("agt-a")

        self.assertEqual(FIRST, self.mapped_instance("agt-a"))
        self.assertIs(True, self.mapping("agt-a").get("identity_confirmed"))


if __name__ == "__main__":
    unittest.main()
