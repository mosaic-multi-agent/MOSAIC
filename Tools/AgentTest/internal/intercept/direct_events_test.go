package intercept_test

// Direct delivery: the harness's own events are observation only, and a
// harness-side failure finishes exactly the dispatch it names.

import (
	"testing"

	"mosaic-agent-test/internal/domain"
)

func eventSession(t *testing.T) *directSession {
	t.Helper()
	s := newDirectSession(t, directRegistry(
		directStub("planner", 1, `"plan"`),
		directStub("reviewer", 1, `"review"`),
		directStub("worker", 1, `"work"`),
	))
	s.pre("planner", "a")
	s.pre("reviewer", "b")
	s.pre("worker", "c")
	return s
}

// harnessEvents sends agent start, post and completion for one dispatch.
func harnessEvents(s *directSession, name, token, agent string) {
	s.t.Helper()
	calls := []domain.InterceptedCall{
		{Phase: domain.PhaseAgentStart, AgentID: agent},
		{Phase: domain.PhasePost, Identity: agentID(name), CorrelationToken: token},
		{Phase: domain.PhaseCompletion, Identity: agentID(name), AgentID: agent},
		{Phase: domain.PhaseCompletion, Identity: agentID(name), CorrelationToken: token},
	}
	for _, call := range calls {
		d := s.decide(call)
		if d.Outcome.Kind != domain.OutcomePassthrough {
			s.t.Errorf("%s for %s: outcome = %q, want passthrough", call.Phase, token, d.Outcome.Kind)
		}
		if len(d.Records) != 0 {
			s.t.Errorf("%s for %s: records = %+v, want none", call.Phase, token, d.Records)
		}
		if d.TerminateSubject {
			s.t.Errorf("%s for %s stopped the run", call.Phase, token)
		}
	}
}

func assertStates(t *testing.T, s *directSession, want map[string]domain.DispatchState) {
	t.Helper()
	for token, state := range want {
		if got := s.tracked(token).State; got != state {
			t.Errorf("dispatch %s state = %q, want %q", token, got, state)
		}
	}
}

func TestDirect_HarnessEvents_BeforeDeliveryFinishNothing(t *testing.T) {
	s := eventSession(t)
	s.state.EarlyExitThreshold = 1

	// Reverse of the start order.
	harnessEvents(s, "worker", "c", "agent-c")
	harnessEvents(s, "planner", "a", "agent-a")
	harnessEvents(s, "reviewer", "b", "agent-b")

	assertStates(t, s, map[string]domain.DispatchState{
		"a": domain.DispatchWaiting, "b": domain.DispatchWaiting, "c": domain.DispatchWaiting,
	})
	if len(s.ends()) != 0 || s.stops != 0 {
		t.Errorf("ends = %v, stops = %d, want none", s.ends(), s.stops)
	}
	assertDelivered(t, s.release("b"), `"review"`)
}

func TestDirect_HarnessEvents_AfterDeliveryAndRepeatedAddNothing(t *testing.T) {
	s := eventSession(t)
	s.release("c")
	s.release("a")

	for range 2 {
		harnessEvents(s, "planner", "a", "agent-a")
		harnessEvents(s, "worker", "c", "agent-c")
	}

	s.onlyEnd("a")
	s.onlyEnd("c")
	assertStates(t, s, map[string]domain.DispatchState{
		"a": domain.DispatchDelivered, "b": domain.DispatchWaiting, "c": domain.DispatchDelivered,
	})
}

func TestDirect_DispatchFailed_FinishesOnlyItsOwnDispatch(t *testing.T) {
	s := eventSession(t)

	d := s.fail("b")

	if d.Outcome.Kind != domain.OutcomePassthrough {
		t.Fatalf("outcome = %q, want passthrough", d.Outcome.Kind)
	}
	end := s.onlyEnd("b")
	if end.Seq != 2 || end.Identity != agentID("reviewer") || end.Finish != domain.FinishHarnessFailed || end.Reply != nil {
		t.Errorf("end = %+v, want seq 2, reviewer, harness_failed without reply", end)
	}
	if !end.Timestamp.Equal(s.now) || !s.tracked("b").FinishedAt.Equal(s.now) {
		t.Errorf("failure time not recorded")
	}
	assertStates(t, s, map[string]domain.DispatchState{
		"a": domain.DispatchWaiting, "b": domain.DispatchFailed, "c": domain.DispatchWaiting,
	})
	if len(s.ends()) != 1 {
		t.Errorf("ends = %v, want only b", s.ends())
	}
	assertHalted(t, s.release("b"), domain.HaltDispatchClosed)
	assertDelivered(t, s.release("c"), `"work"`)
}

func TestDirect_DispatchFailed_RepeatedAddsNothing(t *testing.T) {
	s := eventSession(t)
	s.fail("b")

	d := s.fail("b")

	if len(d.Records) != 0 {
		t.Errorf("records = %+v, want none", d.Records)
	}
	s.onlyEnd("b")
}

func TestDirect_DispatchFailed_AfterDeliveryChangesNothing(t *testing.T) {
	s := eventSession(t)
	s.release("a")

	d := s.fail("a")

	if len(d.Records) != 0 || d.Outcome.Kind != domain.OutcomePassthrough {
		t.Errorf("decision = %+v, want a bare passthrough", d)
	}
	if s.onlyEnd("a").Finish != domain.FinishDelivered {
		t.Errorf("end record changed")
	}
	assertStates(t, s, map[string]domain.DispatchState{"a": domain.DispatchDelivered})
	assertDelivered(t, s.release("a"), `"plan"`)
}

func TestDirect_DispatchFailed_ForARefusedOrUnknownDispatchChangesNothing(t *testing.T) {
	for name, token := range map[string]string{"refused": "r", "unknown": "nope"} {
		t.Run(name, func(t *testing.T) {
			s := eventSession(t)
			s.pre("stranger", "r")

			d := s.fail(token)

			if d.Outcome.Kind != domain.OutcomePassthrough || len(d.Records) != 0 {
				t.Errorf("decision = %+v, want a bare passthrough", d)
			}
			assertStates(t, s, map[string]domain.DispatchState{"r": domain.DispatchRefused, "a": domain.DispatchWaiting})
		})
	}
}
