package intercept_test

// Release conditions: a stub's reply is held back until another dispatch,
// named by agent and artifact, has started or finished.

import (
	"fmt"
	"testing"
	"time"

	"mosaic-agent-test/internal/domain"
	"mosaic-agent-test/internal/intercept"
)

const (
	heldReply    = `{"n":"held"}`
	awaitedReply = `{"n":"awaited"}`
)

func awaited(agent, artifact string, match int) domain.DispatchSelector {
	return domain.DispatchSelector{
		Identity: agentID(agent),
		Artifact: domain.ArtifactRef{Direction: domain.ArtifactOutput, Spellings: []string{artifact}},
		Match:    match,
	}
}

// heldStub answers the agent's first call, releasing the reply only on the event.
func heldStub(agent string, event domain.ReleaseEvent, sel domain.DispatchSelector) domain.Stub {
	stub := directStub(agent, 1, heldReply)
	stub.ReleaseWhen = &domain.ReleaseCondition{Event: event, Dispatches: []domain.DispatchSelector{sel}}
	return stub
}

// preOut starts a dispatch that declares the given output artifacts.
func (s *directSession) preOut(name, token string, outputs ...string) intercept.Decision {
	s.t.Helper()
	return s.decide(domain.InterceptedCall{
		Phase:    domain.PhasePre,
		Identity: agentID(name),
		Message: domain.TaskMessage{
			AgentInstanceID: name + "#1",
			TaskDescription: "do work",
			OutputArtifacts: outputs,
			Extraction:      domain.ExtractionParsed,
		},
		CorrelationToken: token,
	})
}

// assertWaits fails unless the release is held back with nothing recorded.
func (s *directSession) assertWaits(token string) {
	s.t.Helper()
	before := len(s.records)
	d := s.release(token)
	if d.Outcome.Kind != domain.OutcomeWait {
		s.t.Fatalf("outcome = %q, want %q", d.Outcome.Kind, domain.OutcomeWait)
	}
	if d.Outcome.Reply != "" || d.Outcome.StopRun || d.TerminateSubject {
		s.t.Errorf("waiting decision carries a reply or stops the run: %+v", d)
	}
	if len(s.records) != before {
		s.t.Errorf("waiting wrote records: %+v", s.records[before:])
	}
	if got := s.tracked(token).State; got != domain.DispatchWaiting {
		s.t.Errorf("state = %q, want %q", got, domain.DispatchWaiting)
	}
}

func waitingSession(t *testing.T, event domain.ReleaseEvent, match int) *directSession {
	t.Helper()
	s := newDirectSession(t, directRegistry(
		heldStub("reviewer", event, awaited("planner", "billing.md", match)),
		directStub("planner", 1, awaitedReply),
		directStub("planner", 2, awaitedReply),
		directStub("planner", 3, awaitedReply),
	))
	s.preOut("reviewer", "held")
	return s
}

func TestDirect_ReleaseOnStarted_WaitsForTheNamedDispatchToStart(t *testing.T) {
	s := waitingSession(t, domain.ReleaseOnStarted, 0)
	s.assertWaits("held")

	s.preOut("planner", "p1", "billing.md")

	assertDelivered(t, s.release("held"), heldReply)
	s.onlyEnd("held")
}

func TestDirect_ReleaseOnFinished_WaitsForTheNamedDispatchToFinish(t *testing.T) {
	s := waitingSession(t, domain.ReleaseOnFinished, 0)
	s.preOut("planner", "p1", "billing.md")
	s.assertWaits("held")

	assertDelivered(t, s.release("p1"), awaitedReply)

	assertDelivered(t, s.release("held"), heldReply)
}

func TestDirect_ReleaseCondition_IsKeptWithTheTrackedDispatch(t *testing.T) {
	s := waitingSession(t, domain.ReleaseOnFinished, 2)

	got := s.tracked("held").ReleaseWhen

	if got == nil || got.Event != domain.ReleaseOnFinished || len(got.Dispatches) != 1 || got.Dispatches[0].Match != 2 {
		t.Errorf("ReleaseWhen = %+v, want the stub's condition", got)
	}
}

func TestDirect_ReleaseCondition_TimePassingNeverReleases(t *testing.T) {
	s := waitingSession(t, domain.ReleaseOnStarted, 0)

	for range 3 {
		s.now = s.now.Add(24 * time.Hour)
		s.assertWaits("held")
	}
}

func TestDirect_ReleaseCondition_AnotherArtifactOrAgentIsNotTheNamedDispatch(t *testing.T) {
	s := waitingSession(t, domain.ReleaseOnStarted, 0)

	s.preOut("planner", "p1", "catalog.md")

	s.assertWaits("held")
}

func TestDirect_ReleaseCondition_NthMatchCountsOnlyFittingDispatches(t *testing.T) {
	s := waitingSession(t, domain.ReleaseOnStarted, 2)
	s.preOut("planner", "p1", "billing.md")
	s.preOut("planner", "p2", "catalog.md")
	s.assertWaits("held")

	s.preOut("planner", "p3", "billing.md")

	assertDelivered(t, s.release("held"), heldReply)
}

func TestDirect_ReleaseCondition_NthMatchFinishedIgnoresEarlierFinishes(t *testing.T) {
	s := waitingSession(t, domain.ReleaseOnFinished, 2)
	s.preOut("planner", "p1", "billing.md")
	s.preOut("planner", "p2", "billing.md")
	s.release("p1")
	s.assertWaits("held")

	s.release("p2")

	assertDelivered(t, s.release("held"), heldReply)
}

func TestDirect_ReleaseCondition_WithoutMatchMeansTheFirstOne(t *testing.T) {
	s := waitingSession(t, domain.ReleaseOnFinished, 0)
	s.preOut("planner", "p1", "billing.md")
	s.preOut("planner", "p2", "billing.md")
	s.assertWaits("held")

	s.release("p1")

	assertDelivered(t, s.release("held"), heldReply)
}

// Fitting dispatches of one agent finish in any order; the n-th match stays the
// n-th in the order they started.
func TestDirect_ReleaseCondition_FirstMatchFinishedIsNotWhicheverFinishesFirst(t *testing.T) {
	for _, match := range []int{0, 1} {
		t.Run(fmt.Sprintf("match %d", match), func(t *testing.T) {
			s := waitingSession(t, domain.ReleaseOnFinished, match)
			s.preOut("planner", "p1", "billing.md")
			s.preOut("planner", "p2", "billing.md")
			s.release("p2")
			s.assertWaits("held")

			s.release("p1")

			assertDelivered(t, s.release("held"), heldReply)
		})
	}
}

func TestDirect_ReleaseCondition_SecondMatchFinishedIsNotTheSecondFinish(t *testing.T) {
	s := waitingSession(t, domain.ReleaseOnFinished, 2)
	s.preOut("planner", "p1", "billing.md")
	s.preOut("planner", "p2", "billing.md")
	s.preOut("planner", "p3", "billing.md")
	s.release("p1")
	s.release("p3")
	s.assertWaits("held")

	s.release("p2")

	assertDelivered(t, s.release("held"), heldReply)
}

// The first match is already over when the held dispatch starts, and counts
// towards the second match the condition needs.
func TestDirect_ReleaseCondition_EventThatAlreadyHappenedCounts(t *testing.T) {
	for _, event := range []domain.ReleaseEvent{domain.ReleaseOnStarted, domain.ReleaseOnFinished} {
		t.Run(string(event), func(t *testing.T) {
			s := newDirectSession(t, directRegistry(
				heldStub("reviewer", event, awaited("planner", "billing.md", 2)),
				directStub("planner", 1, awaitedReply),
				directStub("planner", 2, awaitedReply),
			))
			s.preOut("planner", "p1", "billing.md")
			s.release("p1")
			s.preOut("reviewer", "held")
			s.assertWaits("held")

			s.preOut("planner", "p2", "billing.md")
			s.release("p2")

			assertDelivered(t, s.release("held"), heldReply)
		})
	}
}

func TestDirect_ReleaseCondition_RefusedDispatchCountsAsStartedAndFinished(t *testing.T) {
	for _, event := range []domain.ReleaseEvent{domain.ReleaseOnStarted, domain.ReleaseOnFinished} {
		t.Run(string(event), func(t *testing.T) {
			// No stub answers the planner, so the halt policy refuses it.
			s := newDirectSession(t, directRegistry(
				heldStub("reviewer", event, awaited("planner", "billing.md", 0)),
			))
			s.preOut("reviewer", "held")
			s.assertWaits("held")

			assertHalted(t, s.preOut("planner", "p1", "billing.md"), domain.HaltUnmatched)

			assertDelivered(t, s.release("held"), heldReply)
		})
	}
}

func TestDirect_ReleaseOnFinished_HarnessFailureCountsAsFinished(t *testing.T) {
	s := waitingSession(t, domain.ReleaseOnFinished, 0)
	s.preOut("planner", "p1", "billing.md")
	s.assertWaits("held")

	s.fail("p1")

	assertDelivered(t, s.release("held"), heldReply)
}

func TestDirect_ReleaseCondition_TwoCopiesAreReleasedInReverseOrder(t *testing.T) {
	copyStub := func(artifact, reply string) domain.Stub {
		stub := directStub("worker", 1, reply)
		stub.Match.Artifact = domain.ArtifactRef{Direction: domain.ArtifactOutput, Spellings: []string{artifact}}
		return stub
	}
	first := copyStub("x.md", `{"copy":"x"}`)
	first.ReleaseWhen = &domain.ReleaseCondition{
		Event:      domain.ReleaseOnFinished,
		Dispatches: []domain.DispatchSelector{awaited("worker", "y.md", 0)},
	}
	s := newDirectSession(t, directRegistry(first, copyStub("y.md", `{"copy":"y"}`)))
	s.preOut("worker", "x", "x.md")
	s.preOut("worker", "y", "y.md")
	s.assertWaits("x")

	assertDelivered(t, s.release("y"), `{"copy":"y"}`)
	assertDelivered(t, s.release("x"), `{"copy":"x"}`)

	if !s.tracked("y").FinishedAt.Before(s.tracked("x").FinishedAt) {
		t.Errorf("finish order: y at %v, x at %v, want y first",
			s.tracked("y").FinishedAt, s.tracked("x").FinishedAt)
	}
}

func TestDirect_ReleaseCondition_OtherDispatchesProceedWhileOneIsHeld(t *testing.T) {
	s := newDirectSession(t, directRegistry(
		heldStub("reviewer", domain.ReleaseOnFinished, awaited("planner", "billing.md", 0)),
		directStub("writer", 1, `{"n":"writer"}`),
		directStub("writer", 2, `{"n":"writer2"}`),
	))
	s.preOut("reviewer", "held")
	s.assertWaits("held")

	s.preOut("writer", "w1", "catalog.md")
	assertDelivered(t, s.release("w1"), `{"n":"writer"}`)
	s.preOut("writer", "w2", "catalog.md")
	assertDelivered(t, s.release("w2"), `{"n":"writer2"}`)

	s.assertWaits("held")
}
