"""Resolving an agent to its dispatch through the harness link file.

Claude Code writes <session transcript minus .jsonl>/subagents/agent-<id>.meta.json,
whose toolUseId names the 'Agent' call that started the agent. The file is a harness
internal: any content is tolerated, nothing raises and nothing is guessed. A link
that cannot be read and a link to a call that was never captured are different
outcomes.
"""

import os
import sys
import unittest

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))

from correlation_support import (
    RUN_ID, SESSION_ID, LinkCase, pre_dispatch_payload, remove_long_tree,
    write_agent_meta, write_long_path,
)

import mosaic_logger_dispatch_link as dispatch_link

_TYPE = "test-writer"


class CapturedLinkTest(LinkCase):

    def test_each_agent_resolves_to_the_dispatch_its_link_names(self):
        self.capture(*[pre_dispatch_payload(f"test-writer#{n}", _TYPE, f"toolu_{n}")
                       for n in (1, 2, 3)])
        for agent, call in (("a", "toolu_3"), ("b", "toolu_1"), ("c", "toolu_2")):
            self.link(agent, call)

        found = [self.lookup(agent).dispatch.agent_instance_id for agent in "abc"]

        self.assertEqual(found, ["test-writer#3", "test-writer#1", "test-writer#2"])

    def test_additional_fields_in_the_link_file_are_ignored(self):
        self.record("toolu_1", "test-writer#1")
        self.link("a1", "toolu_1", agentType=_TYPE, description="x", extra={"a": [1]})

        found = self.lookup("a1")

        self.assertEqual(found.status, dispatch_link.LINK_CAPTURED)

    def test_link_that_appears_later_is_picked_up(self):
        self.record("toolu_1", "test-writer#1")

        before = self.lookup("a1")
        self.link("a1", "toolu_1")
        after = self.lookup("a1")

        self.assertEqual((before.status, after.status),
                         (dispatch_link.LINK_UNREADABLE, dispatch_link.LINK_CAPTURED))

    def test_damaged_store_lines_do_not_hide_other_dispatches(self):
        self.record("toolu_1", "test-writer#1")
        with open(self.calls_file(), "ab") as handle:
            handle.write(b'not json\n[1, 2]\n{"call_id": "toolu_x"\n\xff\xfe\n{}\n\n')
        self.record("toolu_2", "test-writer#2")
        self.link("a1", "toolu_1")
        self.link("a2", "toolu_2")

        found = [self.lookup(a).dispatch.agent_instance_id for a in ("a1", "a2")]

        self.assertEqual(found, ["test-writer#1", "test-writer#2"])

    def test_link_file_beyond_260_characters_is_read(self):
        top = self.session_path.parent / ("d" * 50)
        deep = top.joinpath(*["d" * 50] * 4) / "sess.jsonl"
        # The temporary folder cannot be removed while it holds paths this long.
        self.addCleanup(remove_long_tree, top)
        meta = write_agent_meta(deep, "a1", "toolu_1")
        self.record("toolu_1", "test-writer#1")

        found = dispatch_link.lookup_dispatch(self.paths, SESSION_ID, str(deep), "a1")

        self.assertGreater(len(str(meta)), 260)
        self.assertEqual(found.status, dispatch_link.LINK_CAPTURED)


class UncapturedLinkTest(LinkCase):

    def test_link_to_an_unknown_call_names_the_call_without_a_dispatch(self):
        self.record("toolu_1", "test-writer#1")
        self.link("a1", "toolu_missed")

        found = self.lookup("a1")

        self.assertEqual(tuple(found),
                         (dispatch_link.LINK_UNCAPTURED, "toolu_missed", None))

    def test_session_without_any_record_is_uncaptured(self):
        self.link("a1", "toolu_missed")

        found = self.lookup("a1")

        self.assertEqual(tuple(found),
                         (dispatch_link.LINK_UNCAPTURED, "toolu_missed", None))


    def test_store_line_without_a_usable_instance_id_is_not_captured(self):
        self.record("toolu_1", "test-writer#1")
        with open(self.calls_file(), "ab") as handle:
            handle.write(b'{"call_id": "toolu_absent", "run_id": null}\n'
                         b'{"call_id": "toolu_null", "agent_instance_id": null}\n'
                         b'{"call_id": "toolu_empty", "agent_instance_id": ""}\n'
                         b'{"call_id": "toolu_number", "agent_instance_id": 7}\n')
        for name in ("absent", "null", "empty", "number"):
            with self.subTest(name):
                self.link(name, f"toolu_{name}")

                found = self.lookup(name)

                self.assertEqual(tuple(found),
                                 (dispatch_link.LINK_UNCAPTURED, f"toolu_{name}", None))


class MissingSessionTest(LinkCase):

    def test_missing_session_id_records_and_looks_up_without_raising(self):
        stored = self.record("toolu_1", "test-writer#1", session_id=None)
        self.link("a1", "toolu_1")

        found = self.lookup("a1", session_id=None)

        self.assertIsInstance(stored, bool)
        self.assertEqual(found.status, dispatch_link.LINK_CAPTURED if stored
                         else dispatch_link.LINK_UNCAPTURED)


class UnreadableLinkTest(LinkCase):

    def setUp(self):
        super().setUp()
        self.record("toolu_1", "test-writer#1", run_id=RUN_ID)

    def _assert_unreadable(self, found):
        self.assertEqual(tuple(found), (dispatch_link.LINK_UNREADABLE, None, None))

    def test_missing_link_file(self):
        self._assert_unreadable(self.lookup("a1"))

    def test_malformed_or_incomplete_link_file(self):
        cases = {
            "empty file": b"",
            "truncated": b'{"toolUseId": "toolu_1',
            "not json": b"toolu_1",
            "invalid utf-8": b"\xff\xfe\x00",
            "array": b'["toolu_1"]',
            "string": b'"toolu_1"',
            "null": b"null",
            "no toolUseId": b'{"agentType": "test-writer"}',
            "null toolUseId": b'{"toolUseId": null}',
            "numeric toolUseId": b'{"toolUseId": 7}',
            "object toolUseId": b'{"toolUseId": {"id": "toolu_1"}}',
            "empty toolUseId": b'{"toolUseId": ""}',
        }
        for name, content in cases.items():
            with self.subTest(name):
                write_long_path(self.link("a1", "toolu_1"), content)

                self._assert_unreadable(self.lookup("a1"))

    def test_link_path_that_is_a_folder(self):
        path = self.link("a1", "toolu_1")
        path.unlink()
        path.mkdir()

        self._assert_unreadable(self.lookup("a1"))

    def test_link_path_that_cannot_be_derived(self):
        self.link("a1", "toolu_1")
        session = str(self.session_path)
        cases = [(None, "a1"), ("", "a1"), (session[:-len(".jsonl")], "a1"),
                 (7, "a1"), (session, None), (session, "")]
        for transcript_path, agent_id in cases:
            with self.subTest(transcript_path=transcript_path, agent_id=agent_id):
                found = dispatch_link.lookup_dispatch(
                    self.paths, SESSION_ID, transcript_path, agent_id)

                self._assert_unreadable(found)

    def test_store_that_cannot_be_read_is_not_reported_as_never_captured(self):
        self.link("a1", "toolu_1")
        self.calls_file().unlink()
        self.calls_file().mkdir()

        found = self.lookup("a1")

        self.assertEqual(tuple(found), (dispatch_link.LINK_UNREADABLE, "toolu_1", None))


if __name__ == "__main__":
    unittest.main()
