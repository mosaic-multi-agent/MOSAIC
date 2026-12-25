package fingerprint_test

import (
	"encoding/json"
	"maps"
	"os"
	"os/exec"
	"strings"
	"testing"
)

const (
	helperEnv    = "FINGERPRINT_HELPER_PROCESS"
	helperPrefix = "fingerprints: "
)

// worldPrints returns the fingerprints of every test and of the orchestrator of
// a new world.
func worldPrints(t *testing.T) map[string]string {
	t.Helper()
	w := newTestWorld(t)
	prints := testPrints(t, w)
	prints["orchestrator"] = orchestratorPrint(t, w, "claude-code")
	return prints
}

// TestHelperProcess_PrintsFingerprints does nothing unless another test starts
// it as a separate process.
func TestHelperProcess_PrintsFingerprints(t *testing.T) {
	if os.Getenv(helperEnv) != "1" {
		t.Skip("runs only as a helper process")
	}
	data, err := json.Marshal(worldPrints(t))
	if err != nil {
		t.Fatalf("encoding fingerprints: %v", err)
	}
	os.Stdout.WriteString("\n" + helperPrefix + string(data) + "\n")
}

func TestFingerprints_AreTheSameInAnotherProcess(t *testing.T) {
	here := worldPrints(t)

	cmd := exec.Command(os.Args[0], "-test.run=^TestHelperProcess_PrintsFingerprints$", "-test.count=1")
	cmd.Env = append(os.Environ(), helperEnv+"=1")
	cmd.Dir = t.TempDir()
	output, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("helper process: %v\n%s", err, output)
	}

	var there map[string]string
	for _, line := range strings.Split(string(output), "\n") {
		if data, ok := strings.CutPrefix(strings.TrimSpace(line), helperPrefix); ok {
			if err := json.Unmarshal([]byte(data), &there); err != nil {
				t.Fatalf("decoding %q: %v", data, err)
			}
		}
	}
	if !maps.Equal(here, there) {
		t.Errorf("fingerprints in another process = %v, want %v", there, here)
	}
}
