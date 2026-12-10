package main

import "testing"

func TestToolVersion_IsPinnedToTheCurrentRelease(t *testing.T) {
	if ToolVersion != "1.15.1" {
		t.Fatalf("ToolVersion = %q, want 1.15.1", ToolVersion)
	}
}
