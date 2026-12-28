"""A settling move that fails is completed by a later event, and a start never
takes an ID its rightful owner already holds."""

import contextlib
import os
import sys
import unittest
from unittest import mock

_TESTS = os.path.dirname(os.path.abspath(__file__))
sys.path.insert(0, os.path.dirname(_TESTS))
sys.path.insert(0, _TESTS)

import mosaic_logger_core as core
import mosaic_logger_pending_dispatch as pending
import mosaic_logger_reassign as reassign
import mosaic_logger_settle as settle
import mosaic_logger_start_identity as start_identity
from correlation_support import RUN_ID, dispatch_prompt
from parallel_support import FIRST, PLACEHOLDER, SECOND, TYPE, ParallelCase


class TestIncompleteMoves(ParallelCase):

    def fail_the_next_move(self):
        real = reassign.reassign_invocation
        calls = []

        def once(*args, **kwargs):
            calls.append(args)
            if len(calls) == 1:
                return reassign.REASSIGN_FAILED
            return real(*args, **kwargs)

        patcher = mock.patch.object(reassign, "reassign_invocation", once)
        patcher.start()
        self.addCleanup(patcher.stop)
        return calls

    def test_a_move_to_the_dispatch_id_is_completed_by_the_next_event(self):
        self.start_ambiguous("agt-a", "agt-b")
        self.link("agt-a", "tu-2")
        calls = self.fail_the_next_move()

        self.use_tool("agt-a", 1)
        self.use_tool("agt-a", 2)

        self.assertTrue(calls, "the failure was never injected")
        self.assert_settled("agt-a", SECOND, others=["agt-b"])
        self.assertEqual(["agt-a-tool-1", "agt-a-tool-2"], self.tool_call_ids(SECOND))

    def test_a_withdrawal_is_completed_by_the_next_event(self):
        self.queue_dispatch(SECOND, "tu-2")
        self.start("agt-a")
        self.link("agt-a", "tu-own")
        calls = self.fail_the_next_move()

        self.replay(self.pre_tool_of("agt-a"))
        self.assertTrue(calls, "the failure was never injected")
        self.assertEqual(SECOND, self.mapped_instance("agt-a"))
        self.assertFalse(self.mapping("agt-a").get("identity_confirmed", False))
        self.replay(self.post_tool_of("agt-a"))

        instance = self.assert_placeholder("agt-a")
        self.assertEqual([instance], self.folders())

    def test_a_failed_displacement_is_completed_by_the_owners_next_event(self):
        self.queue_dispatch(SECOND, "tu-2")
        self.start("agt-a")
        self.start("agt-b")
        self.link("agt-b", "tu-2")
        calls = self.fail_the_next_move()

        self.use_tool("agt-b", 1)
        self.use_tool("agt-b", 2)

        self.assertTrue(calls, "the failure was never injected")
        self.assert_settled("agt-b", SECOND, others=["agt-a"])
        self.assert_placeholder("agt-a", others=["agt-b"])


class TestStartOfAnIdAlreadySettled(ParallelCase):
    """Another agent settled under the dispatch while this start was taking it."""

    def register(self, call_id):
        ctx = core.HookContext(
            self.start_of("agt-b"), self.workspace, self.paths, "2026-10-01T10:00:00.000Z")
        ctx.run_id = RUN_ID
        identity = start_identity.StartIdentity(
            SECOND, RUN_ID, dispatch_prompt(SECOND), start_identity.SOURCE_DISPATCH, call_id)
        return settle.register_start(ctx, identity)

    def settle_owner(self):
        self.queue_dispatch(SECOND, "tu-2")
        self.start("agt-a")
        self.link("agt-a", "tu-2")
        self.use_tool("agt-a")

    def test_the_same_dispatch_call_gives_the_start_a_placeholder_without_prompt(self):
        self.settle_owner()

        got = self.register("tu-2")

        self.assertRegex(got.agent_instance_id, PLACEHOLDER)
        self.assertIsNone(got.prompt)
        self.assertEqual(got.agent_instance_id, self.mapped_instance("agt-b"))
        self.assertEqual(SECOND, self.mapped_instance("agt-a"))

    def test_another_dispatch_call_leaves_the_id_in_use(self):
        self.settle_owner()

        got = self.register("tu-again")

        self.assertEqual(SECOND, got.agent_instance_id)
        self.assertEqual("tu-again", self.mapping("agt-b").get("dispatch_call_id"))

    def test_the_start_handler_logs_under_the_identity_it_was_registered_with(self):
        self.settle_owner()
        owner_folder = self.folder_text(SECOND)
        taken = pending.PendingDispatch(
            SECOND, RUN_ID, dispatch_prompt(SECOND), call_id="tu-2")

        with mock.patch.object(pending, "take_pending_dispatch", return_value=taken):
            self.start("agt-b")

        instance = self.assert_placeholder("agt-b", others=["agt-a"])
        self.assertEqual(sorted([instance, SECOND]), self.folders())
        self.assertEqual(owner_folder, self.folder_text(SECOND))


class TestGuardNotObtained(ParallelCase):

    def refuse_the_guard(self):
        calls = []

        @contextlib.contextmanager
        def refused(*args, **kwargs):
            calls.append(args)
            yield False

        patcher = mock.patch.object(reassign, "holding_invocation", refused)
        patcher.start()
        self.addCleanup(patcher.stop)
        return calls

    def test_the_events_are_still_logged_under_the_mapped_id(self):
        self.queue_dispatch(FIRST, "tu-1")
        self.start("agt-a")
        calls = self.refuse_the_guard()

        self.use_tool("agt-a")
        asked_by_tool_events = len(calls)
        self.stop("agt-a")

        self.assertTrue(asked_by_tool_events, "the tool events never asked for the guard")
        self.assertGreater(len(calls), asked_by_tool_events, "stop never asked for the guard")
        self.assertEqual(["agt-a-tool-1"], self.tool_call_ids(FIRST))
        self.assertIn("tool_call_end", self.names(FIRST))
        self.assertEqual(1, self.names(FIRST).count("invocation_end"))
        self.assertEqual([FIRST], self.folders())


class TestPlaceholderIds(unittest.TestCase):

    def test_placeholders_have_the_fallback_form_and_differ(self):
        first = start_identity.placeholder_instance_id(TYPE)
        second = start_identity.placeholder_instance_id(TYPE)

        self.assertRegex(first, PLACEHOLDER)
        self.assertNotEqual(first, second)
        self.assertNotEqual(FIRST, first)


if __name__ == "__main__":
    unittest.main()
