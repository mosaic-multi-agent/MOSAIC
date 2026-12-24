package intercept_test

// Direct delivery with stop_after_invocations N: the run stops when dispatches
// 1 to N have all finished, in whatever order.

import (
	"strings"
	"testing"

	"mosaic-agent-test/internal/domain"
	"mosaic-agent-test/internal/intercept"
)

// finishStep is one call of a session, named for failure messages.
type finishStep struct {
	name string
	run  func() intercept.Decision
}

// assertStopsOnLast runs the steps in order and requires that only the last one
// stops the run.
func assertStopsOnLast(t *testing.T, s *directSession, steps []finishStep) intercept.Decision {
	t.Helper()
	var last intercept.Decision
	for i, step := range steps {
		last = step.run()
		if i < len(steps)-1 && last.TerminateSubject {
			t.Fatalf("%s stopped the run with dispatches still unfinished", step.name)
		}
	}
	if !last.TerminateSubject {
		t.Errorf("%s completed the set but did not stop the run", steps[len(steps)-1].name)
	}
	assertStoppedOnce(t, s)
	return last
}

func releaseStep(s *directSession, token string) finishStep {
	return finishStep{name: "release " + token, run: func() intercept.Decision {
		s.t.Helper()
		return s.release(token)
	}}
}

func failStep(s *directSession, token string) finishStep {
	return finishStep{name: "failure " + token, run: func() intercept.Decision {
		s.t.Helper()
		return s.fail(token)
	}}
}

func permutationsOfThree() [][]string {
	return [][]string{
		{"a", "b", "c"}, {"a", "c", "b"}, {"b", "a", "c"},
		{"b", "c", "a"}, {"c", "a", "b"}, {"c", "b", "a"},
	}
}

func TestDirect_EarlyStop_BurstStopsOnItsLastMemberInEveryOrder(t *testing.T) {
	for _, order := range permutationsOfThree() {
		t.Run(strings.Join(order, ""), func(t *testing.T) {
			s := stopSession(t, 3)
			var steps []finishStep
			for _, token := range order {
				steps = append(steps, releaseStep(s, token))
			}

			last := assertStopsOnLast(t, s, steps)

			if last.Outcome.Kind != domain.OutcomeDeliver {
				t.Errorf("completing call outcome = %q, want the reply to be delivered", last.Outcome.Kind)
			}
		})
	}
}

func TestDirect_EarlyStop_HarnessFailuresCountAsFinished(t *testing.T) {
	s := stopSession(t, 3)

	assertStopsOnLast(t, s, []finishStep{failStep(s, "c"), releaseStep(s, "b"), failStep(s, "a")})
}

func TestDirect_EarlyStop_RefusedDispatchAmongTheFirstNCountsAsFinished(t *testing.T) {
	s := stopSession(t, 4)
	refusal := finishStep{name: "refusal of dispatch 4", run: func() intercept.Decision {
		return s.pre("stranger", "r")
	}}

	assertStopsOnLast(t, s, []finishStep{refusal, releaseStep(s, "c"), releaseStep(s, "b"), releaseStep(s, "a")})
}

func TestDirect_EarlyStop_EarlierRefusalIsNotWaitedForAgain(t *testing.T) {
	s := eventSession(t)
	s.state.EarlyExitThreshold = 5
	s.pre("stranger", "r")
	s.registry.Stubs = append(s.registry.Stubs, directStub("worker", 2, `"more"`))
	s.pre("worker", "d")

	assertStopsOnLast(t, s, []finishStep{
		releaseStep(s, "d"), releaseStep(s, "c"), releaseStep(s, "b"), releaseStep(s, "a"),
	})
}

func TestDirect_EarlyStop_FollowUpNeitherStopsNorCounts(t *testing.T) {
	s := stopSession(t, 3)
	s.registry.Stubs = append(s.registry.Stubs, directStub("worker", 2, `"more"`))
	if s.release("a").TerminateSubject {
		t.Fatalf("first member stopped the run")
	}
	s.pre("worker", "follow-up")

	assertStopsOnLast(t, s, []finishStep{
		releaseStep(s, "follow-up"), releaseStep(s, "c"), releaseStep(s, "b"),
	})
}

func TestDirect_EarlyStop_RepeatedSignalsDoNotCountTwice(t *testing.T) {
	s := stopSession(t, 3)

	assertStopsOnLast(t, s, []finishStep{
		releaseStep(s, "c"), releaseStep(s, "c"), failStep(s, "c"),
		releaseStep(s, "b"), releaseStep(s, "b"), releaseStep(s, "a"),
	})
}

func TestDirect_EarlyStop_MissingCompletionNeverStops(t *testing.T) {
	s := stopSession(t, 3)
	s.registry.Stubs = append(s.registry.Stubs, directStub("worker", 2, `"more"`))
	s.pre("worker", "follow-up")

	for _, token := range []string{"c", "follow-up", "a", "a", "c"} {
		s.release(token)
	}

	if s.stops != 0 || s.state.EarlyExitTriggered {
		t.Errorf("run stopped although dispatch 2 never finished")
	}
}

func TestDirect_EarlyStop_ThresholdOneWaitsForTheFirstDispatchOnly(t *testing.T) {
	s := stopSession(t, 1)
	if s.release("c").TerminateSubject || s.release("b").TerminateSubject {
		t.Fatalf("a later dispatch stopped the run before dispatch 1 finished")
	}

	d := s.release("a")

	if !d.TerminateSubject {
		t.Errorf("delivery of dispatch 1 did not stop the run")
	}
	assertStoppedOnce(t, s)
}

func TestDirect_EarlyStop_UnreleasedDispatchAboveNIsHeldWithoutAFault(t *testing.T) {
	s := stopSession(t, 2)
	for _, token := range []string{"b", "a"} {
		if got := s.release(token).Outcome.Kind; got != domain.OutcomeDeliver {
			t.Fatalf("release %s = %q, want the reply to be delivered", token, got)
		}
	}

	d := s.release("c")

	if d.Outcome.Kind != domain.OutcomeWait {
		t.Errorf("release after the stop = %q, want wait", d.Outcome.Kind)
	}
	if n := s.countEvents(domain.RunEventInfrastructureFault); n != 0 {
		t.Errorf("infrastructure faults = %d, want 0: a dispatch left waiting at the stop is not a fault", n)
	}
}

func TestDirect_EarlyStop_OneAtATimeStopsAfterTheNthDispatch(t *testing.T) {
	s := newDirectSession(t, directRegistry(
		directStub("planner", 1, `"plan"`),
		directStub("reviewer", 1, `"review"`),
	))
	s.state.EarlyExitThreshold = 2
	s.pre("planner", "a")
	if s.release("a").TerminateSubject {
		t.Fatalf("dispatch 1 stopped a run with threshold 2")
	}
	s.pre("reviewer", "b")

	d := s.release("b")

	if !d.TerminateSubject {
		t.Errorf("dispatch 2 did not stop the run")
	}
	assertStoppedOnce(t, s)
}
