package main

import "testing"

func TestToolVersion_IsBumpedForPerInstanceModelAndUsageFindings(t *testing.T) {
	if ToolVersion != "1.7.1" {
		t.Fatalf("ToolVersion = %q, want 1.7.1", ToolVersion)
	}
}
