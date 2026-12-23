package cli_test

// Tests for the reason codes of a single return in the report JSON
// (EncodeReport): the key status_reason_codes on every dispatch and timeline
// entry.
//
// Rules under test:
//   - An open invocation has the key with an explicit null.
//   - A closed one has an object with known, codes, malformed and
//     malformed_count; both lists are arrays, never null.
//   - "Unknown" (known false) differs from "without a code" (known true).

import (
	"reflect"
	"testing"
	"time"

	"mosaic-log-analyzer/internal/domain"
)

const srCodesKey = "status_reason_codes"

type srReturnCase struct {
	name  string
	state domain.InvocationState
	codes domain.StatusReasonCodes
	want  any // nil for an explicit JSON null
}

func srWantCodes(known bool, codes, malformed []any, count int) map[string]any {
	return map[string]any{
		"known":           known,
		"codes":           append([]any{}, codes...),
		"malformed":       append([]any{}, malformed...),
		"malformed_count": float64(count),
	}
}

func srReturnCases() []srReturnCase {
	closed := domain.InvocationClosed
	return []srReturnCase{
		{
			name:  "codes and a badly formatted value",
			state: closed,
			codes: domain.NewStatusReasonCodes([]string{"tests.false_green", "design.unclear"}, []string{"7"}),
			want:  srWantCodes(true, []any{"design.unclear", "tests.false_green"}, []any{"7"}, 1),
		},
		{
			name:  "badly formatted values only",
			state: closed,
			codes: domain.NewStatusReasonCodes(nil, []string{"NOT OK", "{\"a\": 1}"}),
			want:  srWantCodes(true, nil, []any{"NOT OK", "{\"a\": 1}"}, 2),
		},
		{
			name:  "without a code",
			state: closed,
			codes: domain.NewStatusReasonCodes(nil, nil),
			want:  srWantCodes(true, nil, nil, 0),
		},
		{
			name:  "unknown",
			state: closed,
			want:  srWantCodes(false, nil, nil, 0),
		},
		{
			name:  "badly formatted values known by number",
			state: closed,
			codes: domain.NewCountedStatusReasonCodes([]string{"tests.false_green"}, 2),
			want:  srWantCodes(true, []any{"tests.false_green"}, nil, 2),
		},
		{name: "open", state: domain.InvocationOpen},
	}
}

func srInvocation(c srReturnCase) domain.Invocation {
	inv := domain.Invocation{
		Actor:       domain.ActorRef{Kind: domain.ActorAgentInstance, Instance: "coder#1", Type: "coder"},
		State:       c.state,
		StartedAt:   vwStart,
		ReasonCodes: c.codes,
	}
	if c.state == domain.InvocationClosed {
		inv.StatusCode = "COMPLETED_NEEDS_ACTION"
		inv.EndedAt = vwStart.Add(time.Minute)
		inv.EndEvents = 1
	}
	return inv
}

// srRunWithReturn returns a run with inv as its one dispatch and timeline entry.
func srRunWithReturn(inv domain.Invocation) domain.RunReport {
	return domain.RunReport{
		Run: domain.NamedRun(cliTestRunID),
		ByAgentType: []domain.AgentTypeGroup{{
			AgentType:  "coder",
			Dispatches: []domain.Dispatch{{Invocation: inv}},
		}},
		Timeline: domain.Timeline{Entries: []domain.TimelineEntry{{Invocation: inv}}},
	}
}

func srDispatchOf(t *testing.T, run map[string]any) map[string]any {
	t.Helper()
	groups := vwList(t, run, "by_agent_type")
	if len(groups) == 0 {
		t.Fatal("run has no agent type group")
	}
	dispatches := vwList(t, vwObj(t, groups[0]), "dispatches")
	if len(dispatches) == 0 {
		t.Fatal("group has no dispatch")
	}
	return vwObj(t, dispatches[0])
}

func srEntryOf(t *testing.T, run map[string]any) map[string]any {
	t.Helper()
	return tlEntryJSON(t, objectAt(t, run, "timeline"), 0)
}

func srAssertCodes(t *testing.T, where string, holder map[string]any, want any) {
	t.Helper()
	got, present := holder[srCodesKey]
	if !present {
		t.Errorf("%s has no %s key; keys = %v", where, srCodesKey, sortedKeys(holder))
		return
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("%s %s = %#v, want %#v", where, srCodesKey, got, want)
	}
}

func TestEncodeReport_Dispatch_CarriesTheReasonCodesOfItsReturn(t *testing.T) {
	for _, c := range srReturnCases() {
		t.Run(c.name, func(t *testing.T) {
			run := firstRun(t, decodeReportJSON(t, vwReport(srRunWithReturn(srInvocation(c)))))

			srAssertCodes(t, "dispatch", srDispatchOf(t, run), c.want)
		})
	}
}

func TestEncodeReport_TimelineEntry_CarriesTheReasonCodesOfItsReturn(t *testing.T) {
	for _, c := range srReturnCases() {
		t.Run(c.name, func(t *testing.T) {
			run := firstRun(t, decodeReportJSON(t, vwReport(srRunWithReturn(srInvocation(c)))))

			srAssertCodes(t, "timeline entry", srEntryOf(t, run), c.want)
		})
	}
}

func TestEncodeReport_UnattributableRun_ReturnsCarryTheirReasonCodes(t *testing.T) {
	c := srReturnCases()[0]
	unattributable := srRunWithReturn(srInvocation(c))
	unattributable.Run = domain.UnattributableRun()
	report := vwReport()
	report.Unattributable = &unattributable

	run := objectAt(t, decodeReportJSON(t, report), "unattributable")

	srAssertCodes(t, "unattributable dispatch", srDispatchOf(t, run), c.want)
	srAssertCodes(t, "unattributable timeline entry", srEntryOf(t, run), c.want)
}
