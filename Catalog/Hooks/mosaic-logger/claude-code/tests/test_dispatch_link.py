"""Keeping captured dispatches findable by the call ID of their 'Agent' call.

The dispatch capture records every dispatch for the whole session, apart from the
pending-dispatch queue: a start may take the queue entry and the queue drops old
entries, and the dispatch is still found. Lookups go through the harness link file
of an agent (see test_dispatch_link_lookup.py for the link itself).
"""

import json
import os
import sys
import time
import unittest
from unittest import mock

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))

from correlation_support import (
    RUN_ID, SESSION_ID, LinkCase, dispatch_prompt, pre_dispatch_payload,
)
from pending_dispatch_support import iso, run_actors

import mosaic_logger_dispatch_link as dispatch_link
import mosaic_logger_locked_append as locked_append
import mosaic_logger_pending_dispatch as pending
import mosaic_logger_runstate as runstate

_TYPE = "test-writer"


class RecordDispatchTest(LinkCase):

    def test_recorded_dispatch_is_found_with_all_its_values(self):
        stored = self.record("toolu_1", "test-writer#1", prompt="the prompt", agent_type=_TYPE)
        self.link("a1", "toolu_1")

        found = self.lookup("a1")

        self.assertTrue(stored)
        self.assertEqual(found.status, dispatch_link.LINK_CAPTURED)
        self.assertEqual(found.call_id, "toolu_1")
        self.assertEqual(tuple(found.dispatch), ("test-writer#1", RUN_ID, "the prompt"))
        self.assertEqual(found.dispatch.call_id, "toolu_1")

    def test_absent_run_id_and_prompt_come_back_as_none(self):
        self.record("toolu_1", "test-writer#1", run_id=None)
        self.link("a1", "toolu_1")

        found = self.lookup("a1")

        self.assertEqual(tuple(found.dispatch), ("test-writer#1", None, None))

    def test_dispatch_calls_file_lies_in_the_pending_dispatch_folder(self):
        path = self.paths.dispatch_calls_entry("abc:def")

        self.assertEqual(path.parent, self.paths.pending_dispatch_dir())
        self.assertEqual(path.name,
                         self.paths.pending_dispatch_entry("abc:def").stem + ".calls")

    def test_unusable_call_id_is_refused_and_writes_nothing(self):
        for call_id in (None, "", 7):
            with self.subTest(call_id=call_id):
                stored = self.record(call_id, "test-writer#1")

                self.assertIs(stored, False)
                self.assertFalse(self.calls_file().exists())

    def test_unwritable_store_returns_false_without_raising(self):
        self.calls_file().mkdir(parents=True)

        stored = self.record("toolu_1", "test-writer#1")

        self.assertIs(stored, False)

    def test_store_locked_by_another_writer_returns_false(self):
        lock = locked_append.lock_path(self.calls_file())
        lock.parent.mkdir(parents=True)
        lock.write_bytes(b"")

        stored = self.record("toolu_1", "test-writer#1")

        self.assertIs(stored, False)
        self.assertFalse(self.calls_file().exists())


class CaptureRecordsDispatchTest(LinkCase):

    def test_captured_dispatch_is_found_by_its_tool_use_id(self):
        self.capture(pre_dispatch_payload("test-writer#1", _TYPE, "toolu_1"))
        self.link("a1", "toolu_1")

        found = self.lookup("a1")

        self.assertEqual(found.status, dispatch_link.LINK_CAPTURED)
        self.assertEqual(tuple(found.dispatch),
                         ("test-writer#1", RUN_ID, dispatch_prompt("test-writer#1")))

    def test_dispatch_without_subagent_type_is_recorded(self):
        self.capture(pre_dispatch_payload("test-writer#1", None, "toolu_1"))
        self.link("a1", "toolu_1")

        found = self.lookup("a1")

        self.assertEqual(found.status, dispatch_link.LINK_CAPTURED)

    def test_dispatch_without_instance_id_is_not_recorded(self):
        self.capture(pre_dispatch_payload("x#1", _TYPE, "toolu_1", prompt="just do it"))
        self.link("a1", "toolu_1")

        found = self.lookup("a1")

        self.assertEqual(found.status, dispatch_link.LINK_UNCAPTURED)

    def test_capture_without_tool_use_id_still_queues_and_records_nothing(self):
        payload = pre_dispatch_payload("test-writer#1", _TYPE, "unused")
        del payload["tool_use_id"]

        self.capture(payload)

        self.assertEqual(self.queued_ids(), ["test-writer#1"])
        self.assertFalse(self.calls_file().exists())

    def test_dispatch_is_recorded_before_it_is_queued(self):
        statuses = []
        self.link("a1", "toolu_1")

        def put(*args, **kwargs):
            statuses.append(self.lookup("a1").status)
            return True

        with mock.patch.object(runstate, "put_pending_dispatch", side_effect=put):
            self.capture(pre_dispatch_payload("test-writer#1", _TYPE, "toolu_1"))

        self.assertEqual(statuses, [dispatch_link.LINK_CAPTURED])

    def _assert_queued_despite_record_failure(self, **failure):
        with mock.patch.object(dispatch_link, "record_dispatch", **failure) as record:
            self.capture(pre_dispatch_payload("test-writer#1", _TYPE, "toolu_1"))

        self.assertTrue(record.called)
        self.assertEqual(self.queued_ids(), ["test-writer#1"])

    def test_refused_record_does_not_prevent_queuing(self):
        self._assert_queued_despite_record_failure(return_value=False)

    def test_raising_record_does_not_prevent_queuing(self):
        self._assert_queued_despite_record_failure(side_effect=OSError("disk"))

    def test_failing_queue_does_not_prevent_recording(self):
        self.link("a1", "toolu_1")

        with mock.patch.object(runstate, "put_pending_dispatch",
                               side_effect=OSError("disk")):
            self.capture(pre_dispatch_payload("test-writer#1", _TYPE, "toolu_1"))

        self.assertEqual(self.lookup("a1").status, dispatch_link.LINK_CAPTURED)


class RecordOutlivesQueueTest(LinkCase):

    def _age_queue_and_files(self, seconds=3600):
        """Make every queued and recorded dispatch, and its file, look an hour old."""
        past = time.time() - seconds
        for path in self.paths.pending_dispatch_dir().iterdir():
            if path.suffix in (".jsonl", ".calls"):
                entries = [json.loads(line)
                           for line in path.read_text(encoding="utf-8").splitlines()]
                for entry in entries:
                    if "created_at" in entry:
                        entry["created_at"] = iso(seconds)
                path.write_text("".join(json.dumps(e) + "\n" for e in entries),
                                encoding="utf-8")
            os.utime(path, (past, past))

    def test_dispatch_is_found_after_a_start_took_it(self):
        self.capture(pre_dispatch_payload("test-writer#1", _TYPE, "toolu_1"))
        pending.take_pending_dispatch(self.paths, SESSION_ID, _TYPE)
        self.link("a1", "toolu_1")

        found = self.lookup("a1")

        self.assertEqual(self.queued_ids(), [])
        self.assertEqual(found.dispatch.agent_instance_id, "test-writer#1")

    def test_dispatch_is_found_after_the_queue_dropped_it_as_too_old(self):
        self.capture(pre_dispatch_payload("test-writer#1", _TYPE, "toolu_1"))
        self._age_queue_and_files()
        taken = pending.take_pending_dispatch(self.paths, SESSION_ID, _TYPE)
        self.capture(pre_dispatch_payload("test-writer#2", _TYPE, "toolu_2"))
        self.link("a1", "toolu_1")

        found = self.lookup("a1")

        self.assertIsNone(taken)
        self.assertEqual(found.dispatch.agent_instance_id, "test-writer#1")


class QueuedCallIdTest(LinkCase):

    def test_taken_dispatch_knows_the_call_that_made_it(self):
        self.capture(pre_dispatch_payload("planner#1", "planner", "toolu_1"),
                     pre_dispatch_payload("test-writer#2", _TYPE, "toolu_2"))

        taken = pending.take_pending_dispatch(self.paths, SESSION_ID, _TYPE)

        self.assertEqual(taken.call_id, "toolu_2")
        self.assertEqual(tuple(taken),
                         ("test-writer#2", RUN_ID, dispatch_prompt("test-writer#2")))

    def test_put_stores_the_call_id_in_the_queue_entry(self):
        pending.put_pending_dispatch(self.paths, SESSION_ID, "test-writer#1", None,
                                     call_id="toolu_1")

        self.assertEqual(json.loads(self.queue_lines()[0])["call_id"], "toolu_1")

    def test_unusable_call_id_is_left_out_and_reads_back_as_none(self):
        for call_id in (None, "", 7):
            with self.subTest(call_id=call_id):
                pending.put_pending_dispatch(self.paths, SESSION_ID, "test-writer#1", None,
                                             call_id=call_id)

                self.assertNotIn("call_id", json.loads(self.queue_lines()[0]))
                taken = pending.take_pending_dispatch(self.paths, SESSION_ID, _TYPE)
                self.assertIsNone(taken.call_id)


class ParallelAndSessionTest(LinkCase):

    def test_dispatches_captured_by_parallel_processes_are_all_found(self):
        numbers = range(8)
        specs = [("capture", json.dumps(pre_dispatch_payload(
            f"test-writer#{n}", _TYPE, f"toolu_{n}")), None) for n in numbers]

        run_actors(self.workspace, specs)
        for n in numbers:
            self.link(f"a{n}", f"toolu_{n}")

        found = [self.lookup(f"a{n}") for n in numbers]

        self.assertEqual([f.dispatch and f.dispatch.agent_instance_id for f in found],
                         [f"test-writer#{n}" for n in numbers])

    def test_one_session_does_not_see_the_dispatches_of_another(self):
        self.capture(pre_dispatch_payload("test-writer#1", _TYPE, "toolu_1"),
                     pre_dispatch_payload("test-writer#2", _TYPE, "toolu_2",
                                          session_id="other-session"))
        self.link("a1", "toolu_1")
        self.link("a2", "toolu_2")

        own = self.lookup("a1")
        foreign = self.lookup("a2")
        other = self.lookup("a2", session_id="other-session")

        self.assertEqual(own.dispatch.agent_instance_id, "test-writer#1")
        self.assertEqual((foreign.status, foreign.dispatch),
                         (dispatch_link.LINK_UNCAPTURED, None))
        self.assertEqual(other.dispatch.agent_instance_id, "test-writer#2")


if __name__ == "__main__":
    unittest.main()
