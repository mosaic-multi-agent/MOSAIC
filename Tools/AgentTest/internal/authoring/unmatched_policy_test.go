package authoring_test

// The unmatched policy "passthrough" is no longer accepted.

import (
	"strings"
	"testing"

	"mosaic-agent-test/internal/authoring"
)

func TestParseStubRegistry_PassthroughPolicy_IsRejectedNamingTheAlternatives(t *testing.T) {
	data := `{"schema_version": 1, "test_id": "t", "on_unmatched": "passthrough", "stubs": []}`

	_, report := authoring.ParseStubRegistry(authoring.Source{Path: "t.stubs.json", Data: []byte(data)})

	if !report.HasErrors() {
		t.Fatal("passthrough was accepted")
	}
	for _, d := range report.Diagnostics {
		if d.Code != "removed-policy-passthrough" {
			continue
		}
		if d.Pointer != "on_unmatched" {
			t.Errorf("Pointer = %q, want on_unmatched", d.Pointer)
		}
		if !strings.Contains(d.Message, "halt") || !strings.Contains(d.Message, "generic-response") {
			t.Errorf("Message = %q, want it to name halt and generic-response", d.Message)
		}
		return
	}
	t.Fatalf("no removed-policy-passthrough diagnostic in %+v", report.Diagnostics)
}
