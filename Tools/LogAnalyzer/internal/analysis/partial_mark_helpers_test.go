package analysis_test

// Shared builders for the partial mark tests. A priced call costs 6,600,000
// nanodollars (input 3,000,000; cache read 600,000; cache write 1,500,000;
// output 1,500,000). An unpriced call has the same tokens for a model without a
// price entry, so it adds nothing to any amount but makes the figure partial.

import (
	"testing"

	"mosaic-log-analyzer/internal/domain"
)

const (
	pmCallNanos = 6_600_000
	pmOtherRun  = "20261101T000000Z-0002"
)

func pmPricedCall(recordID string) domain.InvocationUsage {
	return ctxCall(recordID, 0, 1000, 2000, 400, 100)
}

func pmUnpricedCall(recordID string) domain.InvocationUsage {
	u := pmPricedCall(recordID)
	u.Model = rwUnpricedModel
	return u
}

// pmMixed is one priced and one unpriced call.
func pmMixed(id domain.AgentInstanceID) []domain.InvocationUsage {
	return []domain.InvocationUsage{pmPricedCall("p-" + string(id)), pmUnpricedCall("u-" + string(id))}
}

// pmFull is one priced call.
func pmFull(id domain.AgentInstanceID) []domain.InvocationUsage {
	return []domain.InvocationUsage{pmPricedCall("p-" + string(id))}
}

func pmDispatch(id domain.AgentInstanceID, typ, status string, start int, usage []domain.InvocationUsage) rwDispatch {
	return rwDispatch{
		id: id, typ: typ, state: domain.InvocationClosed, status: status,
		start: start, end: start + 10, usage: usage,
	}
}

// pmAssert checks the completeness mark and the known total of a money figure.
func pmAssert(t *testing.T, name string, got domain.CategoryMoney, wantComplete bool, wantNanos int64) {
	t.Helper()
	if got.Complete != wantComplete {
		t.Errorf("%s: complete = %v, want %v", name, got.Complete, wantComplete)
	}
	assertMoneyKnown(t, name+" total", got.Total, wantNanos)
}
