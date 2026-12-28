"""Reassignment next to writers and other reassignments in parallel processes."""

import pathlib
import sys
import unittest

sys.path.insert(0, str(pathlib.Path(__file__).resolve().parent))

from reassign_process_support import Actors
from reassign_support import (
    AGENT_ID, FROM, PLACEHOLDER, RUN_ID, TO, ReassignCase, decode, folders, read_lines,
    reassign)

_WRITERS = 3
_EVENTS_EACH = 40


class TestWritersDuringAMove(ReassignCase):

    def test_no_event_is_lost_or_left_under_an_old_id(self):
        inv = self.invocation()
        actors = Actors(self, self.workspace, RUN_ID)
        names = [f"w{i}" for i in range(_WRITERS)]
        for name in names:
            actors.start(name, "write", AGENT_ID, _EVENTS_EACH)
        actors.start("mover", "move", AGENT_ID, FROM, TO, PLACEHOLDER, "worker#9")

        actors.go()
        always_held = [actors.result(name) for name in names]
        moves = actors.result("mover")

        self.assertEqual([True] * _WRITERS, always_held)
        self.assertEqual([reassign.REASSIGN_MOVED] * 3, moves)
        self.assertEqual(["worker#9"], folders(inv.paths))
        events = [decode(ln) for ln in read_lines(inv.events_path("worker#9"))]
        markers = [e["marker"] for e in events
                   if isinstance(e, dict) and e.get("event") == "marker"]
        expected = [f"{n}-{i}" for n in names for i in range(_EVENTS_EACH)]
        self.assertEqual(sorted(expected), sorted(markers))


class TestTwoAgentsClaimingOneId(ReassignCase):

    def test_exactly_one_gets_it_and_the_other_keeps_its_log(self):
        first = self.invocation()
        second = self.invocation(agent_id="agent-b2", instance="worker#5")
        actors = Actors(self, self.workspace, RUN_ID)
        actors.start("one", "move", AGENT_ID, FROM, TO)
        actors.start("two", "move", "agent-b2", "worker#5", TO)

        actors.go()
        results = actors.result("one") + actors.result("two")

        self.assertEqual(sorted([reassign.REASSIGN_MOVED, reassign.REASSIGN_CONFLICT]),
                         sorted(results))
        loser, kept = ((first, FROM) if results[0] == reassign.REASSIGN_CONFLICT
                       else (second, "worker#5"))
        self.assertEqual(loser.lines, read_lines(loser.events_path(kept)))
        self.assertEqual(sorted([TO, kept]), folders(first.paths))


if __name__ == "__main__":
    unittest.main()
