package main

// The invocation_end safety net of both OpenCode harnesses records the reason
// codes the agent returned, whatever their shape, without affecting the result.

import (
	"context"
	"encoding/json"
	"reflect"
	"testing"

	"mosaic-run/internal/domain"
	"mosaic-run/internal/harness"
)

var mlSafetyNetHarnessIDs = []string{"opencode", v2HarnessID}

// mlRawResponse is the agent's raw reply; reasonCodes is the raw JSON value of
// status_reason_codes, or "" to leave the field out.
func mlRawResponse(reasonCodes string) string {
	raw := `{"agent_instance_id":"` + mlAgentInstance + `","run_id":"` + mlRunID + `",` +
		`"status_code":"COMPLETED_NEEDS_ACTION","status_message":"all work finished"`
	if reasonCodes != "" {
		raw += `,"status_reason_codes":` + reasonCodes
	}
	return raw + "}"
}

// mlInvokeThroughSafetyNet decodes raw as an adapter does, invokes it through the
// safety net of harnessID and returns the decoded response, the result and the
// logged copy of the response.
func mlInvokeThroughSafetyNet(t *testing.T, harnessID, raw string) (sent, got domain.ProtocolResponse, logged map[string]any) {
	t.Helper()
	sent, err := harness.UnmarshalResponse([]byte(raw))
	if err != nil {
		t.Fatalf("UnmarshalResponse(%s): %v", raw, err)
	}
	runFolder, ws := mlRunFolder(t)
	events := mlMakeInvocationDir(t, ws, mlRunID, mlAgentInstance)
	mock := &MockOpenCodeHarness{RunIDValue: mlRunID, Response: sent}
	adapter := withOpenCodeSafetyNet(mock, harnessID, runFolder, domain.NopDebugLogger{})

	got, err = adapter.Invoke(context.Background(), domain.AgentReference{}, mlProtocolRequest(mlRunID))
	if err != nil {
		t.Fatalf("Invoke: %v", err)
	}

	evs := mlReadEvents(t, events)
	if len(evs) != 1 || evs[0]["event"] != "invocation_end" {
		t.Fatalf("events = %v, want exactly one invocation_end", evs)
	}
	if evs[0]["status_code"] != "COMPLETED_NEEDS_ACTION" {
		t.Errorf("status_code = %v, want COMPLETED_NEEDS_ACTION", evs[0]["status_code"])
	}
	text, _ := evs[0]["response"].(string)
	if err := json.Unmarshal([]byte(text), &logged); err != nil {
		t.Fatalf("response %q is not a JSON object: %v", text, err)
	}
	return sent, got, logged
}

// mlAssertLoggedReasonCodes fails unless logged holds the JSON value want.
func mlAssertLoggedReasonCodes(t *testing.T, logged map[string]any, want string) {
	t.Helper()
	var wantValue any
	if err := json.Unmarshal([]byte(want), &wantValue); err != nil {
		t.Fatal(err)
	}
	value, present := logged["status_reason_codes"]
	if !present || !reflect.DeepEqual(value, wantValue) {
		t.Errorf("logged status_reason_codes = %v (present %v), want %s", value, present, want)
	}
}

// mlAssertResultUnaffected fails unless the result is the adapter's own and
// carries the status and message of the reply.
func mlAssertResultUnaffected(t *testing.T, sent, got domain.ProtocolResponse) {
	t.Helper()
	if !reflect.DeepEqual(got, sent) {
		t.Errorf("returned %+v, want the adapter's response unchanged", got)
	}
	if got.StatusCode != domain.StatusCOMPLETED_NEEDS_ACTION || got.StatusMessage != "all work finished" {
		t.Errorf("status = %q %q, want the reply's status and message", got.StatusCode, got.StatusMessage)
	}
}

func TestOpenCodeSafetyNet_LoggedResponseKeepsReasonCodes(t *testing.T) {
	const codes = `["tests.false_green","tests.missing_case"]`
	for _, harnessID := range mlSafetyNetHarnessIDs {
		t.Run(harnessID, func(t *testing.T) {
			sent, got, logged := mlInvokeThroughSafetyNet(t, harnessID, mlRawResponse(codes))

			mlAssertLoggedReasonCodes(t, logged, codes)
			mlAssertResultUnaffected(t, sent, got)
		})
	}
}

func TestOpenCodeSafetyNet_LoggedResponseWithoutReasonCodesHasNone(t *testing.T) {
	for _, harnessID := range mlSafetyNetHarnessIDs {
		t.Run(harnessID, func(t *testing.T) {
			_, _, logged := mlInvokeThroughSafetyNet(t, harnessID, mlRawResponse(""))

			if v, present := logged["status_reason_codes"]; present {
				t.Errorf("logged status_reason_codes = %v, want the key absent", v)
			}
		})
	}
}

func TestOpenCodeSafetyNet_DefectiveReasonCodesAreHarmlessAndStillLogged(t *testing.T) {
	cases := map[string]string{
		"text instead of list": `"tests.false_green"`,
		"number":               `7`,
		"object":               `{"a":1}`,
		"null":                 `null`,
		"non-text entries":     `[7,null,true]`,
		"bad format":           `["Not A Code","tests"]`,
	}
	for _, harnessID := range mlSafetyNetHarnessIDs {
		for name, value := range cases {
			t.Run(harnessID+"/"+name, func(t *testing.T) {
				sent, got, logged := mlInvokeThroughSafetyNet(t, harnessID, mlRawResponse(value))

				mlAssertLoggedReasonCodes(t, logged, value)
				mlAssertResultUnaffected(t, sent, got)
			})
		}
	}
}
