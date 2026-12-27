package claudecode

// Detection of an inactive mod. Claude Code says nothing when a plugin is
// missing or fails while loading, so the mod proves itself by leaving a marker
// when a session starts. A run the tool's own refusal ended is recognised here
// too, because Claude Code reports it as a success.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"time"

	"mosaic-agent-test/internal/domain"
)

// pluginMarkerName is the marker's file name in the control directory.
const pluginMarkerName = "plugin-active.json"

// How long a marker in conflict is read again, and how far apart.
const (
	markerRereadLimit    = 500 * time.Millisecond
	markerRereadInterval = 10 * time.Millisecond
)

// hookStoppedReason is the terminal reason of a run a hook ended.
const hookStoppedReason = "hook_stopped"

var _ domain.PluginStatusReporter = (*Adapter)(nil)

// pluginMarker is what the mod writes. The JSON names are also used by the mod.
type pluginMarker struct {
	RunID    string `json:"run_id"`
	Attached bool   `json:"attached"`
}

func pluginMarkerPath(sb domain.Sandbox) string {
	return filepath.Join(sb.ControlDir, pluginMarkerName)
}

// readMarker reads the marker file. One that cannot be opened, or holds no
// complete JSON, is in conflict with its writer and is read again for a while.
func readMarker(ctx context.Context, path string) ([]byte, error) {
	deadline := time.Now().Add(markerRereadLimit)
	for {
		data, err := os.ReadFile(path)
		if errors.Is(err, fs.ErrNotExist) || (err == nil && json.Valid(data)) || !time.Now().Before(deadline) {
			return data, err
		}
		select {
		case <-ctx.Done():
			return data, err
		case <-time.After(markerRereadInterval):
		}
	}
}

// PluginStatus implements domain.PluginStatusReporter. The mod is active only
// for a marker of this run saying it attached. Anything else is no proof: a
// marker that is absent or half written may still be on its way.
func (a *Adapter) PluginStatus(ctx context.Context, sb domain.Sandbox) (domain.PluginStatus, error) {
	pending := domain.PluginStatus{State: domain.PluginPending}

	data, err := readMarker(ctx, pluginMarkerPath(sb))
	if errors.Is(err, fs.ErrNotExist) {
		return pending, nil
	}
	if err != nil {
		return pending, fmt.Errorf("claudecode: reading the plugin marker: %w", err)
	}

	var marker pluginMarker
	if json.Unmarshal(data, &marker) != nil {
		return pending, nil
	}
	if !marker.Attached || marker.RunID == "" || marker.RunID != sb.Key.RunID {
		return pending, nil
	}
	return domain.PluginStatus{State: domain.PluginActive}, nil
}

// isHookStoppedEnvelope reports whether data is CLI JSON output, either the
// result entry alone or an array holding it, saying that a hook stopped the
// run. Anything else reports false.
func isHookStoppedEnvelope(data []byte) bool {
	type resultEntry struct {
		Type           string `json:"type"`
		TerminalReason string `json:"terminal_reason"`
	}

	var entries []resultEntry
	if err := json.Unmarshal(data, &entries); err != nil {
		var single resultEntry
		if err := json.Unmarshal(data, &single); err != nil {
			return false
		}
		entries = []resultEntry{single}
	}
	for _, e := range entries {
		if e.Type == "result" && e.TerminalReason == hookStoppedReason {
			return true
		}
	}
	return false
}
