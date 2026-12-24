package evaluate

// Task-message assertions that find their dispatch by agent and artifact
// instead of by position.

import (
	"fmt"
	"strconv"
	"strings"

	"mosaic-agent-test/internal/dispatches"
	"mosaic-agent-test/internal/domain"
)

// evaluateFoundTaskMessage finds the dispatch want.Dispatch describes and runs
// the declared message checks on it. Field results have the Target
// "<selector>.<subfield>"; a dispatch that cannot be singled out gives one
// failed result with the bare selector as Target. runID decides which spelling
// without the run folder is tolerated while searching; the checks themselves
// compare paths exactly.
func evaluateFoundTaskMessage(records []domain.LogRecord, want domain.TaskMessageAssertion, runID string) []domain.AssertionResult {
	sel := *want.Dispatch
	label := dispatches.Describe(sel)
	all := dispatches.FromRecords(records)
	found := dispatches.Find(sel, all, runID)

	if found.Status != dispatches.Found {
		return []domain.AssertionResult{notFoundResult(sel, label, found, all)}
	}

	// The message checks are those of a position assertion on the found
	// dispatch; the selector already fixed the identity.
	seq := found.Dispatch.Seq
	byPosition := want
	byPosition.At, byPosition.Identity, byPosition.Dispatch = seq, nil, nil

	results := evaluateTaskMessage(records, byPosition)
	if len(results) == 0 {
		// An entry without field checks asserts that the dispatch exists.
		return []domain.AssertionResult{{
			Class:    domain.ClassTaskMessage,
			Target:   label,
			Outcome:  domain.AssertionPass,
			Expected: label,
			Actual:   fmt.Sprintf("dispatch %d", seq),
		}}
	}
	for i := range results {
		results[i].Target = label + strings.TrimPrefix(results[i].Target, strconv.Itoa(seq))
	}
	return results
}

// notFoundResult is the failed result for no, or more than one, matching
// dispatch.
func notFoundResult(sel domain.DispatchSelector, label string, found dispatches.FindResult, all []dispatches.Dispatch) domain.AssertionResult {
	actual, reason := describeUnfound(label, found)

	return domain.AssertionResult{
		Class:    domain.ClassTaskMessage,
		Target:   label,
		Outcome:  domain.AssertionFail,
		Expected: label,
		Actual:   actual,
		Detail:   reason + "; " + dispatches.DescribeSeen(all, sel.Identity),
	}
}

// describeUnfound says what a search that did not single out a dispatch found
// (actual) and why that is a failure (reason).
func describeUnfound(label string, found dispatches.FindResult) (actual, reason string) {
	actual = "no matching dispatch"
	reason = fmt.Sprintf("no dispatch matches %s", label)
	switch {
	case found.Status == dispatches.Ambiguous:
		numbers := make([]string, len(found.Fitting))
		for i, d := range found.Fitting {
			numbers[i] = strconv.Itoa(d.Seq)
		}
		actual = fmt.Sprintf("%d matching dispatches", len(found.Fitting))
		reason = fmt.Sprintf("ambiguous: dispatches %s all match %s", strings.Join(numbers, ", "), label)
	case len(found.Fitting) > 0:
		actual = fmt.Sprintf("%d matching dispatches", len(found.Fitting))
		reason = fmt.Sprintf("only %d dispatch(es) match %s", len(found.Fitting), label)
	}
	return actual, reason
}
