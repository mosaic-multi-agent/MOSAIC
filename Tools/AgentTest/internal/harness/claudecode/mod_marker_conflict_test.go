package claudecode_test

// Writing the marker while the host's file writing fails: a short conflict is
// got past, a lasting one is one fault that names the marker, and the session
// goes on either way.

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"mosaic-agent-test/internal/domain"
	"mosaic-agent-test/internal/harness/contract"
)

const (
	markerFaultPrefix = "the plugin marker could not be written: "
	markerFaultFile   = "plugin-marker.json"
	clearingFailMs    = 400
	// givingUpLimitMs is the 2 s the mod may keep trying, with room to spare.
	givingUpLimitMs = 2500
)

// conflictedSession starts a session while writing the marker fails for failMs,
// and leaves the mod time to finish trying.
func conflictedSession(t *testing.T, failMs int, failFaultWrites bool) modOutcome {
	t.Helper()
	out := runMod(t, modRun{Scenario: modScenario{
		MarkerFailMs:    failMs,
		FailFaultWrites: failFaultWrites,
		Steps:           []modStep{{Kind: "sessionStart"}, {Kind: "sleep", Ms: 3000}},
	}})
	if len(out.MarkerAttempts) == 0 {
		t.Fatal("the conflict was not exercised: no write of the marker was seen")
	}
	if len(out.ToolCalls) != 1 || !out.ToolCalls[0].ForwardedUnchanged || !out.ToolCalls[0].ResultUnchanged {
		t.Errorf("session start = %+v, want it forwarded and answered unchanged", out.ToolCalls)
	}
	return out
}

func statusAfter(t *testing.T, controlDir string) domain.PluginState {
	t.Helper()
	return pluginStatusOf(t, domain.Sandbox{
		ControlDir: controlDir,
		Key:        domain.RunKey{RunID: "claudecode-test-run"},
	}).State
}

func TestMod_MarkerConflictThatClearsLeavesTheMarkerAndNoFault(t *testing.T) {
	out := conflictedSession(t, clearingFailMs, false)

	assertNoHarnessFault(t, out.ControlDir)
	if state := statusAfter(t, out.ControlDir); state != domain.PluginActive {
		t.Errorf("state = %q, want %q", state, domain.PluginActive)
	}
}

func TestMod_MarkerThatCanNeverBeWrittenIsOneFaultNamingIt(t *testing.T) {
	out := conflictedSession(t, -1, false)

	files := harnessFaultFiles(t, out.ControlDir)
	if len(files) != 1 || filepath.Base(files[0]) != markerFaultFile {
		t.Fatalf("fault files = %v, want only %s", files, markerFaultFile)
	}
	fault := harnessFaults(t, out.ControlDir)[0]
	if fault.Token != "" || !strings.HasPrefix(fault.Cause, markerFaultPrefix) ||
		!strings.Contains(fault.Cause, "EPERM") {
		t.Errorf("fault = %+v, want an empty token and a cause %q ending with the last error",
			fault, markerFaultPrefix)
	}
	span := out.MarkerAttempts[len(out.MarkerAttempts)-1] - out.MarkerAttempts[0]
	if span > givingUpLimitMs {
		t.Errorf("still trying after %d ms, want at most %d", span, givingUpLimitMs)
	}
	if state := statusAfter(t, out.ControlDir); state == domain.PluginActive {
		t.Errorf("state = %q without a marker", state)
	}
}

func TestMod_SessionGoesOnWhenTheMarkerFaultCannotBeWritten(t *testing.T) {
	out := conflictedSession(t, -1, true)

	if !slices.Contains(out.RejectedFaultWrites, markerFaultFile) {
		t.Errorf("rejected fault writes = %v, want an attempt to write %s",
			out.RejectedFaultWrites, markerFaultFile)
	}
	assertNoHarnessFault(t, out.ControlDir)
}

func TestMod_EveryMarkerWriteSucceedsUnderConstantReading(t *testing.T) {
	const writes = 200
	steps := make([]modStep, writes)
	for i := range steps {
		steps[i] = modStep{Kind: "sessionStart"}
	}
	var stopReading func() int

	out := runMod(t, modRun{
		Scenario: modScenario{Steps: steps},
		BeforeStart: func(markerPath string) {
			stopReading = contract.ReadConstantly(markerPath)
			t.Cleanup(func() { stopReading() })
		},
	})

	if reads := stopReading(); reads == 0 {
		t.Fatal("the reader never saw the marker")
	}
	if out.MarkerWrites != writes || out.MarkerWriteFailures != 0 {
		t.Errorf("marker writes = %d succeeded and %d failed, want %d and 0",
			out.MarkerWrites, out.MarkerWriteFailures, writes)
	}
	assertNoHarnessFault(t, out.ControlDir)
	if _, err := os.Stat(filepath.Join(out.ControlDir, pluginMarkerFile)); err != nil {
		t.Fatalf("no marker: %v", err)
	}
	if state := statusAfter(t, out.ControlDir); state != domain.PluginActive {
		t.Errorf("state = %q, want %q", state, domain.PluginActive)
	}
}
