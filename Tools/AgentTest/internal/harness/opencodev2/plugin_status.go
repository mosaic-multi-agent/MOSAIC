package opencodev2

// Detection of an inactive interceptor plugin. OpenCode V2 says nothing when a
// plugin is missing or fails while loading, and silently ignores the
// replacement of a tool it does not have. The plugin therefore leaves a marker
// at the moment it replaces the subagent tool.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"mosaic-agent-test/internal/domain"
)

// pluginMarkerName is the marker's file name in the control directory.
const pluginMarkerName = "plugin-active.json"

var _ domain.PluginStatusReporter = (*Adapter)(nil)

// pluginMarker is what the plugin writes. The JSON names are also used by the
// plugin.
type pluginMarker struct {
	RunID    string `json:"run_id"`
	Attached bool   `json:"attached"`
}

func pluginMarkerPath(sb domain.Sandbox) string {
	return filepath.Join(sb.ControlDir, pluginMarkerName)
}

// PluginStatus implements domain.PluginStatusReporter. Only a marker of this
// run is proof: it shows the plugin active when the tool was replaced and
// inactive when it was not. A marker that is absent, half written or left by
// another run may still be on its way.
func (a *Adapter) PluginStatus(_ context.Context, sb domain.Sandbox) (domain.PluginStatus, error) {
	pending := domain.PluginStatus{State: domain.PluginPending}

	data, err := os.ReadFile(pluginMarkerPath(sb))
	if errors.Is(err, fs.ErrNotExist) {
		return pending, nil
	}
	if err != nil {
		return pending, fmt.Errorf("opencode-v2: reading the plugin marker: %w", err)
	}

	var marker pluginMarker
	if json.Unmarshal(data, &marker) != nil {
		return pending, nil
	}
	if marker.RunID == "" || marker.RunID != sb.Key.RunID {
		return pending, nil
	}
	if !marker.Attached {
		return domain.PluginStatus{
			State: domain.PluginInactive,
			Cause: "the OpenCode V2 interceptor plugin loaded but did not replace the subagent tool",
		}, nil
	}
	return domain.PluginStatus{State: domain.PluginActive}, nil
}
