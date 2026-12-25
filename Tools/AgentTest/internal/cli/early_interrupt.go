package cli

// Interrupts that arrive before the first run starts end the command: there is
// nothing to let finish, and no run may start after the request.

import (
	"fmt"

	"mosaic-agent-test/internal/suitesession"
)

// interruptPending reports whether an interrupt is waiting, and takes it.
func interruptPending(o Options) bool {
	select {
	case _, ok := <-o.Interrupts:
		return ok
	default:
		return false
	}
}

// reportInterruptedQueue tells the user that the suite was saved but not run.
func reportInterruptedQueue(o Options, queue suitesession.Queue) int {
	fmt.Fprintln(o.Stderr, "interrupted; nothing was run")
	for _, saved := range queue.Suites() {
		fmt.Fprintf(o.Stderr, "the suite is saved as %s\n", saved.SavedSuiteID)
		fmt.Fprintf(o.Stderr, "continue it with: mosaic-agent-test continue %s\n", saved.SavedSuiteID)
	}
	return ExitUnfinished
}
