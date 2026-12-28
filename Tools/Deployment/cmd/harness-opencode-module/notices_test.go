package main

// notices_test.go verifies that the reference module passes on the notices of the harness it
// wraps. The built-in OpenCode harness raises none, so the conversion is tested on its own.

import (
	"encoding/json"
	"testing"

	"mosaic-deploy/internal/domain"
)

func TestToWireToolResult_Gaps_ArePassedOnAsSubjectDetailAndFragment(t *testing.T) {
	converted := toWireToolResult(domain.ToolResult{Gaps: []domain.Gap{
		{Kind: domain.GapToolCapabilityWithheld, Owner: "a", Subject: "terminal", Detail: "by hand", Fragment: "x = 1"},
		{Kind: domain.GapToolCapabilityWithheld, Owner: "a", Subject: "web_fetch", Detail: "not available"},
	}})

	data, err := json.Marshal(converted)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	var got struct {
		Gaps json.RawMessage `json:"gaps"`
	}
	if err := json.Unmarshal(data, &got); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	want := `[{"subject":"terminal","detail":"by hand","fragment":"x = 1"},{"subject":"web_fetch","detail":"not available"}]`
	if string(got.Gaps) != want {
		t.Errorf("gaps = %s, want %s", got.Gaps, want)
	}
}
