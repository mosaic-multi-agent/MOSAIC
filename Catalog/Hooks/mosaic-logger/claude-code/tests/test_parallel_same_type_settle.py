"""Settling the identity at each kind of later event, with a link that appears
late, never, or has already been applied."""

import os
import sys
import unittest

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))

from parallel_support import (
    FIRST, SECOND, ParallelCase, message_id, reply,
)


class TestEachKindOfLaterEventSettles(ParallelCase):
    """Two placeholders; the link of one agent is readable from its next event."""

    def setUp(self):
        super().setUp()
        self.start_ambiguous("agt-a", "agt-b")
        self.write_transcript("agt-a")
        self.link("agt-a", "tu-2")

    def assert_under_second(self):
        self.assert_settled("agt-a", SECOND, others=["agt-b"])
        self.assertIn(SECOND, self.folders())
        self.assertEqual(2, len(self.folders()))
        self.assertIs(True, self.mapping("agt-a").get("identity_confirmed"))
        self.assertEqual("tu-2", self.mapping("agt-a").get("dispatch_call_id"))

    def test_tool_call_start(self):
        self.replay(self.pre_tool_of("agt-a"))

        self.assert_under_second()
        self.assertEqual(["agt-a-tool-1"], self.tool_call_ids(SECOND))

    def test_tool_call_end(self):
        self.replay(self.post_tool_of("agt-a"))

        self.assert_under_second()
        self.assertIn("tool_call_end", self.names(SECOND))

    def test_failed_tool_call(self):
        self.replay(self.failed_tool_of("agt-a"))

        self.assert_under_second()
        self.assertIn("tool_call_end", self.names(SECOND))

    def test_hand_back(self):
        self.replay(self.handback_of("agt-a"))

        self.assert_under_second()
        self.assertIn("invocation_end", self.names(SECOND))
        output = self.paths.invocation_output(self.run_id(), SECOND).read_text("utf-8")
        self.assertIn(reply("agt-a"), output)
        self.assertEqual([message_id("agt-a")], self.usage_ids(SECOND))

    def test_stop(self):
        self.stop("agt-a")

        self.assert_under_second()
        self.assertIn("invocation_end", self.names(SECOND))
        self.assertEqual([message_id("agt-a")], self.usage_ids(SECOND))
        self.assertTrue(self.raw_records(SECOND))

    def test_compaction_before(self):
        self.replay(self.compact_of("agt-a", "pre"))

        self.assert_under_second()
        self.assertIn("compaction", self.names(SECOND))

    def test_compaction_after(self):
        self.replay(self.compact_of("agt-a", "post"))

        self.assert_under_second()
        self.assertIn("compaction", self.names(SECOND))

    def test_the_applied_dispatch_no_longer_waits(self):
        self.use_tool("agt-a")

        self.assertEqual([FIRST], self.queued_ids())

    def test_a_later_start_gets_the_one_dispatch_left(self):
        self.use_tool("agt-a")

        self.start("agt-c")

        self.assertEqual(FIRST, self.mapped_instance("agt-c"))


class TestLinkThatAppearsLate(ParallelCase):

    def test_events_logged_before_the_link_move_with_the_agent(self):
        self.start_ambiguous("agt-a", "agt-b")
        self.use_tool("agt-a", 1)
        placeholder = self.assert_placeholder("agt-a", others=["agt-b"])
        self.link("agt-a", "tu-2")

        self.use_tool("agt-a", 2)

        self.assert_settled("agt-a", SECOND, others=["agt-b"])
        self.assertEqual(["agt-a-tool-1", "agt-a-tool-2"], self.tool_call_ids(SECOND))
        self.assertNotIn(placeholder, self.folders())

    def test_usage_logged_before_the_identity_was_settled_is_logged_once(self):
        self.start_ambiguous("agt-a", "agt-b")
        self.write_transcript("agt-a")
        self.replay(self.handback_of("agt-a"))
        placeholder = self.mapped_instance("agt-a")
        self.assertEqual([message_id("agt-a")], self.usage_ids(placeholder))
        self.link("agt-a", "tu-2")

        self.stop("agt-a")

        self.assertEqual([message_id("agt-a")], self.usage_ids(SECOND))
        self.assertNotIn(placeholder, self.folders())
        self.assertEqual(1, self.names(SECOND).count("invocation_end"))


class TestLinkThatNeverAppears(ParallelCase):

    def test_the_agent_stays_a_placeholder_with_only_its_own_data(self):
        self.start_ambiguous("agt-a", "agt-b")
        self.use_tool("agt-a")
        self.stop("agt-a")

        instance = self.assert_placeholder("agt-a", others=["agt-b"])
        self.assertIn("invocation_end", self.names(instance))
        self.assertFalse(self.mapping("agt-a").get("identity_confirmed", False))

    def test_an_interrupted_agent_is_not_shown_under_a_hash_id(self):
        self.start_ambiguous("agt-a", "agt-b")
        self.use_tool("agt-a")

        self.assertEqual([], [f for f in self.folders() if "#" in f])
        self.assert_placeholder("agt-a", others=["agt-b"])
        self.assert_placeholder("agt-b", others=["agt-a"])

    def test_an_unreadable_link_is_tried_again(self):
        self.queue_dispatch(FIRST, "tu-1")
        self.start("agt-a")
        self.use_tool("agt-a", 1)
        self.assertEqual(FIRST, self.mapped_instance("agt-a"))
        self.assertFalse(self.mapping("agt-a").get("identity_confirmed", False))
        self.link("agt-a", "tu-1")

        self.use_tool("agt-a", 2)

        self.assertIs(True, self.mapping("agt-a").get("identity_confirmed"))


class TestConfirmedIdentity(ParallelCase):

    def test_a_confirmed_agent_does_not_follow_a_changed_link(self):
        self.start_ambiguous("agt-a", "agt-b")
        self.link("agt-a", "tu-2")
        self.use_tool("agt-a", 1)
        self.link("agt-a", "tu-1")

        self.use_tool("agt-a", 2)

        self.assert_settled("agt-a", SECOND, others=["agt-b"])

    def test_a_link_to_an_uncaptured_call_confirms_the_placeholder(self):
        self.start_ambiguous("agt-a", "agt-b")
        self.link("agt-a", "tu-never-captured")
        self.use_tool("agt-a", 1)
        placeholder = self.assert_placeholder("agt-a", others=["agt-b"])
        self.assertIs(True, self.mapping("agt-a").get("identity_confirmed"))
        self.link("agt-a", "tu-2")

        self.use_tool("agt-a", 2)

        self.assertEqual(placeholder, self.mapped_instance("agt-a"))


if __name__ == "__main__":
    unittest.main()
