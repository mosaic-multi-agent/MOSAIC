package interceptor_test

// The guard while the plugin marker is half written: a marker that is completed
// shortly lets the dispatch through, one that never is does not.

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
	"time"

	"mosaic-agent-test/internal/domain"
)

const halfWrittenMarker = `{"run_id":"run-`

func TestPluginGuard_HalfWrittenMarkerOfAnActivePluginDoesNotRefuse(t *testing.T) {
	h := claudeGuardHarness(t, halfWrittenMarker)
	path := filepath.Join(h.ControlDir, "plugin-active.json")
	written := make(chan error, 1)
	time.AfterFunc(100*time.Millisecond, func() {
		written <- os.WriteFile(path, []byte(`{"run_id":"run-1","attached":true}`), 0o644)
	})

	got := claudeRun(t, h, domain.PhasePre, claudeToolPayload(t, "PreToolUse", "Worker", "toolu_A"))

	if err := <-written; err != nil {
		t.Fatalf("completing the plugin marker: %v", err)
	}
	if len(got) != 0 {
		t.Errorf("answer = %v, want the neutral reply", got)
	}
	if faults := guardFaults(t, h); len(faults) != 0 {
		t.Errorf("faults = %+v, want none", faults)
	}
	_, err := os.Stat(domain.Sandbox{ControlDir: h.ControlDir}.InfrastructureStopPath())
	if !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("stop file present or unreadable (%v), want none", err)
	}
}

func TestPluginGuard_MarkerThatStaysHalfWrittenRefuses(t *testing.T) {
	h := claudeGuardHarness(t, halfWrittenMarker)

	got := claudeRun(t, h, domain.PhasePre, claudeToolPayload(t, "PreToolUse", "Worker", "toolu_A"))

	out, _ := got["hookSpecificOutput"].(map[string]any)
	if out["permissionDecision"] != "deny" || got["continue"] != false {
		t.Errorf("answer = %v, want a denial that ends the run", got)
	}
	if faults := guardFaults(t, h); len(faults) != 1 {
		t.Errorf("faults = %+v, want one", faults)
	}
}
