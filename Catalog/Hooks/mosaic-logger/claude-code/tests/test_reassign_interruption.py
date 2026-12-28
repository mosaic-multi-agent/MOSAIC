"""A reassignment that fails or is cut off loses nothing and can be completed later."""

import functools
import pathlib
import sys
import unittest

sys.path.insert(0, str(pathlib.Path(__file__).resolve().parent))

from reassign_fault_support import Killed, injected
from reassign_support import (
    FROM, NEW_PROMPT, OLD_PROMPT, PLACEHOLDER, RAW_BYTES, RAW_META, RESPONSE, RUN_ID, TO,
    Invocation, ReassignCase, age_everything, artifacts, assistant_record, decode, folders,
    read_lines, read_text, reassign)

_MAX_POINTS = 600


class InterruptionCase(ReassignCase):

    def interruptions(self, kill, build=Invocation, prefix="p"):
        """Yield (invocation, result) for a move interrupted at each point in turn.

        `build` makes the log in an empty workspace. `result` is None when the
        process died. Ends with the first run that the fault no longer reaches.
        """
        for point in range(1, _MAX_POINTS):
            workspace = self.workspace / f"{prefix}{point}"
            workspace.mkdir()
            inv = build(workspace)
            result = None
            with injected(point, kill) as fault:
                try:
                    result = inv.move()
                except Killed:
                    pass
            if not fault.triggered:
                self.assertGreater(point, 1, "the move changed no file")
                return
            age_everything(inv.paths)
            with self.subTest(point=point):
                yield inv, result
        self.fail("the move never completed")

    def assert_entry_unchanged_or_move_complete(self, inv):
        if inv.read_mapping()["agent_instance_id"] == TO:
            self.assert_moved(inv)
        else:
            self.assertEqual(inv.mapping, inv.read_mapping())

    def add_late_event(self, inv):
        """A writer that still sees the old ID appends under it; returns the line."""
        inv.append(inv.events_path(FROM), "tool_call_start", 8, agent_instance_id=FROM,
                   tool_name="Late")
        return read_lines(inv.events_path(FROM))[-1]

    def left_incomplete(self, **kwargs):
        """Logs of moves cut off at each point where the entry still names FROM."""
        for inv, _ in self.interruptions(kill=True, **kwargs):
            if inv.read_mapping()["agent_instance_id"] == FROM:
                yield inv


class TestProcessDeath(InterruptionCase):

    def test_calling_again_completes_the_move_from_any_point(self):
        for inv, _ in self.interruptions(kill=True):
            self.assert_entry_unchanged_or_move_complete(inv)

            result = inv.move()

            self.assertIn(result, (reassign.REASSIGN_MOVED, reassign.REASSIGN_UNCHANGED))
            self.assert_moved(inv)
            self.assertEqual(0, inv.emit_usage(TO))

    def test_events_written_under_the_old_id_meanwhile_are_kept_at_the_end(self):
        for inv, _ in self.interruptions(kill=True):
            if inv.read_mapping()["agent_instance_id"] != FROM:
                continue
            late = self.add_late_event(inv)

            result = inv.move()

            self.assertEqual(reassign.REASSIGN_MOVED, result)
            self.assert_moved(inv, late=[late])

    def test_a_new_target_can_be_named_and_the_abandoned_one_disappears(self):
        for inv, _ in self.interruptions(kill=True):
            if inv.read_mapping()["agent_instance_id"] != FROM:
                continue

            result = inv.move(to=PLACEHOLDER, prompt=None, call_id=None)

            self.assertEqual(reassign.REASSIGN_MOVED, result)
            self.assert_moved(inv, to=PLACEHOLDER, prompt=None, call_id=None)
            self.assertFalse(inv.state_path(TO).exists())
            self.assertEqual(0, inv.emit_usage(PLACEHOLDER))

    def test_the_move_can_be_taken_back_to_the_id_the_entry_names(self):
        for inv, _ in self.interruptions(kill=True):
            if inv.read_mapping()["agent_instance_id"] != FROM:
                continue

            result = inv.move(to=FROM, prompt=NEW_PROMPT, call_id=None, confirmed=False)

            self.assertIn(result, (reassign.REASSIGN_MOVED, reassign.REASSIGN_UNCHANGED))
            self.assertEqual([FROM], folders(inv.paths, RUN_ID))
            self.assertEqual(self.without_prompts(inv.lines),
                             self.without_prompts(read_lines(inv.events_path(FROM))))
            self.assert_files_name_the_old_id(inv)
            self.assertFalse(inv.state_path(TO).exists())
            self.assertEqual(0, inv.emit_usage(FROM))

    def assert_files_name_the_old_id(self, inv):
        self.assertEqual(artifacts.render_output(inv.ctx, FROM, RESPONSE, "SUCCESS", None),
                         read_text(inv.paths.invocation_output(RUN_ID, FROM)))
        # The prompt is the new one only if the call had a move to complete.
        self.assertIn(read_text(inv.paths.invocation_input(RUN_ID, FROM)),
                      [artifacts.render_input(inv.ctx, FROM, prompt)
                       for prompt in (OLD_PROMPT, NEW_PROMPT)])
        raw_path = inv.paths.invocation_raw(RUN_ID, FROM)
        self.assertEqual(RAW_BYTES, raw_path.read_bytes())
        self.assertEqual(RAW_META, raw_path.with_name("04_session.meta.json").read_bytes())
        expected = dict(inv.mapping)
        del expected["dispatch_call_id"]
        self.assertEqual(expected, inv.read_mapping())

    @staticmethod
    def without_prompts(lines):
        """Events minus the parts a prompt change may touch."""
        result = []
        for event in map(decode, lines):
            if isinstance(event, dict):
                if event["event"] == "turn" and event.get("role") == "user":
                    continue
                event.pop("prompt", None)
            result.append(event)
        return result


class TestLateWritesUnderTheOldId(InterruptionCase):

    def test_usage_logged_late_appears_once_after_completion(self):
        for inv in self.left_incomplete():
            inv.write_transcript(inv.records + [assistant_record("msg_3")])
            inv.emit_usage(FROM)

            result = inv.move()

            self.assertEqual(reassign.REASSIGN_MOVED, result)
            self.assertEqual([TO], folders(inv.paths))
            ids = [e["record_id"] for e in map(decode, read_lines(inv.events_path(TO)))
                   if isinstance(e, dict) and e.get("event") == "usage_record"]
            self.assertEqual((3, 3), (len(ids), len(set(ids))))
            self.assertFalse(inv.state_path(FROM).exists())
            self.assertEqual(0, inv.emit_usage(TO))

    def test_output_written_late_is_moved_to_the_new_id(self):
        without_output = functools.partial(Invocation, with_output=False)
        for inv in self.left_incomplete(build=without_output):
            late = inv.paths.invocation_output(RUN_ID, FROM)
            late.parent.mkdir(parents=True, exist_ok=True)
            artifacts.write_artifact(
                late, artifacts.render_output(inv.ctx, FROM, RESPONSE, "SUCCESS", None))

            result = inv.move()

            self.assertEqual(reassign.REASSIGN_MOVED, result)
            self.assertEqual([TO], folders(inv.paths))
            self.assertEqual(
                artifacts.render_output(inv.ctx, TO, RESPONSE, "SUCCESS", None),
                read_text(inv.paths.invocation_output(RUN_ID, TO)))


class TestCompletionCutOff(InterruptionCase):

    def cut_off_with_late_event(self, point, workspace):
        """A move killed at `point`, followed by an event under the old ID."""
        inv = Invocation(workspace)
        with injected(point, kill=True):
            try:
                inv.move()
            except Killed:
                pass
        age_everything(inv.paths)
        self.assertEqual(FROM, inv.read_mapping()["agent_instance_id"])
        inv.late = self.add_late_event(inv)
        return inv

    def test_a_cut_off_completion_can_itself_be_completed(self):
        for first, (cut, _) in enumerate(self.interruptions(kill=True), start=1):
            if cut.read_mapping()["agent_instance_id"] != FROM:
                continue
            build = functools.partial(self.cut_off_with_late_event, first)
            for inv, _ in self.interruptions(kill=True, build=build, prefix=f"p{first}s"):
                if inv.read_mapping()["agent_instance_id"] == TO:
                    self.assert_moved(inv, late=[inv.late])
                else:
                    self.assertEqual(inv.mapping, inv.read_mapping())

                result = inv.move()

                self.assertIn(result,
                              (reassign.REASSIGN_MOVED, reassign.REASSIGN_UNCHANGED))
                self.assert_moved(inv, late=[inv.late])
                self.assertEqual(0, inv.emit_usage(TO))


class TestOpenFileInTheOldFolder(InterruptionCase):

    def test_nothing_is_lost_and_the_move_completes_once_it_is_closed(self):
        inv = self.invocation()

        with open(inv.events_path(FROM), "rb"):
            result = inv.move()

            self.assertIn(result, (reassign.REASSIGN_MOVED, reassign.REASSIGN_FAILED))
            self.assert_entry_unchanged_or_move_complete(inv)
        again = inv.move()

        self.assertIn(again, (reassign.REASSIGN_MOVED, reassign.REASSIGN_UNCHANGED))
        self.assert_moved(inv)
        self.assertEqual(0, inv.emit_usage(TO))


class TestIoError(InterruptionCase):

    def test_an_error_at_any_point_is_reported_not_raised_and_loses_nothing(self):
        for inv, result in self.interruptions(kill=False):
            self.assertIn(result, (reassign.REASSIGN_MOVED, reassign.REASSIGN_FAILED))
            self.assert_entry_unchanged_or_move_complete(inv)
            if result == reassign.REASSIGN_MOVED:
                self.assert_moved(inv)

            again = inv.move()

            self.assertIn(again, (reassign.REASSIGN_MOVED, reassign.REASSIGN_UNCHANGED))
            self.assert_moved(inv)
            self.assertEqual(0, inv.emit_usage(TO))


if __name__ == "__main__":
    unittest.main()
