package logread_test

// Codes read from the response of an invocation_end line: the four outcomes and
// which object of a response supplies them.

import (
	"encoding/json"
	"reflect"
	"testing"

	"mosaic-log-analyzer/internal/domain"
)

// reasonLine builds an invocation_end line with the given logged status and the
// given raw JSON for the response member ("" leaves the member out).
func reasonLine(status, responseJSON string) string {
	extra := `"agent_instance_id":"coder#1","harness":"claude-code","model":"model-a",` +
		`"token_usage":{"input_tokens":10,"output_tokens":5}`
	if status != "" {
		extra += `,"status_code":` + jsonText(status)
	}
	if responseJSON != "" {
		extra += `,"response":` + responseJSON
	}
	return rmLine("invocation_end", "2026-10-01T10:00:00Z", extra)
}

// jsonText returns s as a JSON string literal.
func jsonText(s string) string {
	b, err := json.Marshal(s)
	if err != nil {
		panic(err)
	}
	return string(b)
}

// readReason decodes one invocation_end line, which must yield no finding.
func readReason(t *testing.T, line string) domain.InvocationEndFields {
	t.Helper()
	ev, findings := readOne(t, line)
	if len(findings) != 0 {
		t.Fatalf("findings = %v, want none", findings)
	}
	if ev.InvocationEnd == nil {
		t.Fatal("InvocationEnd block is nil")
	}
	return *ev.InvocationEnd
}

type reasonCase struct {
	name     string
	status   string
	response string // response text
	want     domain.StatusReasonCodes
}

func runReasonCases(t *testing.T, cases []reasonCase) {
	t.Helper()
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := readReason(t, reasonLine(c.status, jsonText(c.response))).ReasonCodes

			assertSameReason(t, got, c.want)
		})
	}
}

func assertSameReason(t *testing.T, got, want domain.StatusReasonCodes) {
	t.Helper()
	if got.IsKnown() != want.IsKnown() || got.IsWithoutCode() != want.IsWithoutCode() ||
		!reflect.DeepEqual(got.Codes(), want.Codes()) || !reflect.DeepEqual(got.Malformed(), want.Malformed()) ||
		got.MalformedCount() != want.MalformedCount() {
		t.Errorf("codes = known %v %q malformed %q, want known %v %q malformed %q",
			got.IsKnown(), got.Codes(), got.Malformed(), want.IsKnown(), want.Codes(), want.Malformed())
	}
}

// response is a protocol response object with the given status and, when codes is
// not "", a status_reason_codes member holding that raw JSON.
func response(status, codes string) string {
	out := `{"agent_instance_id":"coder#1","status_code":"` + status + `","status_message":"done"`
	if codes != "" {
		out += `,"status_reason_codes":` + codes
	}
	return out + `}`
}

func known(codes ...string) domain.StatusReasonCodes {
	return domain.NewStatusReasonCodes(codes, nil)
}

func TestReader_InvocationEnd_EachOutcomeOfAReadableResponse(t *testing.T) {
	runReasonCases(t, []reasonCase{
		{name: "codes", status: "BLOCKED", response: response("BLOCKED", `["tests.false_green","tests.missing_case"]`),
			want: known("tests.false_green", "tests.missing_case")},
		{name: "duplicates count once", status: "BLOCKED", response: response("BLOCKED", `["a.b","a.b"]`), want: known("a.b")},
		{name: "mixed list", status: "BLOCKED", response: response("BLOCKED", `["tests.false_green",7,"tests","tests.false_green"]`),
			want: domain.NewStatusReasonCodes([]string{"tests.false_green"}, []string{"7", "tests"})},
		{name: "field not a list", status: "BLOCKED", response: response("BLOCKED", `{"a": 1}`),
			want: domain.NewStatusReasonCodes(nil, []string{`{"a": 1}`})},
		{name: "field absent", status: "SUCCESS", response: response("SUCCESS", ""), want: known()},
		{name: "field null", status: "SUCCESS", response: response("SUCCESS", "null"), want: known()},
		{name: "field empty", status: "SUCCESS", response: response("SUCCESS", "[]"), want: known()},
		{name: "braces inside a text member", status: "BLOCKED",
			response: `{"status_message":"close } then { and \" }","status_code":"BLOCKED","status_reason_codes":["a.b"]}`,
			want:     known("a.b")},
		{name: "pretty printed", status: "BLOCKED",
			response: "{\n  \"status_code\" : \"BLOCKED\",\n  \"status_reason_codes\": [\n    \"a.b\"\n  ]\n}",
			want:     known("a.b")},
	})
}

func TestReader_InvocationEnd_UnreadableResponse_CodesAreUnknown(t *testing.T) {
	var unknown domain.StatusReasonCodes
	good := response("BLOCKED", `["a.b"]`)
	runReasonCases(t, []reasonCase{
		{name: "empty text", status: "BLOCKED", response: "", want: unknown},
		{name: "prose only", status: "BLOCKED", response: "I could not finish.", want: unknown},
		{name: "broken object", status: "BLOCKED", response: `{"status_code":"BLOCKED","status_reason_codes":["a.b"]`, want: unknown},
		{name: "readable object then broken object of the same status", status: "BLOCKED",
			response: good + "\n" + `{"status_code":"BLOCKED","status_reason_codes":["c.d",]}`, want: unknown},
		{name: "last mention in prose outside any object", status: "BLOCKED",
			response: good + "\nFinal status_code: \"BLOCKED\"", want: unknown},
		{name: "object of another status only", status: "BLOCKED", response: response("SUCCESS", `["a.b"]`), want: unknown},
		{name: "logged status differs from the last object", status: "BLOCKED",
			response: response("BLOCKED", `["a.b"]`) + response("SUCCESS", `["c.d"]`), want: unknown},
		{name: "later quoted mention with equals sign", status: "BLOCKED",
			response: good + "\nstatus_code = \"BLOCKED\"", want: unknown},
		{name: "no logged status", status: "", response: good, want: unknown},
	})
}

func TestReader_InvocationEnd_ResponseMissingOrNotText_CodesAreUnknown(t *testing.T) {
	cases := map[string]string{
		"absent":  "",
		"null":    "null",
		"number":  "7",
		"boolean": "true",
		"list":    `["status_code"]`,
		"object":  response("BLOCKED", `["a.b"]`),
	}
	for name, raw := range cases {
		t.Run(name, func(t *testing.T) {
			got := readReason(t, reasonLine("BLOCKED", raw)).ReasonCodes

			assertSameReason(t, got, domain.StatusReasonCodes{})
		})
	}
}

func TestReader_InvocationEnd_CodesComeFromTheObjectThatGaveTheStatus(t *testing.T) {
	runReasonCases(t, []reasonCase{
		{name: "prose around one object", status: "BLOCKED",
			response: "Here is my result.\n" + response("BLOCKED", `["a.b"]`) + "\nThat is all.", want: known("a.b")},
		{name: "code fence", status: "BLOCKED",
			response: "```json\n" + response("BLOCKED", `["a.b"]`) + "\n```", want: known("a.b")},
		{name: "earlier object of another status", status: "BLOCKED",
			response: response("SUCCESS", `["early.one"]`) + "\n" + response("BLOCKED", `["late.one"]`), want: known("late.one")},
		{name: "earlier object of the same status", status: "BLOCKED",
			response: response("BLOCKED", `["early.one"]`) + "\n" + response("BLOCKED", ""), want: known()},
		{name: "nested object holds the last mention", status: "BLOCKED",
			response: `{"status_code":"BLOCKED","status_reason_codes":["outer.one"],` +
				`"previous":{"status_code":"BLOCKED","status_reason_codes":["inner.one"]}}`,
			want: known("inner.one")},
		{name: "unquoted mention in later prose with the same status", status: "BLOCKED",
			response: response("BLOCKED", `["a.b"]`) + "\nstatus_code: BLOCKED", want: known("a.b")},
		{name: "unquoted mention in later prose that changed the logged status", status: "SUCCESS",
			response: response("BLOCKED", `["a.b"]`) + "\nstatus_code: SUCCESS", want: domain.StatusReasonCodes{}},
		{name: "longer name is not a mention", status: "BLOCKED",
			response: response("BLOCKED", `["a.b"]`) + "\nprevious_status_code: \"SUCCESS\"", want: known("a.b")},
		{name: "lower case value is not a mention", status: "BLOCKED",
			response: response("BLOCKED", `["a.b"]`) + "\nstatus_code: \"done\"", want: known("a.b")},
		{name: "status value with underscores", status: "COMPLETED_NEEDS_ACTION",
			response: response("COMPLETED_NEEDS_ACTION", `["a.b"]`), want: known("a.b")},
		{name: "status value with underscores after an object of another status", status: "COMPLETED_NEEDS_ACTION",
			response: response("BLOCKED", `["early.one"]`) + "\n" + response("COMPLETED_NEEDS_ACTION", `["late.one"]`),
			want:     known("late.one")},
		{name: "codes field holding a later mention of another status", status: "BLOCKED",
			response: response("BLOCKED", `{"status_code":"SUCCESS"}`), want: domain.StatusReasonCodes{}},
	})
}
