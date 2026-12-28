"""Usage logging continues across a reassignment without duplicates or gaps."""

import pathlib
import sys
import unittest

sys.path.insert(0, str(pathlib.Path(__file__).resolve().parent))

from reassign_support import FROM, PLACEHOLDER, TO, ReassignCase, assistant_record, decode, read_lines


class UsageCase(ReassignCase):

    def usage_ids(self, inv, instance):
        return [e["record_id"] for e in map(decode, read_lines(inv.events_path(instance)))
                if isinstance(e, dict) and e.get("event") == "usage_record"]

    def moved_invocation(self, to=TO):
        inv = self.invocation()
        self.assertEqual(2, len(self.usage_ids(inv, FROM)))
        inv.move(to=to)
        return inv


class TestUsageAfterAMove(UsageCase):

    def test_records_logged_before_are_not_logged_again(self):
        inv = self.moved_invocation()

        emitted = inv.emit_usage(TO)

        self.assertEqual(0, emitted)
        self.assertEqual(2, len(self.usage_ids(inv, TO)))

    def test_a_new_record_is_still_logged(self):
        inv = self.moved_invocation()
        inv.write_transcript(inv.records + [assistant_record("msg_3")])

        emitted = inv.emit_usage(TO)

        self.assertEqual(1, emitted)
        ids = self.usage_ids(inv, TO)
        self.assertEqual(3, len(ids))
        self.assertEqual(3, len(set(ids)))

    def test_a_changed_record_is_logged_again(self):
        inv = self.moved_invocation()
        changed = assistant_record("msg_2")
        changed["message"]["usage"]["output_tokens"] = 999
        inv.write_transcript([inv.records[0], changed])

        emitted = inv.emit_usage(TO)

        self.assertEqual(1, emitted)

    def test_no_state_remains_for_the_old_events_file(self):
        inv = self.moved_invocation()

        self.assertFalse(inv.state_path(FROM).exists())
        self.assertTrue(inv.state_path(TO).exists())

    def test_usage_is_not_repeated_after_two_moves(self):
        inv = self.moved_invocation()

        inv.move(to=PLACEHOLDER, prompt=None, call_id=None, from_instance=TO)

        self.assertEqual(0, inv.emit_usage(PLACEHOLDER))
        self.assertEqual(2, len(self.usage_ids(inv, PLACEHOLDER)))

    def test_a_later_agent_under_the_freed_id_logs_its_usage(self):
        inv = self.moved_invocation()

        other = self.invocation(agent_id="agent-b2", instance=FROM, with_usage=False)
        other.write_transcript(inv.records)

        self.assertEqual(2, other.emit_usage(FROM))


if __name__ == "__main__":
    unittest.main()
