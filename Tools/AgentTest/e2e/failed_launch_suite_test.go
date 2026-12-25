package e2e

// Launches that fail: now and then, for a while, and for good. Waits before the
// tries of a block are kept short through the longest wait setting.

import (
	"slices"
	"strings"
	"testing"
	"time"

	"mosaic-agent-test/internal/cli"
	"mosaic-agent-test/internal/savedsuite"
)

const blockedText = "suite blocked:"

func blockFlags(after, tries string) []string {
	return []string{"--block-after", after, "--block-tries", tries, "--block-max-wait", "10ms"}
}

func TestFailedLaunches_OutagesThatEndAreRiddenOut(t *testing.T) {
	bothTests := map[string]int{"first": 2, "second": 2}
	cases := []struct {
		name     string
		fail     []int
		blocked  bool
		launches int
	}{
		{name: "single failures", fail: []int{2, 4}, launches: 6},
		{name: "a short outage", fail: []int{1, 2, 3, 4}, blocked: true, launches: 8},
		{name: "an outage between two tests", fail: []int{3, 4, 5, 6}, blocked: true, launches: 8},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			w := newTestLastingWorld(t, "continuable", continuableSuite, effecterTurn())
			dir := w.plan(t, launchPlan{Fail: c.fail})

			out := w.exec(t, w.runArgs(append(blockFlags("2", "5"), "--max-concurrent-runs", "1")...)...)

			requireAllPassed(t, out, bothTests).runIDs(t)
			if got := strings.Contains(string(out.Stderr), blockedText); got != c.blocked {
				t.Errorf("block shown = %v, want %v\n%s", got, c.blocked, out.Stderr)
			}
			launches := readLaunches(t, dir)
			if len(launches) != c.launches || len(repetitionsOf(launches)) != 4 {
				t.Errorf("launches = %+v, want %d with four that worked", launches, c.launches)
			}
		})
	}
}

func TestFailedLaunches_AnOutageThatDoesNotEndStopsAndCanBeContinued(t *testing.T) {
	w := newTestLastingWorld(t, "continuable", continuableSuite, effecterTurn())
	during := w.plan(t, launchPlan{FailAllFrom: 2})

	out := w.exec(t, w.runArgs(append(blockFlags("2", "3"), "--max-concurrent-runs", "1")...)...)

	if out.ExitCode != cli.ExitUnfinished {
		t.Fatalf("exit %d, want unfinished\n%s", out.ExitCode, out.Stderr)
	}
	// One that works, two that start the block, three tries.
	if launches := readLaunches(t, during); len(launches) != 6 {
		t.Errorf("launches = %+v, want six", launches)
	}
	id := w.saved(t).Header.ID
	for _, text := range []string{outageMessage, "continue " + id} {
		if !strings.Contains(string(out.Stderr), text) {
			t.Errorf("the user is not told %q:\n%s", text, out.Stderr)
		}
	}
	if len(out.Stdout) != 0 {
		t.Errorf("an unfinished suite wrote a report:\n%s", out.Stdout)
	}

	after := w.plan(t, launchPlan{})
	resumed := w.exec(t, "continue", id, "--format", "json", "--no-report")

	requireAllPassed(t, resumed, map[string]int{"first": 2, "second": 2}).runIDs(t)
	if launches := readLaunches(t, after); len(launches) != 3 {
		t.Errorf("launches after continuing = %+v, want the three missing repetitions", launches)
	}
}

func TestFailedLaunches_NoParallelRunBeforeAWarmUpSucceeded(t *testing.T) {
	cases := []struct {
		name    string
		plan    launchPlan
		flags   []string
		blocked bool
		// warmUp is which of the launches that worked must have run alone.
		warmUp int
		// aloneBefore says the launches before that one must have run alone too.
		aloneBefore bool
	}{
		{name: "the first warm-up runs fail", plan: launchPlan{Fail: []int{1, 2}}, aloneBefore: true},
		{
			name: "after a block", plan: launchPlan{Fail: []int{2, 3, 4, 5, 6, 7, 8}},
			flags: blockFlags("3", "15"), blocked: true, warmUp: 1,
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			w := newTestLastingWorld(t, "continuable", continuableSuite, effecterTurn())
			plan := c.plan
			plan.Hold = 400 * time.Millisecond
			dir := w.plan(t, plan)

			args := w.runArgs("--tests", "first", "--repetitions", "6", "--max-concurrent-runs", "3")
			out := w.exec(t, append(args, c.flags...)...)

			requireAllPassed(t, out, map[string]int{"first": 6}).runIDs(t)
			if got := strings.Contains(string(out.Stderr), blockedText); got != c.blocked {
				t.Errorf("block shown = %v, want %v\n%s", got, c.blocked, out.Stderr)
			}
			launches := readLaunches(t, dir)
			worked := 0
			for i, l := range launches {
				warmUp := l.ok && worked == c.warmUp
				if warmUp || c.aloneBefore {
					requireAlone(t, launches, i)
				}
				if !l.ok {
					continue
				}
				if warmUp {
					requireSomeOverlap(t, launches, i+1)
					return
				}
				worked++
			}
			t.Fatalf("no warm-up run among the launches %+v", launches)
		})
	}
}

func TestContinuedSuite_NoRunReusesTheRunIDOfAnEarlierSession(t *testing.T) {
	w := newTestLastingWorld(t, "continuable", continuableSuite, effecterTurn())
	w.SameSecond = true
	w.plan(t, launchPlan{FailAllFrom: 1})
	w.exec(t, w.runArgs(append(blockFlags("1", "1"), "--max-concurrent-runs", "1")...)...)
	id := w.saved(t).Header.ID
	earlier, err := savedsuite.NewStore(w.Store).Outputs(id)
	if err != nil || len(earlier) == 0 {
		t.Fatalf("kept output of the failed launches = %v, %v", earlier, err)
	}

	w.plan(t, launchPlan{})
	out := w.exec(t, "continue", id, "--format", "json", "--no-report")

	reported := requireAllPassed(t, out, map[string]int{"first": 2, "second": 2}).runIDs(t)
	for _, output := range earlier {
		if slices.Contains(reported[output.Key.TestName], output.Key.RunID) {
			t.Errorf("run ID %s was used again after continuing", output.Key.RunID)
		}
	}
}
