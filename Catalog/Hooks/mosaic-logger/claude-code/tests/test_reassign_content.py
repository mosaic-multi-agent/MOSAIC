"""Content of an invocation's log after it was moved to another agent_instance_id."""

import json
import pathlib
import sys
import unittest

sys.path.insert(0, str(pathlib.Path(__file__).resolve().parent))

from reassign_support import (
    AGENT_ID, FROM, NEW_CALL, NEW_PROMPT, OLD_PROMPT, PLACEHOLDER, RESPONSE, RUN_ID, TO,
    ReassignCase, artifacts, decode, folders, read_lines, read_text, reassign, runstate,
    snapshot)

import mosaic_logger


class TestMoveToTheDispatchId(ReassignCase):

    def test_the_whole_log_reads_as_if_it_had_been_logged_under_the_final_id(self):
        inv = self.invocation()

        result = inv.move()

        self.assertEqual(reassign.REASSIGN_MOVED, result)
        self.assert_moved(inv)

    def test_a_start_without_a_prompt_gains_the_prompt_in_all_three_places(self):
        inv = self.invocation(prompt=None)

        result = inv.move()

        self.assertEqual(reassign.REASSIGN_MOVED, result)
        self.assert_moved(inv)

    def test_the_completion_claim_is_left_as_it_was(self):
        inv = self.invocation()
        claim = inv.paths.completion_claim_entry(RUN_ID, AGENT_ID)
        before = claim.read_bytes()

        result = inv.move()

        self.assertEqual(reassign.REASSIGN_MOVED, result)
        self.assertEqual([TO], folders(inv.paths))
        self.assertEqual(before, claim.read_bytes())

    def test_the_agent_resolves_to_the_final_id_afterwards(self):
        inv = self.invocation()

        inv.move()

        self.assertEqual((TO, True),
                         runstate.resolve_invocation(inv.paths, RUN_ID, AGENT_ID))

    def test_a_later_hook_event_of_the_agent_reaches_the_final_folder(self):
        inv = self.invocation()
        inv.move()
        before = len(read_lines(inv.events_path(TO)))

        mosaic_logger.dispatch(json.dumps({
            "hook_event_name": "PreToolUse", "session_id": "reassign-session",
            "agent_id": AGENT_ID, "agent_type": "worker", "tool_name": "Read",
            "tool_use_id": "toolu_later", "tool_input": {"file_path": "a.txt"}}))

        self.assertEqual([TO], folders(inv.paths))
        later = [decode(ln) for ln in read_lines(inv.events_path(TO))][before:]
        self.assertEqual(["tool_call_start"], [e["event"] for e in later])


class TestMoveToAPlaceholderId(ReassignCase):

    def test_without_a_prompt_the_earlier_prompt_is_gone_everywhere(self):
        inv = self.invocation()

        result = inv.move(to=PLACEHOLDER, prompt=None, call_id=None)

        self.assertEqual(reassign.REASSIGN_MOVED, result)
        self.assert_moved(inv, to=PLACEHOLDER, prompt=None, call_id=None)
        text = read_text(inv.paths.invocation_input(RUN_ID, PLACEHOLDER))
        self.assertNotIn("old task", text)
        events = [decode(ln) for ln in read_lines(inv.events_path(PLACEHOLDER))]
        self.assertEqual([], [e for e in events if isinstance(e, dict)
                              and OLD_PROMPT in (e.get("prompt"), e.get("content"))])

    def test_with_the_agents_own_prompt_that_prompt_is_carried(self):
        inv = self.invocation()

        inv.move(to=PLACEHOLDER, prompt=NEW_PROMPT, call_id=None)

        self.assert_moved(inv, to=PLACEHOLDER, prompt=NEW_PROMPT, call_id=None)


class TestOnlyExistingFilesAreCreated(ReassignCase):

    def test_a_log_with_only_events_gains_no_output_or_transcript_files(self):
        inv = self.invocation(prompt=None, with_input=False, with_output=False,
                              with_raw=False, with_usage=False, with_claim=False)

        result = inv.move(prompt=None, call_id=None)

        self.assertEqual(reassign.REASSIGN_MOVED, result)
        self.assertEqual(["03_events.jsonl"], sorted(
            p.name for p in inv.paths.invocation_dir(RUN_ID, TO).iterdir()
            if not p.name.endswith(".lock")))
        self.assertFalse(inv.paths.usage_state_dir(RUN_ID).exists()
                         and list(inv.paths.usage_state_dir(RUN_ID).glob("*.json")))
        self.assertFalse(inv.paths.completion_claim_entry(RUN_ID, AGENT_ID).exists())

    def test_a_given_prompt_creates_the_input_file_of_a_started_invocation(self):
        inv = self.invocation(prompt=None, with_input=False)

        inv.move()

        text = read_text(inv.paths.invocation_input(RUN_ID, TO))
        self.assertIn(f"# Invocation Input: {TO}\n", text)
        self.assertIn(f"| Agent Instance ID | {TO} |", text)
        self.assertTrue(text.endswith("\n## Prompt\n\n" + NEW_PROMPT + "\n"))

    def test_a_mapped_agent_without_a_folder_is_renamed_and_gains_no_files(self):
        runstate.put_agent_mapping(self.paths, RUN_ID, AGENT_ID, FROM, "worker")
        map_entry = self.paths.agent_map_entry(RUN_ID, AGENT_ID)

        result = reassign.reassign_invocation(
            self.paths, RUN_ID, AGENT_ID, FROM, TO, prompt=NEW_PROMPT,
            dispatch_call_id=NEW_CALL, confirmed=True)

        self.assertEqual(reassign.REASSIGN_MOVED, result)
        mapping = json.loads(map_entry.read_text("utf-8"))
        self.assertEqual((TO, NEW_CALL, True),
                         (mapping["agent_instance_id"], mapping.get("dispatch_call_id"),
                          mapping.get("identity_confirmed")))
        self.assertEqual([".agent-map/" + map_entry.name], list(snapshot(self.paths)))

    def test_a_missing_invocation_start_is_not_invented(self):
        inv = self.invocation(prompt=None, with_start=False, with_input=False)

        result = inv.move(prompt=None, call_id=None)

        self.assertEqual(reassign.REASSIGN_MOVED, result)
        events = [decode(ln) for ln in read_lines(inv.events_path(TO))]
        self.assertNotIn("invocation_start",
                         [e["event"] for e in events if isinstance(e, dict)])
        self.assertEqual(len(inv.lines), len(events))
        self.assertFalse(inv.paths.invocation_input(RUN_ID, TO).exists())


class TestOutputKeepsItsText(ReassignCase):

    def test_only_the_heading_and_the_id_row_change_in_the_output(self):
        inv = self.invocation()
        before = read_text(inv.paths.invocation_output(RUN_ID, FROM))

        inv.move()

        expected = before.replace(f"# Invocation Output: {FROM}\n",
                                  f"# Invocation Output: {TO}\n", 1)
        expected = expected.replace(f"| Agent Instance ID | {FROM} |\n",
                                    f"| Agent Instance ID | {TO} |\n", 1)
        self.assertEqual(expected, read_text(inv.paths.invocation_output(RUN_ID, TO)))
        self.assertIn(RESPONSE, expected)


if __name__ == "__main__":
    unittest.main()
