package digest_test

// Reading digests that lack the reason code keys, or hold them wrongly typed:
// the codes of such a return are unknown, the digest stays valid and no other
// fact changes.

import (
	"testing"

	"mosaic-log-analyzer/internal/domain"
)

var goodReasonCodes = domain.NewStatusReasonCodes([]string{"tests.false_green"}, nil)

// reasonDoc is a document with two invocations: "good#1" holds valid codes, and
// "probe#2" holds the given extra keys in the given state.
func reasonDoc(version, state string, keys map[string]any) map[string]any {
	probe := map[string]any{
		"instance_id": "probe#2", "agent_type": "probe", "state": state,
		"status_code": "SUCCESS", "model": "m", "end_events": 1,
	}
	for k, v := range keys {
		probe[k] = v
	}
	doc := validDoc(version)
	doc["runs"] = []any{map[string]any{
		"run_id": runA,
		"agents": []any{map[string]any{"instance_id": "probe#2", "agent_type": "probe",
			"usage": []any{map[string]any{"record_id": "r1", "model": "m", "tokens": map[string]any{"input_tokens": 5}}}}},
		"invocations": []any{
			map[string]any{"instance_id": "good#1", "agent_type": "good", "state": "closed",
				"status_code": "BLOCKED", "status_reason_codes": []any{"tests.false_green"}},
			probe,
		},
	}}
	return doc
}

// readInvocations reads a digest document and requires a clean load of two invocations.
func readInvocations(t *testing.T, doc map[string]any) (domain.Digest, []domain.Invocation) {
	t.Helper()
	got, findings := readDigest(t, writeRawDoc(t, doc))
	if len(findings) != 0 {
		t.Fatalf("findings = %+v", findings)
	}
	requireAtLeast(t, "runs", len(got.Aggregate.Runs), 1)
	invs := got.Aggregate.Runs[0].Activity.Invocations
	requireAtLeast(t, "invocations", len(invs), 2)
	return got, invs
}

func TestRead_WronglyTypedReasonCodes_ReadAsUnknownAndChangeNothingElse(t *testing.T) {
	codes := []any{"plan.unclear"}
	cases := map[string]map[string]any{
		"codes is text":             {"status_reason_codes": "plan.unclear"},
		"codes is a number":         {"status_reason_codes": 7},
		"codes is a boolean":        {"status_reason_codes": true},
		"codes is an object":        {"status_reason_codes": map[string]any{"a": "plan.unclear"}},
		"codes is null":             {"status_reason_codes": nil},
		"entry is a number":         {"status_reason_codes": []any{"plan.unclear", 7}},
		"entry is null":             {"status_reason_codes": []any{nil}},
		"entry is a list":           {"status_reason_codes": []any{codes}},
		"entry is free text":        {"status_reason_codes": []any{"plan.unclear", "free text"}},
		"count without codes":       {"malformed_reason_codes": 2},
		"null codes with count":     {"status_reason_codes": nil, "malformed_reason_codes": 2},
		"count is text":             {"status_reason_codes": codes, "malformed_reason_codes": "2"},
		"count is negative":         {"status_reason_codes": codes, "malformed_reason_codes": -1},
		"count is fractional":       {"status_reason_codes": codes, "malformed_reason_codes": 1.5},
		"count is null":             {"status_reason_codes": codes, "malformed_reason_codes": nil},
		"count is a boolean":        {"status_reason_codes": codes, "malformed_reason_codes": true},
		"count is a list":           {"status_reason_codes": codes, "malformed_reason_codes": []any{1}},
		"count is an object":        {"status_reason_codes": codes, "malformed_reason_codes": map[string]any{}},
		"bad codes with good count": {"status_reason_codes": "x", "malformed_reason_codes": 1},
	}
	for name, keys := range cases {
		t.Run(name, func(t *testing.T) {
			reference, _ := readDigest(t, writeRawDoc(t, reasonDoc("1.6.0", "closed", nil)))

			got, invs := readInvocations(t, reasonDoc("1.6.0", "closed", keys))

			requireReasonCodes(t, "defective return", domain.StatusReasonCodes{}, invs[1].ReasonCodes)
			requireReasonCodes(t, "other return", goodReasonCodes, invs[0].ReasonCodes)
			requireSame(t, "everything else", reference.Aggregate, got.Aggregate)
		})
	}
}

func TestRead_WellFormedReasonCodeKeys_AreRestored(t *testing.T) {
	codes := []any{"plan.unclear"}
	cases := map[string]struct {
		keys map[string]any
		want domain.StatusReasonCodes
	}{
		"empty list": {map[string]any{"status_reason_codes": []any{}},
			domain.NewStatusReasonCodes(nil, nil)},
		"count of zero": {map[string]any{"status_reason_codes": codes, "malformed_reason_codes": 0},
			domain.NewStatusReasonCodes([]string{"plan.unclear"}, nil)},
		"count": {map[string]any{"status_reason_codes": []any{}, "malformed_reason_codes": 4},
			domain.NewCountedStatusReasonCodes(nil, 4)},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			_, invs := readInvocations(t, reasonDoc("1.6.0", "closed", c.keys))

			requireReasonCodes(t, "return", c.want, invs[1].ReasonCodes)
		})
	}
}

func TestRead_ReasonCodeKeys_AreReadFromAnySameMajorVersion(t *testing.T) {
	for _, version := range []string{"1.0.0", "1.5.0", "1.9.3"} {
		t.Run(version, func(t *testing.T) {
			_, invs := readInvocations(t, reasonDoc(version, "closed", nil))

			requireReasonCodes(t, "return with codes", goodReasonCodes, invs[0].ReasonCodes)
			requireReasonCodes(t, "return without the key", domain.StatusReasonCodes{}, invs[1].ReasonCodes)
		})
	}
}

func TestRead_ReasonCodeKeysOfAnOpenInvocation_AreIgnored(t *testing.T) {
	keys := map[string]any{"status_reason_codes": []any{"plan.unclear"}, "malformed_reason_codes": 1}

	_, invs := readInvocations(t, reasonDoc("1.6.0", "open", keys))

	requireReasonCodes(t, "open invocation", domain.StatusReasonCodes{}, invs[1].ReasonCodes)
	requireReasonCodes(t, "closed invocation", goodReasonCodes, invs[0].ReasonCodes)
}

func TestRead_OlderDigestExportedAgain_KeepsUnknownCodes(t *testing.T) {
	doc := validDoc("1.5.0")
	doc["runs"] = []any{map[string]any{
		"run_id": runA,
		"invocations": []any{map[string]any{
			"instance_id": "coder#1", "agent_type": "coder", "state": "closed", "status_code": "SUCCESS",
		}},
	}}
	older, _ := readDigest(t, writeRawDoc(t, doc))
	requireAtLeast(t, "runs", len(older.Aggregate.Runs), 1)
	requireAtLeast(t, "invocations", len(older.Aggregate.Runs[0].Activity.Invocations), 1)
	requireReasonCodes(t, "older digest", domain.StatusReasonCodes{},
		older.Aggregate.Runs[0].Activity.Invocations[0].ReasonCodes)

	path := writeDigest(t, older)
	again, findings := readDigest(t, path)

	if len(findings) != 0 {
		t.Fatalf("findings = %+v", findings)
	}
	if v := readJSONObject(t, path)["digest_version"]; v != "1.6.0" {
		t.Errorf("re-exported digest_version = %v, want 1.6.0", v)
	}
	written := writtenInvocations(t, path)
	requireAtLeast(t, "written invocations", len(written), 1)
	if v, ok := written[0]["status_reason_codes"]; ok {
		t.Errorf("re-export wrote status_reason_codes = %#v, want the key omitted", v)
	}
	requireAtLeast(t, "reloaded runs", len(again.Aggregate.Runs), 1)
	requireAtLeast(t, "reloaded invocations", len(again.Aggregate.Runs[0].Activity.Invocations), 1)
	requireReasonCodes(t, "reloaded", domain.StatusReasonCodes{},
		again.Aggregate.Runs[0].Activity.Invocations[0].ReasonCodes)
}
