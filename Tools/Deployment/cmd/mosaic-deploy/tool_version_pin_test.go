package main

import "testing"

func TestToolVersion_IsBumpedForKeptWorkflowEditsNotBeingOwnedEdits(t *testing.T) {
	if ToolVersion != "1.14.1" {
		t.Fatalf("ToolVersion = %q, want 1.14.1", ToolVersion)
	}
}
