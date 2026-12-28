package external_test

import (
	"os"
	"testing"
)

// selfExecutable returns the path to this test binary so tests can re-invoke it as a module.
func selfExecutable(t *testing.T) string {
	t.Helper()
	exe, err := os.Executable()
	if err != nil {
		t.Fatalf("os.Executable: %v", err)
	}
	return exe
}
