package claudecode_test

// Proof that the mod is active: the mod leaves a marker when a session starts,
// and the adapter reports the plugin active only for a marker of this run that
// says the mod attached. A mod that is missing or fails while loading writes
// nothing, so it is never reported active.

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"mosaic-agent-test/internal/domain"
	"mosaic-agent-test/internal/harness/claudecode"
	"mosaic-agent-test/internal/harness/contract"
)

// pluginMarkerFile is the marker's name in the control directory.
const pluginMarkerFile = "plugin-active.json"

func writeMarker(t *testing.T, sb domain.Sandbox, content string) {
	t.Helper()
	path := filepath.Join(sb.ControlDir, pluginMarkerFile)
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("writing the plugin marker: %v", err)
	}
}

func markerJSON(t *testing.T, runID string, attached bool) string {
	t.Helper()
	b, err := json.Marshal(map[string]any{"run_id": runID, "attached": attached})
	if err != nil {
		t.Fatalf("marshal marker: %v", err)
	}
	return string(b)
}

// conformanceArrangePlugin leaves in sb what the mod in condition c would.
func conformanceArrangePlugin(t *testing.T, sb domain.Sandbox, c contract.PluginCondition) {
	t.Helper()
	switch c {
	case contract.PluginWorking:
		writeMarker(t, sb, markerJSON(t, sb.Key.RunID, true))
	case contract.PluginBroken:
		writeMarker(t, sb, markerJSON(t, sb.Key.RunID, false))
	case contract.PluginOfOtherRun:
		writeMarker(t, sb, markerJSON(t, "some-earlier-run", true))
	case contract.PluginMissing:
	default:
		t.Fatalf("unknown plugin condition %q", c)
	}
}

func pluginStatusOf(t *testing.T, sb domain.Sandbox) domain.PluginStatus {
	t.Helper()
	var adapter domain.HarnessAdapter = claudecode.New(claudecode.Options{})
	reporter, ok := adapter.(domain.PluginStatusReporter)
	if !ok {
		t.Fatal("the adapter does not report the state of its plugin")
	}
	status, err := reporter.PluginStatus(testContext(), sb)
	if err != nil {
		t.Fatalf("PluginStatus: %v", err)
	}
	return status
}

func TestPluginStatus_InstalledModThatNeverStartedIsPending(t *testing.T) {
	sb := neutralSandbox(t)
	installMod(t, sb, "")

	status := pluginStatusOf(t, sb)

	if status.State != domain.PluginPending {
		t.Errorf("state = %q, want %q", status.State, domain.PluginPending)
	}
}

func TestPluginStatus_MarkerDecidesTheState(t *testing.T) {
	const runID = "claudecode-test-run"
	for name, tc := range map[string]struct {
		marker string
		want   domain.PluginState
	}{
		"attached in this run": {markerJSON(t, runID, true), domain.PluginActive},
		"not attached":         {markerJSON(t, runID, false), domain.PluginPending},
		"left by another run":  {markerJSON(t, "some-earlier-run", true), domain.PluginPending},
		"without a run ID":     {`{"attached":true}`, domain.PluginPending},
		"half written":         {`{"run_id":"claudecode-`, domain.PluginPending},
	} {
		t.Run(name, func(t *testing.T) {
			sb := newSandbox(t, t.TempDir())
			writeMarker(t, sb, tc.marker)

			status := pluginStatusOf(t, sb)

			if status.State != tc.want {
				t.Errorf("state = %q, want %q", status.State, tc.want)
			}
		})
	}
}

func TestMod_SessionStartProvesThePluginActiveForThisRun(t *testing.T) {
	out := runMod(t, modRun{Scenario: modScenario{Steps: []modStep{{Kind: "sessionStart"}}}})

	data, err := os.ReadFile(filepath.Join(out.ControlDir, pluginMarkerFile))
	if err != nil {
		t.Fatalf("the mod left no marker: %v", err)
	}
	var marker struct {
		RunID    string `json:"run_id"`
		Attached bool   `json:"attached"`
	}
	if err := json.Unmarshal(data, &marker); err != nil {
		t.Fatalf("marker %q: %v", data, err)
	}
	if marker.RunID != "claudecode-test-run" || !marker.Attached {
		t.Errorf("marker = %+v, want this run's ID and attached", marker)
	}
	status := pluginStatusOf(t, domain.Sandbox{
		ControlDir: out.ControlDir,
		Key:        domain.RunKey{RunID: "claudecode-test-run"},
	})
	if status.State != domain.PluginActive {
		t.Errorf("state = %q, want %q", status.State, domain.PluginActive)
	}
	if len(out.ToolCalls) != 1 || !out.ToolCalls[0].ForwardedUnchanged || !out.ToolCalls[0].ResultUnchanged {
		t.Errorf("session start = %+v, want it forwarded and answered unchanged", out.ToolCalls)
	}
	assertNoHarnessFault(t, out.ControlDir)
}
