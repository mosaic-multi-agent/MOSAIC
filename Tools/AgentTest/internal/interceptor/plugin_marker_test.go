package interceptor_test

import (
	"os"
	"path/filepath"
	"testing"
)

// provePluginActive gives h a run ID and leaves the marker the Claude Code mod
// writes, so that a guarded pre phase lets dispatches through.
func provePluginActive(t *testing.T, h *testHarness) {
	t.Helper()
	h.Config.RunID = "run-1"
	marker := []byte(`{"run_id":"run-1","attached":true}`)
	if err := os.WriteFile(filepath.Join(h.ControlDir, "plugin-active.json"), marker, 0o644); err != nil {
		t.Fatalf("writing the plugin marker: %v", err)
	}
}
