package intercept_test

// Direct delivery with stop_after_invocations: the run stops once, when the
// dispatches up to the threshold have finished.

import (
	"testing"

	"mosaic-agent-test/internal/domain"
)

// stopSession accepts three dispatches "a", "b", "c" with a threshold of n.
func stopSession(t *testing.T, n int) *directSession {
	t.Helper()
	s := eventSession(t)
	s.state.EarlyExitThreshold = n
	return s
}

func assertStoppedOnce(t *testing.T, s *directSession) {
	t.Helper()
	if s.stops != 1 {
		t.Errorf("stop signals = %d, want 1", s.stops)
	}
	if !s.state.EarlyExitTriggered {
		t.Errorf("EarlyExitTriggered not set")
	}
	if n := s.countEvents(domain.RunEventEarlyExitTriggered); n != 1 {
		t.Errorf("early exit events = %d, want 1", n)
	}
}

func TestDirect_Stop_AcceptingDoesNotStopTheRun(t *testing.T) {
	s := stopSession(t, 2)

	assertStates(t, s, map[string]domain.DispatchState{"c": domain.DispatchWaiting})
	if s.stops != 0 || s.state.EarlyExitTriggered {
		t.Errorf("accepting stopped the run")
	}
}

func TestDirect_Stop_DeliveryOfTheNthReplyStopsAfterHandingItOver(t *testing.T) {
	s := stopSession(t, 2)
	assertDelivered(t, s.release("a"), `"plan"`)
	if s.stops != 0 {
		t.Fatalf("delivery below the threshold stopped the run")
	}

	d := s.release("b")

	assertDelivered(t, d, `"review"`)
	if !d.TerminateSubject {
		t.Errorf("delivery of dispatch 2 did not stop the run")
	}
	assertStoppedOnce(t, s)
}

func TestDirect_Stop_DeliveryAboveTheThresholdDoesNotStop(t *testing.T) {
	s := stopSession(t, 2)

	d := s.release("c")

	assertDelivered(t, d, `"work"`)
	if d.TerminateSubject || s.stops != 0 || s.state.EarlyExitTriggered {
		t.Errorf("delivery of dispatch 3 stopped a run with threshold 2")
	}
}

func TestDirect_Stop_RepeatedDeliveryAndLaterCallsDoNotStopAgain(t *testing.T) {
	s := stopSession(t, 2)
	s.release("a")
	s.release("b")

	s.release("b")
	if d := s.release("c"); d.Outcome.Kind != domain.OutcomeWait {
		t.Errorf("release after the stop = %q, want wait", d.Outcome.Kind)
	}
	s.fail("c")

	assertStoppedOnce(t, s)
}

func TestDirect_Stop_HarnessFailureOfTheNthDispatchStops(t *testing.T) {
	s := stopSession(t, 2)
	s.release("a")

	d := s.fail("b")

	if !d.TerminateSubject {
		t.Errorf("failure of dispatch 2 did not stop the run")
	}
	assertStoppedOnce(t, s)
}

func TestDirect_Stop_HarnessFailureBelowTheThresholdDoesNotStop(t *testing.T) {
	s := stopSession(t, 2)

	s.fail("a")

	s.onlyEnd("a")
	if s.stops != 0 {
		t.Errorf("failure of dispatch 1 stopped the run")
	}
}

func TestDirect_Stop_RefusalBelowTheThresholdDoesNotStop(t *testing.T) {
	s := stopSession(t, 5)

	d := s.pre("stranger", "r")

	assertHalted(t, d, domain.HaltUnmatched)
	assertStates(t, s, map[string]domain.DispatchState{"r": domain.DispatchRefused})
	if d.TerminateSubject || s.stops != 0 || s.state.EarlyExitTriggered {
		t.Errorf("refusal of dispatch 4 stopped a run with threshold 5")
	}
}

func TestDirect_Stop_RefusalOfTheNthDispatchStops(t *testing.T) {
	s := stopSession(t, 4)
	for _, token := range []string{"a", "b", "c"} {
		s.release(token)
	}

	d := s.pre("stranger", "r")

	assertHalted(t, d, domain.HaltUnmatched)
	if !d.TerminateSubject {
		t.Errorf("refusal of dispatch 4 did not stop the run")
	}
	assertStates(t, s, map[string]domain.DispatchState{"r": domain.DispatchRefused})
	assertStoppedOnce(t, s)
}

func TestDirect_Stop_NoThresholdNeverStops(t *testing.T) {
	s := stopSession(t, 0)

	for _, token := range []string{"a", "b", "c"} {
		s.release(token)
	}

	if s.stops != 0 || s.state.EarlyExitTriggered {
		t.Errorf("a run without a threshold was stopped")
	}
}

func TestDirect_Stop_DispatchAboveTheThresholdIsNotRefused(t *testing.T) {
	s := stopSession(t, 3)
	s.registry.Stubs = append(s.registry.Stubs, directStub("worker", 2, `"more"`))

	d := s.pre("worker", "d")

	if d.Outcome.Kind != domain.OutcomeAccept || d.TerminateSubject {
		t.Errorf("decision = %+v, want accept without a stop", d)
	}
}

func TestDirect_Stop_EarlyExitIsRecordedAfterTheEndRecord(t *testing.T) {
	s := stopSession(t, 1)

	d := s.release("a")

	if len(d.Records) != 2 || d.Records[0].Kind != domain.RecordEnd ||
		d.Records[1].Event != domain.RunEventEarlyExitTriggered {
		t.Errorf("records = %+v, want the end record, then the early exit", d.Records)
	}
}

func TestDirect_Stop_UnreadableDispatchCountsAsFinished(t *testing.T) {
	s := stopSession(t, 4)
	for _, token := range []string{"a", "b", "c"} {
		s.release(token)
	}

	d := s.decide(domain.InterceptedCall{
		Phase:            domain.PhasePre,
		Message:          domain.TaskMessage{Extraction: domain.ExtractionFailed},
		CorrelationToken: "u",
	})

	if !d.TerminateSubject {
		t.Errorf("the unreadable dispatch 4 did not complete the set")
	}
	assertStoppedOnce(t, s)
}

func TestDirect_Stop_HarnessSignalsAfterTheStopDoNotStopAgain(t *testing.T) {
	s := stopSession(t, 1)
	s.release("a")

	for range 2 {
		harnessEvents(s, "planner", "a", "agent-a")
	}

	assertStoppedOnce(t, s)
}
