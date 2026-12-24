package interceptor_test

// The guard with the Claude Code adapter: without proof that the mod is active
// in this run, the hook on a dispatch denies it and ends the run. With proof it
// leaves the dispatch untouched.

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"mosaic-agent-test/internal/domain"
)

// claudeGuardHarness is claudeHarness with the plugin marker replaced by
// marker, or removed when marker is empty.
func claudeGuardHarness(t *testing.T, marker string) testHarness {
	t.Helper()
	h := claudeHarness(t, shellRegistry(shellStub("Worker", 1, claudeReply)))
	h.Config.Registry.Stubs[0].Match.Identity.ToolName = domain.DispatchToolName
	path := filepath.Join(h.ControlDir, "plugin-active.json")
	if err := os.Remove(path); err != nil {
		t.Fatalf("removing the plugin marker: %v", err)
	}
	if marker != "" {
		if err := os.WriteFile(path, []byte(marker), 0o644); err != nil {
			t.Fatalf("writing the plugin marker: %v", err)
		}
	}
	return h
}

func TestPluginGuard_ClaudeWithoutProofDeniesTheDispatchAndEndsTheRun(t *testing.T) {
	for name, marker := range map[string]string{
		"no marker":           "",
		"not attached":        `{"run_id":"run-1","attached":false}`,
		"left by another run": `{"run_id":"run-0","attached":true}`,
	} {
		t.Run(name, func(t *testing.T) {
			h := claudeGuardHarness(t, marker)

			got := claudeRun(t, h, domain.PhasePre, claudeToolPayload(t, "PreToolUse", "Worker", "toolu_A"))

			out, _ := got["hookSpecificOutput"].(map[string]any)
			if out["permissionDecision"] != "deny" || got["continue"] != false {
				t.Errorf("answer = %v, want a denial that ends the run", got)
			}
			if state := readState(t, h.Store); state.SequenceCounter != 0 || len(state.Dispatches) != 0 {
				t.Errorf("the dispatch was numbered: counter %d, dispatches %+v", state.SequenceCounter, state.Dispatches)
			}
			faults := guardFaults(t, h)
			if len(faults) != 1 || !strings.Contains(faults[0].Detail, "plugin") {
				t.Errorf("faults = %+v, want one naming the plugin", faults)
			}
			stop, err := os.ReadFile(domain.Sandbox{ControlDir: h.ControlDir}.InfrastructureStopPath())
			if err != nil || !strings.Contains(string(stop), "plugin") {
				t.Errorf("stop file = %q (%v), want it to name the plugin", stop, err)
			}
		})
	}
}

func TestPluginGuard_ClaudeWithProofDoesNotInterfere(t *testing.T) {
	h := claudeGuardHarness(t, `{"run_id":"run-1","attached":true}`)

	got := claudeRun(t, h, domain.PhasePre, claudeToolPayload(t, "PreToolUse", "Worker", "toolu_A"))

	if len(got) != 0 {
		t.Errorf("answer = %v, want the neutral reply", got)
	}
	if state := readState(t, h.Store); state.SequenceCounter != 1 {
		t.Errorf("sequence counter = %d, want the dispatch numbered", state.SequenceCounter)
	}
	if faults := guardFaults(t, h); len(faults) != 0 {
		t.Errorf("faults = %+v, want none", faults)
	}
	_, err := os.Stat(domain.Sandbox{ControlDir: h.ControlDir}.InfrastructureStopPath())
	if !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("stop file present or unreadable (%v), want none", err)
	}
}
