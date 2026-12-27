package opencodev2_test

// Writing the marker while the file is in conflict: a short conflict is got
// past, a lasting one is one fault that names the marker, and the marker is
// never trusted more than before.

import (
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"mosaic-agent-test/internal/domain"
	"mosaic-agent-test/internal/harness/contract"
)

const (
	markerFaultPrefix = "the plugin marker could not be written: "
	clearingFailMS    = 400
	// givingUpLimitMS is the 2 s the plugin may keep trying, with room to spare.
	givingUpLimitMS = 2500
)

// markerConflict gives the node arguments and environment that make writing the
// marker fail for failMS, or none when failMS is 0.
func markerConflict(t *testing.T, failMS int, markerPath, attemptLog string) (args, env []string) {
	t.Helper()
	if failMS == 0 {
		return nil, nil
	}
	preload := filepath.ToSlash(testdataPath(t, "plugin_driver", "marker_conflict.mjs"))
	module := url.URL{Scheme: "file", Path: "/" + strings.TrimPrefix(preload, "/")}
	return []string{"--import", module.String()}, []string{
		"MARKER_CONFLICT_PATH=" + markerPath,
		"MARKER_CONFLICT_MS=" + strconv.Itoa(failMS),
		"MARKER_CONFLICT_LOG=" + attemptLog,
	}
}

func readAttempts(t *testing.T, path string) []int64 {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	var attempts []int64
	for _, line := range strings.Fields(string(data)) {
		at, err := strconv.ParseInt(line, 10, 64)
		if err != nil {
			t.Fatalf("attempt log line %q: %v", line, err)
		}
		attempts = append(attempts, at)
	}
	return attempts
}

// conflictedRun sets the plugin up while writing its marker fails for failMS,
// and leaves it time to finish trying.
func conflictedRun(t *testing.T, failMS int, noSubagentTool bool) pluginOutcome {
	t.Helper()
	run := accepting(pause(3000))
	run.MarkerFailMS = failMS
	run.Scenario.NoSubagentTool = noSubagentTool

	out := runPlugin(t, run)

	if len(out.MarkerAttempts) == 0 {
		t.Fatal("the conflict was not exercised: no attempt to write the marker was seen")
	}
	return out
}

var markerKinds = map[string]struct {
	noSubagentTool bool
	want           domain.PluginState
}{
	"attached":     {false, domain.PluginActive},
	"not attached": {true, domain.PluginInactive},
}

func TestPluginMarker_ConflictThatClearsLeavesTheMarkerAndNoFault(t *testing.T) {
	t.Parallel()
	for name, kind := range markerKinds {
		kind := kind
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			out := conflictedRun(t, clearingFailMS, kind.noSubagentTool)

			assertNoHarnessFault(t, out)
			data, err := os.ReadFile(filepath.Join(out.ControlDir, pluginMarkerFile))
			if err != nil {
				t.Fatalf("no marker after the conflict cleared: %v", err)
			}
			marker := parseMarker(t, string(data))
			if marker.RunID != out.Sandbox.Key.RunID || marker.Attached == kind.noSubagentTool {
				t.Errorf("marker = %+v, want this run's ID and attached %v", marker, !kind.noSubagentTool)
			}
			if status := pluginStatusOf(t, out.Sandbox); status.State != kind.want {
				t.Errorf("state = %q, want %q", status.State, kind.want)
			}
		})
	}
}

func TestPluginMarker_ThatCanNeverBeWrittenIsOneFaultNamingIt(t *testing.T) {
	t.Parallel()
	for name, kind := range markerKinds {
		kind := kind
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			out := conflictedRun(t, -1, kind.noSubagentTool)

			faults := harnessFaults(t, out)
			if len(faults) != 1 {
				t.Fatalf("faults = %v, want exactly one", faults)
			}
			cause, _ := faults[0]["cause"].(string)
			if faults[0]["token"] != "" || !strings.HasPrefix(cause, markerFaultPrefix) ||
				!strings.Contains(cause, "EPERM") {
				t.Errorf("fault = %v, want an empty token and a cause %q ending with the last error",
					faults[0], markerFaultPrefix)
			}
			span := out.MarkerAttempts[len(out.MarkerAttempts)-1] - out.MarkerAttempts[0]
			if span > givingUpLimitMS {
				t.Errorf("still trying after %d ms, want at most %d", span, givingUpLimitMS)
			}
			if status := pluginStatusOf(t, out.Sandbox); status.State == domain.PluginActive {
				t.Errorf("state = %q without a marker", status.State)
			}
		})
	}
}

// Another process reads the marker all the time, which on Windows makes
// renaming over it fail while it is open.
func TestPluginMarker_EveryWriteSucceedsUnderConstantReading(t *testing.T) {
	t.Parallel()
	const writes = 200
	var stopReading func() int
	run := accepting()
	run.Scenario.RepeatSetups = writes
	run.Scenario.TransformDelayMS = 1
	run.BeforeStart = func(markerPath string) {
		stopReading = contract.ReadConstantly(markerPath)
		t.Cleanup(func() { stopReading() })
	}

	out := runPlugin(t, run)

	reads := stopReading()
	if out.Edits != writes+1 {
		t.Fatalf("the marker was written %d times, want %d", out.Edits, writes+1)
	}
	if reads == 0 {
		t.Fatal("the reader never saw the marker")
	}
	assertNoHarnessFault(t, out)
	if status := pluginStatusOf(t, out.Sandbox); status.State != domain.PluginActive {
		t.Errorf("state = %q, want %q", status.State, domain.PluginActive)
	}
}
