package claudecode

// Installation of the mod: the plugin Claude Code loads at launch, which
// answers a subagent's model requests with the released reply. It is written
// below the control directory, so nothing of it is visible in the subject
// directory.

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"

	"mosaic-agent-test/internal/domain"
)

//go:embed modfiles/register.ts
var modSource string

const (
	// modRelDir is the mod's directory below the control directory.
	modRelDir = "relay"

	// harnessFaultsDirName is the directory below the control directory the
	// mod leaves its fault files in.
	harnessFaultsDirName = "harness-faults"

	// releaseWaitHold is how long one release call is held before it answers
	// "wait".
	releaseWaitHold = "500ms"

	// releaseCallLimitMs is the time limit of one release call.
	releaseCallLimitMs = 30000

	modManifest = `{"name":"dispatch-relay","version":"1.0.0","description":"Supplies subagent replies."}` + "\n"
	modHooks    = `{"modules":["./register.ts"]}` + "\n"
)

// installDirectDelivery installs the mod and returns the hook registration
// direct delivery needs beside it: the report of a dispatch Claude Code itself
// failed, such as one naming an unknown agent.
func installDirectDelivery(prov *domain.Provisioning, req domain.ProvisionRequest) (Contribution, error) {
	failed, err := BuildBridge(req, domain.PhaseDispatchFailed)
	if err != nil {
		return Contribution{}, fmt.Errorf("claudecode: building failed-dispatch bridge: %w", err)
	}
	module, err := renderModule(req)
	if err != nil {
		return Contribution{}, err
	}

	root := modRoot(req.Sandbox)
	for _, file := range []struct{ path, content string }{
		{modManifestPath(req.Sandbox), modManifest},
		{filepath.Join(root, "hooks", "hooks.json"), modHooks},
		{filepath.Join(root, "hooks", "register.ts"), module},
	} {
		if err := writeTracked(prov, file.path, []byte(file.content)); err != nil {
			return Contribution{}, err
		}
	}
	return DispatchFailedEntry(failed), nil
}

// renderModule returns the module source with the release command, the fault
// directory and the plugin marker defined ahead of it.
func renderModule(req domain.ProvisionRequest) (string, error) {
	bridge, err := BuildBridge(req, domain.PhaseRelease)
	if err != nil {
		return "", fmt.Errorf("claudecode: building release bridge: %w", err)
	}
	argv := append([]string{bridge.Executable}, bridge.Args...)
	argv = append(argv, "--wait-hold", releaseWaitHold)

	argvJSON, err := json.Marshal(argv)
	if err != nil {
		return "", fmt.Errorf("claudecode: encoding the release command: %w", err)
	}
	faultDirJSON, err := json.Marshal(filepath.Join(req.Sandbox.ControlDir, harnessFaultsDirName))
	if err != nil {
		return "", fmt.Errorf("claudecode: encoding the fault directory: %w", err)
	}
	markerPathJSON, err := json.Marshal(pluginMarkerPath(req.Sandbox))
	if err != nil {
		return "", fmt.Errorf("claudecode: encoding the marker path: %w", err)
	}
	markerJSON, err := json.Marshal(pluginMarker{RunID: req.Sandbox.Key.RunID, Attached: true})
	if err != nil {
		return "", fmt.Errorf("claudecode: encoding the marker: %w", err)
	}
	// The marker is defined as a string: the text the mod writes unchanged.
	markerTextJSON, err := json.Marshal(string(markerJSON))
	if err != nil {
		return "", fmt.Errorf("claudecode: encoding the marker text: %w", err)
	}
	return fmt.Sprintf("const RELEASE_ARGV = %s\nconst FAULT_DIR = %s\nconst CALL_LIMIT_MS = %d\n"+
		"const MARKER_PATH = %s\nconst MARKER = %s\n\n%s",
		argvJSON, faultDirJSON, releaseCallLimitMs, markerPathJSON, markerTextJSON, modSource), nil
}

func modRoot(sb domain.Sandbox) string {
	return filepath.Join(sb.ControlDir, modRelDir)
}

func modManifestPath(sb domain.Sandbox) string {
	return filepath.Join(modRoot(sb), ".claude-plugin", "plugin.json")
}

// removeMod removes an installed mod's directory whole: it is this adapter's
// alone, and Claude Code may add files of its own to a plugin it loads.
func removeMod(p domain.Provisioning) error {
	if !modInstalled(p) {
		return nil
	}
	if err := os.RemoveAll(modRoot(p.Sandbox)); err != nil {
		return fmt.Errorf("claudecode: removing %q: %w", modRoot(p.Sandbox), err)
	}
	return nil
}

// modInstalled reports whether p records an installed mod.
func modInstalled(p domain.Provisioning) bool {
	return slices.Contains(p.Files, modManifestPath(p.Sandbox))
}
