"""Reassignments that must change nothing, and repeated reassignments."""

import json
import pathlib
import sys
import unittest

sys.path.insert(0, str(pathlib.Path(__file__).resolve().parent))

from reassign_support import (
    FROM, NEW_PROMPT, OLD_CALL, PLACEHOLDER, RUN_ID, TO, ReassignCase, folders, reassign,
    runstate, snapshot)

OTHER = "agent-b2"


class ConflictCase(ReassignCase):

    def map_agent(self, agent_id, instance):
        runstate.put_agent_mapping(self.paths, RUN_ID, agent_id, instance, "worker")

    def assert_nothing_changes(self, expected, inv, **move):
        before = snapshot(self.paths)
        before_folders = folders(self.paths)

        result = inv.move(**move)

        self.assertEqual(expected, result)
        self.assertEqual(before, snapshot(self.paths))
        self.assertEqual(before_folders, folders(self.paths))


class TestConflicts(ConflictCase):

    def test_the_target_id_belongs_to_another_agent_with_a_log(self):
        inv = self.invocation()
        self.invocation(agent_id=OTHER, instance=TO, prompt="other task")

        self.assert_nothing_changes(reassign.REASSIGN_CONFLICT, inv)

    def test_the_target_id_is_mapped_to_another_agent_that_has_no_folder_yet(self):
        inv = self.invocation()
        self.map_agent(OTHER, TO)

        self.assert_nothing_changes(reassign.REASSIGN_CONFLICT, inv)

    def test_the_target_folder_exists_without_any_mapping(self):
        inv = self.invocation()
        stray = self.paths.invocation_events(RUN_ID, TO)
        stray.parent.mkdir(parents=True)
        stray.write_text('{"event": "stray"}\n', encoding="utf-8")

        self.assert_nothing_changes(reassign.REASSIGN_CONFLICT, inv)

    def test_another_agent_shares_the_source_id(self):
        inv = self.invocation()
        self.map_agent(OTHER, FROM)

        self.assert_nothing_changes(reassign.REASSIGN_CONFLICT, inv)

    def test_ids_that_give_the_same_folder_count_as_equal(self):
        inv = self.invocation()
        self.map_agent(OTHER, "worker_7")

        self.assert_nothing_changes(reassign.REASSIGN_CONFLICT, inv, to="worker/7")


class TestSuperseded(ConflictCase):

    def test_an_agent_without_a_mapping(self):
        inv = self.invocation()
        inv.mapping_path().unlink()

        self.assert_nothing_changes(reassign.REASSIGN_SUPERSEDED, inv)

    def test_an_agent_that_is_under_neither_id(self):
        inv = self.invocation()

        self.assert_nothing_changes(reassign.REASSIGN_SUPERSEDED, inv,
                                    from_instance=PLACEHOLDER)


class TestAlreadyUnderTheTarget(ConflictCase):

    def test_repeating_a_move_changes_nothing(self):
        inv = self.invocation()
        inv.move()

        self.assert_nothing_changes(reassign.REASSIGN_UNCHANGED, inv,
                                    prompt="a different prompt")

    def test_from_equal_to_target_leaves_the_log_untouched(self):
        inv = self.invocation()
        before = snapshot(self.paths)

        result = inv.move(to=FROM, prompt=NEW_PROMPT, call_id=OLD_CALL, confirmed=False)

        self.assertEqual(reassign.REASSIGN_UNCHANGED, result)
        after = snapshot(self.paths)
        map_key = ".agent-map/" + inv.mapping_path().name
        self.assertEqual(json.loads(before.pop(map_key)), json.loads(after.pop(map_key)))
        self.assertEqual(before, after)

    def test_it_wins_over_a_conflict_with_an_agent_sharing_the_id(self):
        inv = self.invocation()
        self.map_agent(OTHER, FROM)

        self.assertEqual(reassign.REASSIGN_UNCHANGED, inv.move(to=FROM))

    def test_the_call_id_is_set_and_the_identity_confirmed(self):
        inv = self.invocation()

        inv.move(to=FROM, call_id="toolu_other", confirmed=True)

        self.assertEqual(
            dict(inv.mapping, dispatch_call_id="toolu_other", identity_confirmed=True),
            inv.read_mapping())

    def test_the_call_id_is_removed_when_none_is_given(self):
        inv = self.invocation()

        inv.move(to=FROM, call_id=None, confirmed=False)

        mapping = inv.read_mapping()
        self.assertNotIn("dispatch_call_id", mapping)
        self.assertFalse(mapping.get("identity_confirmed", False))

    def test_a_confirmed_identity_is_never_reset(self):
        inv = self.invocation()
        inv.move()

        inv.move(confirmed=False)

        self.assertTrue(inv.read_mapping()["identity_confirmed"])


class TestConfirmation(ConflictCase):

    def test_a_move_without_confirmation_does_not_confirm(self):
        inv = self.invocation()

        result = inv.move(confirmed=False)

        self.assertEqual(reassign.REASSIGN_MOVED, result)
        mapping = inv.read_mapping()
        self.assertEqual(TO, mapping["agent_instance_id"])
        self.assertFalse(mapping.get("identity_confirmed", False))


if __name__ == "__main__":
    unittest.main()
