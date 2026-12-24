package interceptor

// The shell's part of answering a dispatch: which calls an early stop halts on
// entry, and how long a "wait" answer is held.

import (
	"context"
	"time"

	"mosaic-agent-test/internal/domain"
)

// haltsAfterStop reports whether call is halted on entry once the run has been
// stopped. Only new dispatches are; every other call reaches the core, which
// still has to redeliver, hold back or settle dispatches already accepted.
func haltsAfterStop(call domain.InterceptedCall) bool {
	return call.Phase == domain.PhasePre
}

// holdWait delays a "wait" answer by hold, so the harness side does not ask
// again at once. It runs after the run-state lock is released, and therefore
// delays no other call.
func holdWait(ctx context.Context, hold time.Duration, kind domain.OutcomeKind) {
	if kind != domain.OutcomeWait || hold <= 0 {
		return
	}
	select {
	case <-ctx.Done():
	case <-time.After(hold):
	}
}
