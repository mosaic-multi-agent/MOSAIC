"""The queue with several waiting dispatches of one type, and discarding by call."""

import os
import sys
import unittest

_TESTS = os.path.dirname(os.path.abspath(__file__))
sys.path.insert(0, os.path.dirname(_TESTS))
sys.path.insert(0, _TESTS)

import mosaic_logger_pending_dispatch as pending
from locked_append_support import hold_lock
from pending_dispatch_support import (
    QueueCase, SESSION, entry, queue_path, read_queue_ids, write_queue,
)


def _with_call(instance, call_id, **kwargs):
    return dict(entry(instance, "Research", **kwargs), call_id=call_id)


class TestAmbiguousTake(QueueCase):

    def test_two_fresh_entries_of_the_type_give_the_falsy_marker(self):
        write_queue(self.paths, [_with_call("Research#1", "a"), _with_call("Research#2", "b")])

        got = self.take("Research")

        self.assertIs(pending.AMBIGUOUS, got)
        self.assertFalse(got)

    def test_no_fresh_entry_is_removed(self):
        write_queue(self.paths, [_with_call("Research#1", "a"), "{broken",
                                 _with_call("Research#2", "b")])

        self.take("Research")

        remaining = queue_path(self.paths).read_text("utf-8")
        self.assertIn("Research#1", remaining)
        self.assertIn("Research#2", remaining)

    def test_a_stale_entry_does_not_make_the_type_ambiguous(self):
        write_queue(self.paths, [_with_call("Research#1", "a", age=500),
                                 _with_call("Research#2", "b")])

        self.assertEqual("Research#2", self.take_id("Research"))


class TestDiscard(QueueCase):

    def discard(self, call_id):
        return pending.discard_pending_dispatch(self.paths, SESSION, call_id)

    def test_removes_the_entry_of_the_call_and_keeps_the_others_in_order(self):
        write_queue(self.paths, [_with_call("Research#1", "a"), _with_call("Research#2", "b"),
                                 _with_call("Research#3", "c")])

        self.assertTrue(self.discard("b"))
        self.assertEqual(["Research#1", "Research#3"], read_queue_ids(self.paths))

    def test_removes_a_stale_entry_too(self):
        write_queue(self.paths, [_with_call("Research#1", "a", age=500)])

        self.assertTrue(self.discard("a"))
        self.assertEqual([], read_queue_ids(self.paths))

    def test_an_unknown_call_succeeds(self):
        write_queue(self.paths, [_with_call("Research#1", "a")])

        self.assertTrue(self.discard("zz"))
        self.assertEqual(["Research#1"], read_queue_ids(self.paths))

    def test_without_a_queue_file_succeeds_and_creates_none(self):
        self.assertTrue(self.discard("a"))
        self.assertFalse(queue_path(self.paths).exists())

    def test_an_empty_call_id_fails(self):
        write_queue(self.paths, [_with_call("Research#1", "a")])

        self.assertFalse(self.discard(""))
        self.assertFalse(self.discard(None))

    def test_a_locked_queue_fails_and_is_left_alone(self):
        write_queue(self.paths, [_with_call("Research#1", "a")])
        hold_lock(queue_path(self.paths))

        self.assertFalse(self.discard("a"))
        self.assertEqual(["Research#1"], read_queue_ids(self.paths))


if __name__ == "__main__":
    unittest.main()
