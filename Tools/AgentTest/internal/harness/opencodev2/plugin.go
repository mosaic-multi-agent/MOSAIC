package opencodev2

// Interceptor plugin generation. The generated module is checked by running it
// under a fake host (see the plugin tests); a live V2 runtime is not needed to
// build it.

import (
	"encoding/json"
	"fmt"
	"strings"
)

// runFiles is what the plugin needs to know about its run to leave evidence.
type runFiles struct {
	faultsDir  string
	markerPath string
	runID      string
}

// generatePlugin renders the interceptor plugin for the three phase bridges
// and the run's evidence files. Pure over its inputs: equal inputs give
// byte-identical content.
func generatePlugin(pre, release, failed bridge, files runFiles) ([]byte, error) {
	literals := make([]string, 0, 3)
	for _, b := range []bridge{pre, release, failed} {
		lit, err := bridgeLiteral(b)
		if err != nil {
			return nil, err
		}
		literals = append(literals, lit)
	}
	encoded := make([]string, 0, 3)
	for _, value := range []string{files.faultsDir, files.markerPath, files.runID} {
		b, err := json.Marshal(value)
		if err != nil {
			return nil, fmt.Errorf("opencode-v2: encoding run files: %w", err)
		}
		encoded = append(encoded, string(b))
	}
	out := strings.NewReplacer(
		"__PRE__", literals[0], "__RELEASE__", literals[1], "__FAILED__", literals[2],
		"__FAULTS_DIR__", encoded[0], "__MARKER_PATH__", encoded[1], "__RUN_ID__", encoded[2],
	).Replace(pluginTemplate)
	return []byte(out), nil
}

// bridgeLiteral encodes a bridge as the JSON object literal embedded in the
// module.
func bridgeLiteral(b bridge) (string, error) {
	exec, err := json.Marshal(b.executable)
	if err != nil {
		return "", fmt.Errorf("opencode-v2: encoding bridge executable: %w", err)
	}
	args, err := json.Marshal(b.args)
	if err != nil {
		return "", fmt.Errorf("opencode-v2: encoding bridge args: %w", err)
	}
	return `{ executable: ` + string(exec) + `, args: ` + string(args) + ` }`, nil
}
