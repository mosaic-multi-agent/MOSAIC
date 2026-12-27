package runner_test

// What a reply that waits for several dispatches is reported to wait for.

import (
	"strings"
	"testing"

	"mosaic-agent-test/internal/domain"
)

// waitingForGroup is d with a reply that waits for one planner per artifact.
func waitingForGroup(event domain.ReleaseEvent, d domain.TrackedDispatch, artifacts ...string) domain.TrackedDispatch {
	d.ReleaseWhen = &domain.ReleaseCondition{Event: event}
	for _, artifact := range artifacts {
		d.ReleaseWhen.Dispatches = append(d.ReleaseWhen.Dispatches, domain.DispatchSelector{
			Identity: domain.CollaboratorIdentity{ToolName: "Task", AgentIdentity: "planner"},
			Artifact: domain.ArtifactRef{Direction: domain.ArtifactOutput, Spellings: []string{artifact}},
		})
	}
	return d
}

func groupReviewer(event domain.ReleaseEvent, state domain.DispatchState) domain.TrackedDispatch {
	return waitingForGroup(event, trackedAgent(9, "reviewer", state, "d.md"),
		"billing.md", "catalog.md", "search.md")
}

// assertAwaits checks that text names the wanted artifacts in order, joined as
// several dispatches, ends with the event and names none of the others.
func assertAwaits(t *testing.T, text, event string, named, unnamed []string) {
	t.Helper()
	last := -1
	for _, artifact := range named {
		at := strings.Index(text, artifact)
		if at <= last {
			t.Errorf("Awaiting %q does not name %v in that order", text, named)
		}
		last = at
	}
	for _, artifact := range unnamed {
		if strings.Contains(text, artifact) {
			t.Errorf("Awaiting %q names %q, which arrived", text, artifact)
		}
	}
	if got := strings.Count(text, " and "); got != len(named)-1 {
		t.Errorf("Awaiting %q joins %d times with \" and \", want %d", text, got, len(named)-1)
	}
	if !strings.HasSuffix(text, " to have "+event) {
		t.Errorf("Awaiting %q does not end with %q", text, " to have "+event)
	}
}

func onlyAwaiting(t *testing.T, ev domain.RunEvidence, seq int) string {
	t.Helper()
	for _, h := range ev.Residue.Held {
		if h.Seq == seq {
			return h.Awaiting
		}
	}
	t.Fatalf("Held = %+v, want dispatch %d", ev.Residue.Held, seq)
	return ""
}

func TestRun_HeldReplyForSeveral_NamesOnlyTheMissingDispatches(t *testing.T) {
	ev := runLeaving(t, completed,
		trackedAgent(1, "planner", domain.DispatchDelivered, "catalog.md"),
		groupReviewer(domain.ReleaseOnStarted, domain.DispatchWaiting),
	)

	assertAwaits(t, onlyAwaiting(t, ev, 9), "started",
		[]string{"billing.md", "search.md"}, []string{"catalog.md"})
}

func TestRun_HeldReplyForSeveralFinishes_NamesTheUnfinishedOnes(t *testing.T) {
	ev := runLeaving(t, completed,
		trackedAgent(1, "planner", domain.DispatchDelivered, "billing.md"),
		trackedAgent(2, "planner", domain.DispatchWaiting, "catalog.md"),
		groupReviewer(domain.ReleaseOnFinished, domain.DispatchWaiting),
	)

	assertAwaits(t, onlyAwaiting(t, ev, 9), "finished",
		[]string{"catalog.md", "search.md"}, []string{"billing.md"})
}

func TestRun_GivenUpReplyForSeveral_NamesTheDispatchesMissingAtTheEnd(t *testing.T) {
	_, ev := runWithFaults(t, "without plugin status", reviewerGivenUp(
		trackedAgent(1, "planner", domain.DispatchDelivered, "catalog.md"),
		groupReviewer(domain.ReleaseOnStarted, domain.DispatchWaiting),
	))

	assertAwaits(t, onlyAwaiting(t, ev, 9), "started",
		[]string{"billing.md", "search.md"}, []string{"catalog.md"})
}

func TestRun_GivenUpReplyForSeveral_AllArrivedLater_NamesEveryDispatch(t *testing.T) {
	_, ev := runWithFaults(t, "without plugin status", reviewerGivenUp(
		trackedAgent(1, "planner", domain.DispatchDelivered, "billing.md"),
		trackedAgent(2, "planner", domain.DispatchDelivered, "catalog.md"),
		trackedAgent(3, "planner", domain.DispatchDelivered, "search.md"),
		groupReviewer(domain.ReleaseOnStarted, domain.DispatchWaiting),
	))

	assertAwaits(t, onlyAwaiting(t, ev, 9), "started",
		[]string{"billing.md", "catalog.md", "search.md"}, nil)
}
