package opencodev2_test

// The idle hold: while a reply of a session is outstanding the session must not
// end, or a headless run exits and loses the reply. The hold ends with each
// delivery and when the run is stopped.

import "testing"

func TestPluginRuns_IdleSessionWithNothingOutstandingIsNotHeld(t *testing.T) {
	t.Parallel()
	out := runPlugin(t, accepting(idle("i", "ses_p"), waitIdle("i", 3000)))

	if !out.Steps[1].Resolved {
		t.Errorf("a session with no outstanding reply was held")
	}
}

func TestPluginRuns_IdleIsHeldUntilTheReplyIsDelivered(t *testing.T) {
	t.Parallel()
	out := runPlugin(t, accepting(
		dispatch("a", "call_1", taskInput("worker", "d")),
		idle("i", "ses_p"), waitIdle("i", 1500),
		release("call_1", "done", 0),
		waitIdle("i", 15000),
	))

	startedSession(t, out, "a")
	if out.Steps[2].Resolved {
		t.Errorf("the session went idle while its reply was outstanding")
	}
	last := out.Steps[4]
	if !last.Resolved || last.Deliveries != 1 {
		t.Errorf("after release: hold ended = %v with %d deliveries, want ended with 1", last.Resolved, last.Deliveries)
	}
}

func TestPluginRuns_HoldEndsWithEachDeliveryAndStartsAgainForTheRest(t *testing.T) {
	t.Parallel()
	out := runPlugin(t, accepting(
		dispatch("a", "call_1", taskInput("worker", "d")),
		dispatch("b", "call_2", taskInput("checker", "d")),
		idle("first", "ses_p"),
		release("call_2", "two", 0),
		waitIdle("first", 15000),
		idle("second", "ses_p"), waitIdle("second", 1500),
		release("call_1", "one", 0),
		waitIdle("second", 15000),
	))

	if first := out.Steps[4]; !first.Resolved || first.Deliveries != 1 {
		t.Errorf("first hold: ended = %v with %d deliveries, want ended with 1", first.Resolved, first.Deliveries)
	}
	if out.Steps[6].Resolved {
		t.Errorf("the session went idle while one reply was still outstanding")
	}
	if last := out.Steps[8]; !last.Resolved || last.Deliveries != 2 {
		t.Errorf("second hold: ended = %v with %d deliveries, want ended with 2", last.Resolved, last.Deliveries)
	}
}

func TestPluginRuns_AnotherSessionIsNotHeld(t *testing.T) {
	t.Parallel()
	out := runPlugin(t, accepting(
		dispatch("a", "call_1", taskInput("worker", "d")),
		idle("other", "ses_other"), waitIdle("other", 3000),
	))

	startedSession(t, out, "a")
	if !out.Steps[2].Resolved {
		t.Errorf("a session without outstanding replies was held by another session's dispatch")
	}
}

// Long timers are shortened to 4 s, so a limit on the total waiting time would
// show as an early delivery or an early end of the hold.
func TestPluginRuns_ALongHoldIsNotGivenUp(t *testing.T) {
	t.Parallel()
	run := accepting(
		dispatch("a", "call_1", taskInput("worker", "d")),
		idle("i", "ses_p"), waitIdle("i", 7000),
		release("call_1", "late reply", 0),
		waitIdle("i", 15000),
	)
	run.Scenario.ClampMS = 4000
	out := runPlugin(t, run)

	session := startedSession(t, out, "a")
	if out.Steps[2].Resolved || out.Steps[2].Deliveries != 0 {
		t.Fatalf("the hold was given up: ended = %v, deliveries = %d", out.Steps[2].Resolved, out.Steps[2].Deliveries)
	}
	if len(out.Deliveries) != 1 {
		t.Fatalf("deliveries = %d, want 1", len(out.Deliveries))
	}
	assertDelivery(t, out.Deliveries[0], session, "worker", "d", "late reply")
	// Calls start at most 500 ms apart, which is 14 in 7 s; the margin is for
	// process start-up. The count at the end of the hold includes the pre call.
	if n := out.Steps[2].Calls - 1; n < 8 {
		t.Errorf("release calls during a 7 s hold = %d, want at least 8 short calls", n)
	}
}

func TestPluginRuns_StoppingTheRunEndsTheHoldAndTheWaiting(t *testing.T) {
	t.Parallel()
	out := runPlugin(t, accepting(
		dispatch("a", "call_1", taskInput("worker", "d")),
		idle("i", "ses_p"), waitIdle("i", 1000),
		pluginStep{Kind: "cleanup"},
		waitIdle("i", 5000),
		pause(1000),
		pause(1500),
	))

	startedSession(t, out, "a")
	if out.Steps[2].Resolved {
		t.Errorf("the session went idle before the run was stopped")
	}
	if !out.Steps[4].Resolved {
		t.Errorf("the hold did not end when the run was stopped")
	}
	if before, after := out.Steps[5].Calls, out.Steps[6].Calls; after != before {
		t.Errorf("release calls went on after the stop: %d then %d", before, after)
	}
}
