package savedsuite_test

import (
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"mosaic-agent-test/internal/domain"
	"mosaic-agent-test/internal/savedsuite"
	"mosaic-agent-test/internal/suitecheck"
)

// restartPlans returns the restarted plans of one of the two states the helper
// alternates between. alpha and gamma are restarted together, beta never.
func restartPlans(state string) []savedsuite.TestPlan {
	alpha, gamma := newTestPlan("alpha", 1), newTestPlan("gamma", 1)
	alpha.Fingerprint, gamma.Fingerprint = "fp-alpha-"+state, "fp-gamma-"+state
	return []savedsuite.TestPlan{alpha, gamma}
}

func restartSubject(state string) suitecheck.Subject {
	return suitecheck.Subject{
		Agents:    map[string]string{"writer": "agent-fp-" + state},
		Model:     "model-a",
		HarnessID: "harness-a",
	}
}

// restartRepetition is a repetition that tells under which state it was saved.
func restartRepetition(testID, state string) domain.RepetitionResult {
	r := newTestRepetition(testID, 1)
	r.Attempts[0].SubjectVersion = state
	return r
}

func otherState(state string) string {
	if state == "a" {
		return "b"
	}
	return "a"
}

// runRestartHelper reports "ready <id>", then keeps filling the restarted tests
// and restarting them into the other state, until it is killed. It reports
// "filled <state>" and "restarted <state>" after the calls have returned.
func runRestartHelper(t *testing.T, store *savedsuite.Store) {
	header := newTestHeader(append(restartPlans("a"), newTestPlan("beta", 1))...)
	header.Subject = restartSubject("a")
	handle, id := newTestSuite(t, store, header)
	saveRepetitions(t, handle, newTestRepetition("beta", 1))
	fmt.Println("ready " + id)

	for state := "a"; ; state = otherState(state) {
		saveRepetitions(t, handle, restartRepetition("alpha", state), restartRepetition("gamma", state))
		fmt.Println("filled " + state)
		next := otherState(state)
		if err := handle.RestartTests(restartPlans(next), restartSubject(next)); err != nil {
			t.Fatalf("RestartTests: %v", err)
		}
		fmt.Println("restarted " + next)
	}
}

// consistentState describes a saved suite by everything a restart changes.
type consistentState struct {
	State       string   // state of the plans
	Repetitions []string // "test/state", sorted; beta has no state
}

// allowedStates lists what may be on disk when lastReport is the last line the
// helper wrote before it was killed.
func allowedStates(t *testing.T, lastReport string) []consistentState {
	t.Helper()
	event, state, _ := strings.Cut(lastReport, " ")
	switch event {
	case "filled": // the old state in full, or the new one
		return []consistentState{
			{state, []string{"alpha/" + state, "beta/", "gamma/" + state}},
			{otherState(state), []string{"beta/"}},
		}
	case "restarted": // the new state, while it is being filled
		return []consistentState{
			{state, []string{"beta/"}},
			{state, []string{"alpha/" + state, "beta/"}},
			{state, []string{"alpha/" + state, "beta/", "gamma/" + state}},
		}
	}
	t.Fatalf("unexpected last line of the helper: %q", lastReport)
	return nil
}

// stateOf checks that plans and subject belong to the same state and returns it
// together with the saved repetitions.
func stateOf(t *testing.T, s savedsuite.Suite) consistentState {
	t.Helper()
	for _, state := range []string{"a", "b"} {
		plans := append(restartPlans(state), newTestPlan("beta", 1))
		if !reflect.DeepEqual(s.Header.Tests, plans) {
			continue
		}
		if !reflect.DeepEqual(s.Header.Subject, restartSubject(state)) {
			t.Fatalf("plans of state %s with subject %+v", state, s.Header.Subject)
		}
		reps := []string{}
		for _, r := range s.Repetitions {
			reps = append(reps, r.TestID+"/"+r.Attempts[0].SubjectVersion)
		}
		slices.Sort(reps)
		return consistentState{state, reps}
	}
	t.Fatalf("plans belong to neither state: %+v", s.Header.Tests)
	return consistentState{}
}

func TestKillingARestartingProcessLeavesTheOldOrTheNewState(t *testing.T) {
	const rounds = 20
	for round := range rounds {
		store, root := newTestStore(t)
		h := startHelper(t, "restart", root)
		h.await(t, "restarted ")
		// Vary the moment of the kill from round to round.
		time.Sleep(time.Duration(round) * 1300 * time.Microsecond)
		last := h.killAndReadLast()

		got := stateOf(t, loadSuite(t, store, h.id))

		allowed := allowedStates(t, last)
		if !slices.ContainsFunc(allowed, func(want consistentState) bool { return reflect.DeepEqual(got, want) }) {
			t.Fatalf("round %d, killed after %q: state = %+v, want one of %+v", round, last, got, allowed)
		}
	}
}
