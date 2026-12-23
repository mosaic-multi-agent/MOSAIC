package analysis_test

// Run-model tests for the codes of a return: they belong to the same end event
// as the status, and an open invocation has none.

import (
	"reflect"
	"testing"
	"time"

	"mosaic-log-analyzer/internal/domain"
)

// rmInvEndCodes builds an invocation_end carrying the given codes.
func rmInvEndCodes(id domain.AgentInstanceID, status string, codes domain.StatusReasonCodes, at time.Time) domain.Event {
	ev := rmInvEnd(id, status, "model-a", at)
	ev.InvocationEnd.ReasonCodes = codes
	return ev
}

// rmReasonOf aggregates one agent stream and returns that invocation.
func rmReasonOf(t *testing.T, events ...domain.Event) domain.Invocation {
	t.Helper()
	all := append([]domain.Event{rmInvStart("a#1", "coder", rmAt(0))}, events...)
	return rmInvocation(t, rmActivity(t, oneAgentStream(testRunRef, "a#1", all...)), "a#1")
}

func TestRunModel_ClosedInvocation_HoldsTheCodesOfItsReturn(t *testing.T) {
	cases := map[string]domain.StatusReasonCodes{
		"codes":                         domain.NewStatusReasonCodes([]string{"a.b"}, nil),
		"codes and bad values":          domain.NewStatusReasonCodes([]string{"a.b"}, []string{"7"}),
		"without a code":                domain.NewStatusReasonCodes(nil, nil),
		"unknown":                       {},
		"bad values by number":          domain.NewCountedStatusReasonCodes(nil, 2),
		"bad values by number and code": domain.NewCountedStatusReasonCodes([]string{"a.b"}, 2),
	}
	for name, codes := range cases {
		t.Run(name, func(t *testing.T) {
			inv := rmReasonOf(t, rmInvEndCodes("a#1", "BLOCKED", codes, rmAt(10)))

			if !reflect.DeepEqual(inv.ReasonCodes, codes) {
				t.Errorf("ReasonCodes = %+v, want %+v", inv.ReasonCodes, codes)
			}
		})
	}
}

func TestRunModel_NumberOfBadValuesWithoutText_DiffersFromWithoutCodeAndUnknown(t *testing.T) {
	inv := rmReasonOf(t, rmInvEndCodes("a#1", "BLOCKED", domain.NewCountedStatusReasonCodes(nil, 2), rmAt(10)))

	got := inv.ReasonCodes
	if !got.IsKnown() || got.IsWithoutCode() || got.MalformedCount() != 2 || got.Malformed() != nil {
		t.Errorf("known %v, without code %v, count %d, text %v; want a known value with 2 bad values and no text",
			got.IsKnown(), got.IsWithoutCode(), got.MalformedCount(), got.Malformed())
	}
}

func TestRunModel_SeveralEnds_TheLastSuppliesStatusAndCodes(t *testing.T) {
	first := domain.NewStatusReasonCodes([]string{"first.one"}, []string{"7"})
	cases := map[string]domain.StatusReasonCodes{
		"later codes":                domain.NewStatusReasonCodes([]string{"last.one"}, nil),
		"later without a code":       domain.NewStatusReasonCodes(nil, nil),
		"later end without response": {},
	}
	for name, last := range cases {
		t.Run(name, func(t *testing.T) {
			inv := rmReasonOf(t,
				rmInvEndCodes("a#1", "BLOCKED", first, rmAt(10)),
				rmInvEndCodes("a#1", "SUCCESS", last, rmAt(20)),
			)

			if inv.StatusCode != "SUCCESS" || !reflect.DeepEqual(inv.ReasonCodes, last) {
				t.Errorf("status %q codes %+v, want SUCCESS with %+v", inv.StatusCode, inv.ReasonCodes, last)
			}
		})
	}
}

func TestRunModel_OpenInvocation_HasNoCodesAndIsNotAReturn(t *testing.T) {
	codes := domain.NewStatusReasonCodes([]string{"a.b"}, nil)
	in := oneAgentStream(testRunRef, "a#1",
		rmInvStart("a#1", "coder", rmAt(0)),
		rmInvEndCodes("a#1", "BLOCKED", codes, rmAt(10)),
	)
	in.Streams = append(in.Streams, oneAgentStream(testRunRef, "b#2", rmInvStart("b#2", "coder", rmAt(0))).Streams...)

	act := rmActivity(t, in)

	closed, open := rmInvocation(t, act, "a#1"), rmInvocation(t, act, "b#2")
	if !reflect.DeepEqual(closed.ReasonCodes, codes) {
		t.Errorf("closed ReasonCodes = %+v, want %+v", closed.ReasonCodes, codes)
	}
	if open.State != domain.InvocationOpen || !reflect.DeepEqual(open.ReasonCodes, domain.StatusReasonCodes{}) {
		t.Errorf("open invocation = %+v, want open with the zero codes value", open)
	}
}
