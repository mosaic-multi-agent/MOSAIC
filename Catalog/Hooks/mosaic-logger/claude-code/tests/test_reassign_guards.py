"""The invocation and assignment guards shared by writers and reassignment."""

import contextlib
import os
import pathlib
import sys
import threading
import time
import unittest

sys.path.insert(0, str(pathlib.Path(__file__).resolve().parent))

from reassign_process_support import Actors
from reassign_support import (
    AGENT_ID, FROM, RUN_ID, TO, ReassignCase, decode, folders, read_lines, reassign,
    snapshot)

_PROMPTLY = 5.0
_GIVE_UP = 20.0


def invocation_guard(paths, agent_id=AGENT_ID):
    return reassign.holding_invocation(paths, RUN_ID, agent_id)


def assignment_guard(paths):
    return reassign.holding_assignments(paths, RUN_ID)


class TestAcquireAndRelease(ReassignCase):

    def assert_held_promptly(self, guard):
        started = time.monotonic()
        with guard as held:
            self.assertTrue(held)
        self.assertLess(time.monotonic() - started, _PROMPTLY)

    def test_each_guard_is_free_again_after_the_block(self):
        for factory in (invocation_guard, assignment_guard):
            with self.subTest(guard=factory.__name__):
                self.assert_held_promptly(factory(self.paths))
                self.assert_held_promptly(factory(self.paths))

    def test_each_guard_is_released_when_the_block_raises(self):
        for factory in (invocation_guard, assignment_guard):
            with self.subTest(guard=factory.__name__):
                with self.assertRaises(KeyError):
                    with factory(self.paths):
                        raise KeyError("boom")
                self.assert_held_promptly(factory(self.paths))

    def test_assignments_can_be_taken_inside_an_invocation_guard(self):
        with invocation_guard(self.paths) as outer:
            self.assertTrue(outer)
            self.assert_held_promptly(assignment_guard(self.paths))

    def test_another_agents_guard_does_not_block(self):
        actors = Actors(self, self.workspace, RUN_ID)
        actors.start("holder", "hold", "agent-b2")
        actors.go()
        actors.await_held("holder")

        self.assert_held_promptly(invocation_guard(self.paths))

        actors.signal("release-holder")
        self.assertTrue(actors.result("holder"))


@contextlib.contextmanager
def kept_fresh(root):
    """Touch every lock file below `root` about once a second, so none becomes stale."""
    stop = threading.Event()

    def touch():
        while not stop.wait(1.0):
            try:
                for lock in root.rglob("*.lock"):
                    with contextlib.suppress(OSError):
                        os.utime(lock)
            except OSError:
                pass

    thread = threading.Thread(target=touch, daemon=True)
    thread.start()
    try:
        yield
    finally:
        stop.set()
        thread.join(_PROMPTLY)


def timed(action):
    started = time.monotonic()
    value = action()
    return value, time.monotonic() - started


class HolderCase(ReassignCase):

    def run_in_thread(self, action):
        outcome = []
        thread = threading.Thread(target=lambda: outcome.append(action()), daemon=True)
        thread.start()
        return thread, outcome

    def held_by_another_process(self, agent_id, *claim):
        actors = Actors(self, self.workspace, RUN_ID)
        actors.start("holder", "hold", agent_id, *claim)
        actors.go()
        actors.await_held("holder")
        return actors

    @staticmethod
    def release(actors):
        actors.signal("release-holder")
        actors.result("holder")
        for flag in actors.control.iterdir():
            flag.unlink()


class TestAHolderBlocksOthers(HolderCase):

    def test_a_second_process_waits_for_the_same_guard(self):
        for agent_id, factory in ((AGENT_ID, invocation_guard), ("", assignment_guard)):
            with self.subTest(guard=factory.__name__):
                actors = self.held_by_another_process(agent_id)

                def acquire():
                    with factory(self.paths) as held:
                        return held

                thread, outcome = self.run_in_thread(acquire)
                thread.join(1.0)
                self.assertEqual([], outcome)
                actors.signal("release-holder")
                thread.join(_PROMPTLY)
                self.assertEqual([True], outcome)
                actors.result("holder")
                for flag in actors.control.iterdir():
                    flag.unlink()

    def test_a_move_waits_and_takes_the_holders_event_along(self):
        inv = self.invocation()
        actors = self.held_by_another_process(AGENT_ID)

        thread, outcome = self.run_in_thread(inv.move)
        thread.join(1.0)
        self.assertEqual([], outcome)
        self.assertEqual([FROM], folders(inv.paths))
        actors.signal("release-holder")
        thread.join(_PROMPTLY)
        actors.result("holder")

        self.assertEqual([reassign.REASSIGN_MOVED], outcome)
        self.assertEqual([TO], folders(inv.paths))
        last = decode(read_lines(inv.events_path(TO))[-1])
        self.assertEqual(("holder", TO), (last["marker"], last["agent_instance_id"]))

    def test_a_move_waits_for_the_assignment_guard(self):
        inv = self.invocation()
        actors = self.held_by_another_process("")

        thread, outcome = self.run_in_thread(inv.move)
        thread.join(1.0)
        self.assertEqual([], outcome)
        self.assertEqual(inv.mapping, inv.read_mapping())
        actors.signal("release-holder")
        thread.join(_PROMPTLY)
        actors.result("holder")

        self.assertEqual([reassign.REASSIGN_MOVED], outcome)

    def test_a_target_claimed_while_the_move_waits_is_a_conflict(self):
        inv = self.invocation()
        actors = self.held_by_another_process("", "agent-b2", TO)
        before = snapshot(self.paths)

        thread, outcome = self.run_in_thread(inv.move)
        thread.join(1.0)
        self.assertEqual([], outcome)
        actors.signal("release-holder")
        thread.join(_PROMPTLY)
        actors.result("holder")

        self.assertEqual([reassign.REASSIGN_CONFLICT], outcome)
        after = snapshot(self.paths)
        claimed = ".agent-map/" + self.paths.agent_map_entry(RUN_ID, "agent-b2").name
        self.assertIn(claimed, after)
        del after[claimed]
        self.assertEqual(before, after)
        self.assertEqual([FROM], folders(inv.paths))


class TestAGuardThatStaysHeld(HolderCase):

    def test_waiting_ends_without_the_guard_and_the_move_fails(self):
        inv = self.invocation()

        def acquire(factory):
            with factory(self.paths) as held:
                return held

        for agent_id, factory in ((AGENT_ID, invocation_guard), ("", assignment_guard)):
            with self.subTest(guard=factory.__name__):
                actors = self.held_by_another_process(agent_id)
                before = snapshot(self.paths)

                with kept_fresh(self.paths.run_root(RUN_ID)):
                    waiter, waited = self.run_in_thread(
                        lambda: timed(lambda: acquire(factory)))
                    mover, moved = self.run_in_thread(lambda: timed(inv.move))
                    waiter.join(_GIVE_UP)
                    mover.join(_GIVE_UP)

                self.assert_gave_up(False, waited)
                self.assert_gave_up(reassign.REASSIGN_FAILED, moved)
                self.assertEqual(before, snapshot(self.paths))
                self.assertEqual(inv.mapping, inv.read_mapping())
                self.release(actors)

    def assert_gave_up(self, expected, outcome):
        self.assertEqual(1, len(outcome), "still waiting")
        value, elapsed = outcome[0]
        self.assertEqual(expected, value)
        self.assertGreater(elapsed, 10.0)
        # At most 15 s, with a margin for a loaded machine.
        self.assertLess(elapsed, 17.0)


class TestADeadHolder(ReassignCase):

    def test_its_guards_become_available_again(self):
        inv = self.invocation()
        actors = Actors(self, self.workspace, RUN_ID)
        actors.start("dead", "die", AGENT_ID)
        actors.go()
        self.assertEqual([True, True], actors.result("dead"))
        started = time.monotonic()

        result = inv.move()

        self.assertEqual(reassign.REASSIGN_MOVED, result)
        # Two guards, each at most 15 s.
        self.assertLess(time.monotonic() - started, 32.0)


if __name__ == "__main__":
    unittest.main()
