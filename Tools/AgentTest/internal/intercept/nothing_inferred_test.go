package intercept_test

// Nothing is inferred: the harness's own signals are linked to no dispatch,
// whether only one dispatch is open or several, and whatever order the agent
// start signals arrive in.

import (
	"reflect"
	"testing"

	"mosaic-agent-test/internal/domain"
)

// assertIgnored sends call and requires that it is passed through without
// records, state changes, side effects or a stop.
func assertIgnored(t *testing.T, s *directSession, call domain.InterceptedCall) {
	t.Helper()
	d := s.decide(call)
	if d.Outcome.Kind != domain.OutcomePassthrough {
		t.Errorf("%s: outcome = %q, want passthrough", call.Phase, d.Outcome.Kind)
	}
	if len(d.Records) != 0 || len(d.SideEffects) != 0 || d.TerminateSubject {
		t.Errorf("%s: decision = %+v, want no records, side effects or stop", call.Phase, d)
	}
	if !reflect.DeepEqual(d.Delta, domain.StateDelta{}) {
		t.Errorf("%s: delta = %+v, want none", call.Phase, d.Delta)
	}
}

func TestDirect_UnidentifiedSignalIsLinkedToNoDispatchEvenWithOnlyOneOpen(t *testing.T) {
	cases := map[string]domain.InterceptedCall{
		"completion without identifiers": {Phase: domain.PhaseCompletion},
		"completion with only an agent":  {Phase: domain.PhaseCompletion, AgentID: "agent-x"},
		"completion with unknown token":  {Phase: domain.PhaseCompletion, CorrelationToken: "nope"},
		"post without identifiers":       {Phase: domain.PhasePost},
		"post with unknown token":        {Phase: domain.PhasePost, CorrelationToken: "nope"},
	}
	for name, call := range cases {
		t.Run(name, func(t *testing.T) {
			s := newDirectSession(t, directRegistry(directStub("planner", 1, `"plan"`)))
			s.state.EarlyExitThreshold = 1
			if d := s.pre("planner", "a"); d.Outcome.Kind != domain.OutcomeAccept {
				t.Fatalf("outcome = %q, want accept", d.Outcome.Kind)
			}

			assertIgnored(t, s, call)

			assertStates(t, s, map[string]domain.DispatchState{"a": domain.DispatchWaiting})
			if len(s.state.FinishedSeqs) != 0 {
				t.Errorf("finished = %v, want none", s.state.FinishedSeqs)
			}
		})
	}
}

func TestDirect_AgentStartOrderHasNoEffect(t *testing.T) {
	cases := map[string][]string{
		"in dispatch order":      {"agent-a", "agent-b"},
		"against dispatch order": {"agent-b", "agent-a"},
		"only one start signal":  {"agent-b"},
		"no start signal":        nil,
	}
	for name, starts := range cases {
		t.Run(name, func(t *testing.T) {
			s := newDirectSession(t, directRegistry(
				directStub("planner", 1, `"plan"`),
				directStub("reviewer", 1, `"review"`),
			))
			s.pre("planner", "a")
			s.pre("reviewer", "b")

			for _, agent := range starts {
				assertIgnored(t, s, domain.InterceptedCall{Phase: domain.PhaseAgentStart, AgentID: agent})
			}
			assertIgnored(t, s, domain.InterceptedCall{Phase: domain.PhaseCompletion, AgentID: "agent-a"})
			assertIgnored(t, s, domain.InterceptedCall{Phase: domain.PhaseCompletion, AgentID: "agent-b"})

			assertDelivered(t, s.release("b"), `"review"`)
			assertDelivered(t, s.release("a"), `"plan"`)
		})
	}
}
