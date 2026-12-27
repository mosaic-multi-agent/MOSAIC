package intercept_test

// A reply that is held back until several dispatches have started or finished.

import (
	"strings"
	"testing"
	"time"

	"mosaic-agent-test/internal/domain"
)

var groupMembers = []string{"catalog.md", "billing.md", "search.md"}

var groupOrders = [][]int{{0, 1, 2}, {0, 2, 1}, {1, 0, 2}, {1, 2, 0}, {2, 0, 1}, {2, 1, 0}}

// groupSession holds the reviewer's reply for one planner per group member.
func groupSession(t *testing.T, event domain.ReleaseEvent, planners int) *directSession {
	t.Helper()
	held := directStub("reviewer", 1, heldReply)
	held.ReleaseWhen = &domain.ReleaseCondition{Event: event}
	for _, artifact := range groupMembers {
		held.ReleaseWhen.Dispatches = append(held.ReleaseWhen.Dispatches, awaited("planner", artifact, 0))
	}
	stubs := []domain.Stub{held}
	for i := range planners {
		stubs = append(stubs, directStub("planner", i+1, awaitedReply))
	}
	return newDirectSession(t, directRegistry(stubs...))
}

func orderName(order []int) string {
	var names []string
	for _, i := range order {
		names = append(names, strings.TrimSuffix(groupMembers[i], ".md"))
	}
	return strings.Join(names, ",")
}

func TestDirect_ReleaseOnSeveralStarts_ReleasedByTheLastInEveryOrder(t *testing.T) {
	for _, order := range groupOrders {
		t.Run(orderName(order), func(t *testing.T) {
			s := groupSession(t, domain.ReleaseOnStarted, 3)
			s.preOut("reviewer", "held")
			for _, i := range order {
				s.assertWaits("held")
				s.preOut("planner", groupMembers[i], groupMembers[i])
			}

			assertDelivered(t, s.release("held"), heldReply)
		})
	}
}

func TestDirect_ReleaseOnSeveralFinishes_ReleasedByTheLastInEveryOrder(t *testing.T) {
	for _, order := range groupOrders {
		t.Run(orderName(order), func(t *testing.T) {
			s := groupSession(t, domain.ReleaseOnFinished, 3)
			s.preOut("reviewer", "held")
			for _, artifact := range groupMembers {
				s.preOut("planner", artifact, artifact)
			}
			for _, i := range order {
				s.assertWaits("held")
				s.release(groupMembers[i])
			}

			assertDelivered(t, s.release("held"), heldReply)
		})
	}
}

func TestDirect_ReleaseOnSeveral_PastEventsCountForEachDispatch(t *testing.T) {
	for _, event := range []domain.ReleaseEvent{domain.ReleaseOnStarted, domain.ReleaseOnFinished} {
		t.Run(string(event), func(t *testing.T) {
			s := groupSession(t, event, 3)
			for _, artifact := range groupMembers[:2] {
				s.preOut("planner", artifact, artifact)
				s.release(artifact)
			}
			s.preOut("reviewer", "held")
			s.assertWaits("held")

			s.preOut("planner", "search.md", "search.md")
			s.release("search.md")

			assertDelivered(t, s.release("held"), heldReply)
		})
	}
}

func TestDirect_ReleaseOnSeveral_RefusedDispatchCountsForItsEntry(t *testing.T) {
	for _, event := range []domain.ReleaseEvent{domain.ReleaseOnStarted, domain.ReleaseOnFinished} {
		t.Run(string(event), func(t *testing.T) {
			// Only two planner calls have a stub, so the third is refused.
			s := groupSession(t, event, 2)
			s.preOut("reviewer", "held")
			for _, artifact := range groupMembers[:2] {
				s.preOut("planner", artifact, artifact)
				s.release(artifact)
			}
			s.assertWaits("held")

			assertHalted(t, s.preOut("planner", "search.md", "search.md"), domain.HaltUnmatched)

			assertDelivered(t, s.release("held"), heldReply)
		})
	}
}

func TestDirect_ReleaseOnSeveral_OneMissingIsNeverReleasedByTime(t *testing.T) {
	s := groupSession(t, domain.ReleaseOnStarted, 3)
	s.preOut("reviewer", "held")
	s.preOut("planner", "catalog.md", "catalog.md")
	s.preOut("planner", "search.md", "search.md")

	for range 3 {
		s.now = s.now.Add(24 * time.Hour)
		s.assertWaits("held")
	}
}

func TestDirect_ReleaseOnSeveral_EveryDispatchIsKeptWithTheTrackedDispatch(t *testing.T) {
	s := groupSession(t, domain.ReleaseOnStarted, 3)
	s.preOut("reviewer", "held")

	got := s.tracked("held").ReleaseWhen

	if got == nil || len(got.Dispatches) != len(groupMembers) {
		t.Fatalf("ReleaseWhen = %+v, want all three dispatches", got)
	}
	for i, sel := range got.Dispatches {
		if sel.Artifact.Spellings[0] != groupMembers[i] {
			t.Errorf("Dispatches[%d] = %+v, want %s", i, sel, groupMembers[i])
		}
	}
}
