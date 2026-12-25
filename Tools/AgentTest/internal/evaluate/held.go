package evaluate

// Replies still held when a run ended.

import (
	"fmt"

	"mosaic-agent-test/internal/domain"
)

// heldReplyFails reports whether a reply that was still waiting for its event
// fails the run. A run stopped early on purpose may leave one behind.
func heldReplyFails(ev domain.RunEvidence) bool {
	if ev.SubjectResult.Disposition == domain.DispositionEarlyExit {
		return false
	}
	for _, h := range ev.Residue.Held {
		if h.Awaiting != "" {
			return true
		}
	}
	return false
}

func heldReplyConditions(held []domain.HeldReply) []domain.RunCondition {
	var out []domain.RunCondition
	for _, h := range held {
		waited := "it waited for no event"
		if h.Awaiting != "" {
			waited = "it was waiting for " + h.Awaiting
		}
		until := "the run ended"
		if h.GivenUp {
			until = "the harness gave up waiting for it"
		}
		out = append(out, domain.RunCondition{
			Kind: domain.ConditionReplyHeld,
			Detail: fmt.Sprintf("the reply to dispatch %d (%s) was still held when %s; %s",
				h.Seq, h.Identity.Key(), until, waited),
		})
	}
	return out
}
