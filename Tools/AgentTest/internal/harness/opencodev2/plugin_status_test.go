package opencodev2_test

// Proof that the interceptor plugin is active. OpenCode V2 says nothing when a
// plugin is missing or fails while loading, and ignores the replacement of a
// tool it does not have. The plugin therefore leaves a marker at the moment it
// replaces the subagent tool, and only a marker of this run saying it attached
// counts.

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"mosaic-agent-test/internal/domain"
	"mosaic-agent-test/internal/harness/contract"
	"mosaic-agent-test/internal/harness/opencodev2"
)

// pluginMarkerFile is the marker's name in the control directory.
const pluginMarkerFile = "plugin-active.json"

type pluginMarker struct {
	RunID    string `json:"run_id"`
	Attached bool   `json:"attached"`
}

func writeMarker(t *testing.T, sb domain.Sandbox, content string) {
	t.Helper()
	writeTestFile(t, filepath.Join(sb.ControlDir, pluginMarkerFile), content)
}

func markerJSON(t *testing.T, runID string, attached bool) string {
	t.Helper()
	b, err := json.Marshal(pluginMarker{RunID: runID, Attached: attached})
	if err != nil {
		t.Fatalf("marshal marker: %v", err)
	}
	return string(b)
}

func parseMarker(t *testing.T, content string) pluginMarker {
	t.Helper()
	var marker pluginMarker
	if err := json.Unmarshal([]byte(content), &marker); err != nil {
		t.Fatalf("marker %q: %v", content, err)
	}
	return marker
}

// conformanceArrangePlugin leaves in sb what the plugin in condition c would.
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
	var adapter domain.HarnessAdapter = opencodev2.New(opencodev2.Options{})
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

// assertInactiveNamingThePlugin requires a proven failure whose cause says that
// the plugin is what failed.
func assertInactiveNamingThePlugin(t *testing.T, status domain.PluginStatus) {
	t.Helper()
	if status.State != domain.PluginInactive {
		t.Errorf("state = %q, want %q", status.State, domain.PluginInactive)
	}
	if !strings.Contains(strings.ToLower(status.Cause), "plugin") {
		t.Errorf("cause = %q, want it to name the plugin", status.Cause)
	}
}

func TestPluginStatus_ProvisionedPluginThatNeverStartedIsPending(t *testing.T) {
	sb := newSandbox(t, t.TempDir())
	provisionInterceptor(t, sb, minimalProvisionRequest(sb))

	status := pluginStatusOf(t, sb)

	if status.State != domain.PluginPending {
		t.Errorf("state = %q, want %q", status.State, domain.PluginPending)
	}
}

func TestPluginStatus_MarkerDecidesTheState(t *testing.T) {
	const runID = "opencodev2-test-run"
	for name, tc := range map[string]struct {
		marker string
		want   domain.PluginState
	}{
		"attached in this run": {markerJSON(t, runID, true), domain.PluginActive},
		"tool not replaced":    {markerJSON(t, runID, false), domain.PluginInactive},
		"left by another run":  {markerJSON(t, "some-earlier-run", true), domain.PluginPending},
		"without a run ID":     {`{"attached":true}`, domain.PluginPending},
		"half written":         {`{"run_id":"opencodev2-`, domain.PluginPending},
	} {
		t.Run(name, func(t *testing.T) {
			sb := newSandbox(t, t.TempDir())
			writeMarker(t, sb, tc.marker)

			status := pluginStatusOf(t, sb)

			if status.State != tc.want {
				t.Errorf("state = %q, want %q", status.State, tc.want)
			}
			if tc.want == domain.PluginInactive {
				assertInactiveNamingThePlugin(t, status)
			}
		})
	}
}

func TestPluginRuns_ProvesItselfActiveAtTheMomentItReplacesTheTool(t *testing.T) {
	t.Parallel()

	out := runPlugin(t, accepting())

	if out.MarkerBeforeReplace {
		t.Error("the marker exists before the tool is replaced")
	}
	if out.MarkerAtReplace == "" {
		t.Fatal("no marker when the tool had just been replaced")
	}
	marker := parseMarker(t, out.MarkerAtReplace)
	if marker.RunID != out.Sandbox.Key.RunID || !marker.Attached {
		t.Errorf("marker = %+v, want this run's ID and attached", marker)
	}
	if status := pluginStatusOf(t, out.Sandbox); status.State != domain.PluginActive {
		t.Errorf("state = %q, want %q", status.State, domain.PluginActive)
	}
}

func TestPluginRuns_WithoutASubagentToolIsReportedInactive(t *testing.T) {
	t.Parallel()
	run := accepting()
	run.Scenario.NoSubagentTool = true

	out := runPlugin(t, run)

	data, err := os.ReadFile(filepath.Join(out.ControlDir, pluginMarkerFile))
	if err != nil {
		t.Fatalf("a loaded plugin that found no tool left no marker: %v", err)
	}
	marker := parseMarker(t, string(data))
	if marker.RunID != out.Sandbox.Key.RunID || marker.Attached {
		t.Errorf("marker = %+v, want this run's ID and not attached", marker)
	}
	assertInactiveNamingThePlugin(t, pluginStatusOf(t, out.Sandbox))
}

func TestPluginRuns_ThatNeverReplacesTheToolIsNeverReportedActive(t *testing.T) {
	t.Parallel()
	for name, host := range map[string]pluginScenario{
		"no tool host":           {NoToolHost: true},
		"editor callback unused": {TransformNeverRuns: true},
	} {
		host := host
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			run := accepting()
			run.Scenario = host

			out := runPlugin(t, run)

			if status := pluginStatusOf(t, out.Sandbox); status.State == domain.PluginActive {
				t.Errorf("state = %q although the tool was not replaced", status.State)
			}
		})
	}
}
