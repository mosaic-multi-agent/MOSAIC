package digest_test

// Behaviour of the run digest for status reason codes: what each return said
// (codes, without a code, unknown, number of badly formatted values) survives
// writing and reading, and the text of a badly formatted value is not kept.

import (
	"reflect"
	"testing"

	"mosaic-log-analyzer/internal/domain"
)

// reasonCase is one return and what it must read back as.
type reasonCase struct {
	name     string
	instance domain.AgentInstanceID
	wrote    domain.StatusReasonCodes
	want     domain.StatusReasonCodes
	// wantCodes is the written codes value; nil means the key is omitted.
	wantCodes []any
	// wantMalformed is the written number; 0 means the key is omitted.
	wantMalformed float64
}

// reasonCases covers every state a closed return can be in.
func reasonCases() []reasonCase {
	codes := []string{"tests.false_green", "design.unclear"}
	return []reasonCase{
		{
			name: "codes", instance: "coder#1",
			wrote:     domain.NewStatusReasonCodes(codes, nil),
			want:      domain.NewStatusReasonCodes(codes, nil),
			wantCodes: []any{"design.unclear", "tests.false_green"},
		},
		{
			name: "without a code", instance: "coder#2",
			wrote:     domain.NewStatusReasonCodes(nil, nil),
			want:      domain.NewStatusReasonCodes(nil, nil),
			wantCodes: []any{},
		},
		{name: "unknown", instance: "coder#3"},
		{
			name: "badly formatted only", instance: "coder#4",
			wrote:     domain.NewStatusReasonCodes(nil, []string{"some free text"}),
			want:      domain.NewCountedStatusReasonCodes(nil, 1),
			wantCodes: []any{}, wantMalformed: 1,
		},
		{
			name: "codes and badly formatted", instance: "coder#5",
			wrote:     domain.NewStatusReasonCodes([]string{"plan.unclear"}, []string{"7", "more text"}),
			want:      domain.NewCountedStatusReasonCodes([]string{"plan.unclear"}, 2),
			wantCodes: []any{"plan.unclear"}, wantMalformed: 2,
		},
		{
			name: "already known only by number", instance: "coder#6",
			wrote:     domain.NewCountedStatusReasonCodes([]string{"plan.unclear"}, 3),
			want:      domain.NewCountedStatusReasonCodes([]string{"plan.unclear"}, 3),
			wantCodes: []any{"plan.unclear"}, wantMalformed: 3,
		},
	}
}

func reasonInvocation(instance domain.AgentInstanceID, state domain.InvocationState, codes domain.StatusReasonCodes) domain.Invocation {
	inv := domain.Invocation{
		Actor:     domain.ActorRef{Kind: domain.ActorAgentInstance, Instance: instance, Type: "coder"},
		State:     state,
		StartedAt: at(1),
	}
	if state == domain.InvocationClosed {
		inv.StatusCode, inv.EndedAt, inv.EndEvents = "BLOCKED", at(2), 1
	}
	inv.ReasonCodes = codes
	return inv
}

// reasonDigest holds one closed invocation per case, in case order.
func reasonDigest(cases []reasonCase) domain.Digest {
	run := sparseRun()
	for _, c := range cases {
		run.Activity.Invocations = append(run.Activity.Invocations,
			reasonInvocation(c.instance, domain.InvocationClosed, c.wrote))
	}
	return digestOf(run)
}

// writtenInvocations returns the invocation objects of the first run of a digest file.
func writtenInvocations(t *testing.T, path string) []map[string]any {
	t.Helper()
	runs, _ := readJSONObject(t, path)["runs"].([]any)
	requireAtLeast(t, "runs", len(runs), 1)
	list, _ := runs[0].(map[string]any)["invocations"].([]any)
	var out []map[string]any
	for _, v := range list {
		out = append(out, v.(map[string]any))
	}
	return out
}

// requireReasonCodes fails unless got and want are the same value.
func requireReasonCodes(t *testing.T, what string, want, got domain.StatusReasonCodes) {
	t.Helper()
	if !reflect.DeepEqual(want, got) {
		t.Errorf("%s: known %v codes %q malformed %q count %d, want known %v codes %q malformed %q count %d",
			what, got.IsKnown(), got.Codes(), got.Malformed(), got.MalformedCount(),
			want.IsKnown(), want.Codes(), want.Malformed(), want.MalformedCount())
	}
}

func TestRoundTrip_ReasonCodesOfEveryReturn_KeepTheirState(t *testing.T) {
	cases := reasonCases()

	got, findings := roundTrip(t, reasonDigest(cases))

	if len(findings) != 0 {
		t.Fatalf("findings = %+v", findings)
	}
	requireAtLeast(t, "runs", len(got.Aggregate.Runs), 1)
	invs := got.Aggregate.Runs[0].Activity.Invocations
	requireAtLeast(t, "invocations", len(invs), len(cases))
	for i, c := range cases {
		requireReasonCodes(t, c.name, c.want, invs[i].ReasonCodes)
	}
}

func TestWrite_ReasonCodeKeys_TellTheStatesApart(t *testing.T) {
	cases := reasonCases()

	invs := writtenInvocations(t, writeDigest(t, reasonDigest(cases)))

	requireAtLeast(t, "written invocations", len(invs), len(cases))
	for i, c := range cases {
		codes, hasCodes := invs[i]["status_reason_codes"]
		if c.wantCodes == nil && hasCodes {
			t.Errorf("%s: status_reason_codes = %#v, want the key omitted", c.name, codes)
		}
		if c.wantCodes != nil && !reflect.DeepEqual(codes, c.wantCodes) {
			t.Errorf("%s: status_reason_codes = %#v, want %#v", c.name, codes, c.wantCodes)
		}
		count, hasCount := invs[i]["malformed_reason_codes"]
		if c.wantMalformed == 0 && hasCount {
			t.Errorf("%s: malformed_reason_codes = %#v, want the key omitted", c.name, count)
		}
		if c.wantMalformed != 0 && count != c.wantMalformed {
			t.Errorf("%s: malformed_reason_codes = %#v, want %v", c.name, count, c.wantMalformed)
		}
	}
}

func TestWrite_OpenInvocation_HasNoReasonCodeKeys(t *testing.T) {
	codes := domain.NewStatusReasonCodes([]string{"tests.false_green"}, []string{"text"})
	run := sparseRun()
	run.Activity.Invocations = []domain.Invocation{
		reasonInvocation("coder#1", domain.InvocationClosed, codes),
		reasonInvocation("coder#2", domain.InvocationOpen, codes),
	}

	invs := writtenInvocations(t, writeDigest(t, digestOf(run)))

	requireAtLeast(t, "written invocations", len(invs), 2)
	if _, ok := invs[0]["status_reason_codes"]; !ok {
		t.Error("closed invocation has no status_reason_codes key")
	}
	for _, key := range []string{"status_reason_codes", "malformed_reason_codes"} {
		if v, ok := invs[1][key]; ok {
			t.Errorf("open invocation carries %s = %#v", key, v)
		}
	}
}
