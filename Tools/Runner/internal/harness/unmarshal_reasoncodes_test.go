package harness_test

// Decoding and re-encoding of the statistics-only status_reason_codes field of a
// protocol response.

import (
	"encoding/json"
	"reflect"
	"testing"

	"mosaic-run/internal/domain"
	"mosaic-run/internal/harness"
)

const reasonCodesKey = "status_reason_codes"

// rawResponseWithoutReasonCodes is a response whose other fields must decode the
// same whatever the reason codes field holds.
const rawResponseWithoutReasonCodes = `{"agent_instance_id":"Research#3","run_id":"20261003T185044Z-07e9",` +
	`"status_code":"BLOCKED","status_message":"cannot continue","result_data":"summary",` +
	`"error_code":"E501","error_reason":"tool missing"}`

// rawResponseWithReasonCodes is the same response carrying value as its reason codes.
func rawResponseWithReasonCodes(value string) string {
	body := rawResponseWithoutReasonCodes[:len(rawResponseWithoutReasonCodes)-1]
	return body + `,"` + reasonCodesKey + `":` + value + `}`
}

func mustUnmarshalResponse(t *testing.T, raw string) domain.ProtocolResponse {
	t.Helper()
	resp, err := harness.UnmarshalResponse([]byte(raw))
	if err != nil {
		t.Fatalf("UnmarshalResponse(%s): %v", raw, err)
	}
	return resp
}

// reencodedReasonCodes marshals resp and returns the decoded reason codes value
// and whether the key is present.
func reencodedReasonCodes(t *testing.T, resp domain.ProtocolResponse) (any, bool) {
	t.Helper()
	b, err := json.Marshal(resp)
	if err != nil {
		t.Fatalf("Marshal: %v", err)
	}
	var obj map[string]any
	if err := json.Unmarshal(b, &obj); err != nil {
		t.Fatalf("Unmarshal(%s): %v", b, err)
	}
	v, ok := obj[reasonCodesKey]
	return v, ok
}

func decodedJSON(t *testing.T, value string) any {
	t.Helper()
	var v any
	if err := json.Unmarshal([]byte(value), &v); err != nil {
		t.Fatalf("Unmarshal(%s): %v", value, err)
	}
	return v
}

func TestUnmarshalResponse_AnyReasonCodesValueSurvivesReencoding(t *testing.T) {
	cases := map[string]string{
		"codes":                `["tests.false_green","tests.missing_case"]`,
		"empty list":           `[]`,
		"bad format entry":     `["tests"]`,
		"non-text entries":     `["tests.false_green",7,null,{"a":1}]`,
		"text instead of list": `"tests.false_green"`,
		"empty text":           `""`,
		"number":               `7`,
		"boolean":              `false`,
		"object":               `{"a":1}`,
		"null":                 `null`,
	}
	want := mustUnmarshalResponse(t, rawResponseWithoutReasonCodes)

	for name, value := range cases {
		t.Run(name, func(t *testing.T) {
			resp := mustUnmarshalResponse(t, rawResponseWithReasonCodes(value))

			got, present := reencodedReasonCodes(t, resp)
			if !present || !reflect.DeepEqual(got, decodedJSON(t, value)) {
				t.Errorf("re-encoded %s = %v (present %v), want %s", reasonCodesKey, got, present, value)
			}
			resp.StatusReasonCodes = nil
			if !reflect.DeepEqual(resp, want) {
				t.Errorf("other fields = %+v, want %+v", resp, want)
			}
		})
	}
}

func TestUnmarshalResponse_AbsentReasonCodesStaysAbsent(t *testing.T) {
	resp := mustUnmarshalResponse(t, rawResponseWithoutReasonCodes)

	if v, present := reencodedReasonCodes(t, resp); present {
		t.Errorf("re-encoded %s = %v, want the key absent", reasonCodesKey, v)
	}
}
