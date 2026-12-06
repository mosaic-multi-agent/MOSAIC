package main

import "testing"

func TestToolVersion_IsPinnedToTheCurrentRelease(t *testing.T) {
	if ToolVersion != "1.14.2" {
		t.Fatalf("ToolVersion = %q, want 1.14.2", ToolVersion)
	}
}
