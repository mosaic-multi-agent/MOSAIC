package evaluate

// The assertion that one dispatch started only after another had finished.
// Only recorded times are compared, never positions in the log.

import (
	"fmt"
	"strings"
	"time"

	"mosaic-agent-test/internal/dispatches"
	"mosaic-agent-test/internal/domain"
)

// evaluateDispatchOrder gives one result for want: it passes when the dispatch
// named by want.Dispatch started at or after the finish of the one named by
// want.After.
func evaluateDispatchOrder(all []dispatches.Dispatch, want domain.DispatchOrderAssertion, runID string) domain.AssertionResult {
	later := dispatches.Describe(want.Dispatch)
	earlier := dispatches.Describe(want.After)
	ar := domain.AssertionResult{
		Class:    domain.ClassDispatchOrder,
		Target:   later + " after " + earlier,
		Outcome:  domain.AssertionFail,
		Expected: "started after the other dispatch had finished",
	}

	a := dispatches.Find(want.Dispatch, all, runID)
	b := dispatches.Find(want.After, all, runID)

	var unfound []string
	if a.Status != dispatches.Found {
		unfound = append(unfound, unfoundOrderSide("dispatch", want.Dispatch, a, all))
	}
	if b.Status != dispatches.Found {
		unfound = append(unfound, unfoundOrderSide("after", want.After, b, all))
	}
	if len(unfound) > 0 {
		ar.Actual = "dispatch not identified"
		ar.Detail = strings.Join(unfound, " | ")
		return ar
	}

	first, second := b.Dispatch, a.Dispatch
	if !first.Finished {
		ar.Actual = "the awaited dispatch never finished"
		ar.Detail = fmt.Sprintf("dispatch %d (%s) was started but did not finish; dispatch %d (%s) started %s it started",
			first.Seq, earlier, second.Seq, later, relativeTo(second.StartedAt, first.StartedAt))
		return ar
	}

	ar.Actual = fmt.Sprintf("dispatch %d started %s dispatch %d finished",
		second.Seq, relativeTo(second.StartedAt, first.FinishedAt), first.Seq)
	if !second.StartedAt.Before(first.FinishedAt) {
		ar.Outcome = domain.AssertionPass
		return ar
	}
	ar.Detail = fmt.Sprintf("started too early: dispatch %d (%s) started %s dispatch %d (%s) finished",
		second.Seq, later, relativeTo(second.StartedAt, first.FinishedAt), first.Seq, earlier)
	return ar
}

// unfoundOrderSide says which selector of an entry could not be singled out,
// why, and what was seen instead.
func unfoundOrderSide(side string, sel domain.DispatchSelector, found dispatches.FindResult, all []dispatches.Dispatch) string {
	_, reason := describeUnfound(dispatches.Describe(sel), found)
	return fmt.Sprintf("%q: %s; %s", side, reason, dispatches.DescribeSeen(all, sel.Identity))
}

// relativeTo renders at as a distance from ref, ready to be followed by the
// name of the event at ref: "3s before", "3s after" or "at the moment".
func relativeTo(at, ref time.Time) string {
	switch d := at.Sub(ref); {
	case d < 0:
		return (-d).String() + " before"
	case d > 0:
		return d.String() + " after"
	default:
		return "at the moment"
	}
}
