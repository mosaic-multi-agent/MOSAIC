package main

import "testing"

func TestToolVersion_IsBumpedForStatusReasonCodes(t *testing.T) {
	if ToolVersion != "1.8.0" {
		t.Fatalf("ToolVersion = %q, want 1.8.0", ToolVersion)
	}
}
