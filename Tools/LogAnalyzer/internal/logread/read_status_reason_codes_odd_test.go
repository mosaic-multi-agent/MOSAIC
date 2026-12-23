package logread_test

// Odd input around the codes: it never drops a line, adds a finding or changes
// another decoded field; no response text is kept; long responses stay fast.

import (
	"reflect"
	"strings"
	"testing"
	"time"

	"mosaic-log-analyzer/internal/domain"
)

// assertOnlyReasonDiffers checks that line decodes, without findings, to the same
// event as the line without a response, apart from the codes.
func assertOnlyReasonDiffers(t *testing.T, line, status string) domain.StatusReasonCodes {
	t.Helper()
	baseline, baseFindings := readOne(t, reasonLine(status, ""))
	got, findings := readOne(t, line)
	if len(findings) != 0 || len(baseFindings) != 0 {
		t.Fatalf("findings = %v (baseline %v), want none", findings, baseFindings)
	}
	if got.InvocationEnd == nil {
		t.Fatal("InvocationEnd block is nil")
	}
	reason := got.InvocationEnd.ReasonCodes
	got.InvocationEnd.ReasonCodes = domain.StatusReasonCodes{}
	baseline.InvocationEnd.ReasonCodes = domain.StatusReasonCodes{}
	if !reflect.DeepEqual(got, baseline) {
		t.Errorf("event = %+v (%+v), want %+v (%+v)", got, *got.InvocationEnd, baseline, *baseline.InvocationEnd)
	}
	return reason
}

func TestReader_InvocationEnd_WrongTypedResponse_LeavesTheEventAsIs(t *testing.T) {
	for _, raw := range []string{`7`, `1e999`, `true`, `null`, `[1,{"a":[]}]`, `{"status_code":7}`, `""`} {
		t.Run(raw, func(t *testing.T) {
			reason := assertOnlyReasonDiffers(t, reasonLine("BLOCKED", raw), "BLOCKED")

			if reason.IsKnown() {
				t.Errorf("IsKnown() = true for response %s, want unknown", raw)
			}
		})
	}
}

func TestReader_InvocationEnd_WrongTypedCodesField_LeavesTheEventAsIs(t *testing.T) {
	cases := map[string]int{ // raw field value -> number of badly formatted values
		`"text"`: 1, `7`: 1, `1e999`: 1, `true`: 1, `{}`: 1,
		`[null,[],{}]`: 3,
		`null`:         0,
	}
	for raw, count := range cases {
		t.Run(raw, func(t *testing.T) {
			line := reasonLine("BLOCKED", jsonText(response("BLOCKED", raw)))

			reason := assertOnlyReasonDiffers(t, line, "BLOCKED")

			if !reason.IsKnown() || reason.MalformedCount() != count || reason.Codes() != nil {
				t.Errorf("codes field %s: known %v, malformed %d, codes %v; want known with %d",
					raw, reason.IsKnown(), reason.MalformedCount(), reason.Codes(), count)
			}
		})
	}
}

func TestReader_InvocationEnd_KeepsNoResponseTextBeyondTheCodes(t *testing.T) {
	text := "PROSEMARKER before\n" +
		`{"status_code":"BLOCKED","status_message":"MESSAGEMARKER","result_data":{"k":"RESULTMARKER"},` +
		`"status_reason_codes":["a.b","bad value"]}` + "\nPROSEMARKER after"

	ev, findings := readOne(t, reasonLine("BLOCKED", jsonText(text)))

	if len(findings) != 0 || ev.InvocationEnd == nil {
		t.Fatalf("event = %+v, findings = %v", ev, findings)
	}
	assertSameReason(t, ev.InvocationEnd.ReasonCodes, domain.NewStatusReasonCodes([]string{"a.b"}, []string{"bad value"}))
	assertNoMarkers(t, ev, "PROSEMARKER", "MESSAGEMARKER", "RESULTMARKER")
}

func TestReader_InvocationEnd_LongResponseFullOfBraces_IsReadQuickly(t *testing.T) {
	const half = 1 << 19 // half of 1 MB
	open, closing := strings.Repeat("{", half), strings.Repeat("}", half)
	pairs := strings.Repeat("{}", half)
	object := response("BLOCKED", `["a.b"]`)
	found := domain.NewStatusReasonCodes([]string{"a.b"}, nil)

	cases := []struct {
		name string
		text string
		want domain.StatusReasonCodes
	}{
		{name: "opening and closing braces before", text: open + closing + object, want: found},
		{name: "brace pairs before", text: pairs + object, want: found},
		{name: "brace pairs after", text: object + pairs, want: found},
		{name: "opening and closing braces after", text: object + open + closing, want: found},
		{name: "braces around the object", text: open + object + closing, want: found},
		{name: "only opening braces before", text: open + open + object, want: found},
		{name: "only closing braces after", text: object + closing + closing, want: found},
		{name: "mention outside any object", text: open + `status_code: "BLOCKED"` + closing, want: domain.StatusReasonCodes{}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			line := reasonLine("BLOCKED", jsonText(c.text))

			start := time.Now()
			got := readReason(t, line).ReasonCodes

			if took := time.Since(start); took > 5*time.Second {
				t.Errorf("reading took %v, want at most 5s", took)
			}
			assertSameReason(t, got, c.want)
		})
	}
}
