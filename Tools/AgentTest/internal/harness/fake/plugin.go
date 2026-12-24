package fake

// The scripted plugin: Provision leaves a proof file according to the selected
// mode, and PluginStatus judges a provisioned sandbox by that file alone.

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"mosaic-agent-test/internal/domain"
)

// PluginMode selects the condition the scripted plugin is in.
type PluginMode string

const (
	PluginActive  PluginMode = ""
	PluginMissing PluginMode = "missing"
	PluginBroken  PluginMode = "broken"
)

var _ domain.PluginStatusReporter = (*Adapter)(nil)

// pluginProofName is the control directory file an active plugin proves itself
// with.
const pluginProofName = "plugin-active.json"

type pluginProof struct {
	RunID    string `json:"run_id"`
	Attached bool   `json:"attached"`
}

// writePluginProof leaves the proof the selected mode produces and returns the
// path written, or "" when a missing plugin leaves none.
func (a *Adapter) writePluginProof(sb domain.Sandbox) (string, error) {
	if a.opts.Plugin == PluginMissing {
		return "", nil
	}
	data, err := json.Marshal(pluginProof{RunID: sb.Key.RunID, Attached: a.opts.Plugin == PluginActive})
	if err != nil {
		return "", fmt.Errorf("fake: encode plugin proof: %w", err)
	}
	path := filepath.Join(sb.ControlDir, pluginProofName)
	if err := os.WriteFile(path, data, 0o644); err != nil {
		return "", fmt.Errorf("fake: write plugin proof: %w", err)
	}
	return path, nil
}

// PluginStatus implements domain.PluginStatusReporter. A sandbox that was never
// provisioned holds nothing to read, so the selected mode decides for it.
func (a *Adapter) PluginStatus(ctx context.Context, sb domain.Sandbox) (domain.PluginStatus, error) {
	if _, err := os.Stat(filepath.Join(sb.ControlDir, fakeMarkerName)); os.IsNotExist(err) {
		if a.opts.Plugin == PluginActive {
			return domain.PluginStatus{State: domain.PluginActive}, nil
		}
		return inactivePlugin("the plugin is " + string(a.opts.Plugin)), nil
	} else if err != nil {
		return domain.PluginStatus{}, fmt.Errorf("fake: stat adapter marker: %w", err)
	}

	data, err := os.ReadFile(filepath.Join(sb.ControlDir, pluginProofName))
	if os.IsNotExist(err) {
		return inactivePlugin("the plugin is missing: it left no proof that it is active"), nil
	}
	if err != nil {
		return domain.PluginStatus{}, fmt.Errorf("fake: read plugin proof: %w", err)
	}
	var proof pluginProof
	if err := json.Unmarshal(data, &proof); err != nil {
		return inactivePlugin("the plugin proof is unreadable: " + err.Error()), nil
	}
	if proof.RunID != sb.Key.RunID {
		return inactivePlugin("the plugin proof belongs to another run"), nil
	}
	if !proof.Attached {
		return inactivePlugin("the plugin is broken: it did not attach"), nil
	}
	return domain.PluginStatus{State: domain.PluginActive}, nil
}

func inactivePlugin(cause string) domain.PluginStatus {
	return domain.PluginStatus{State: domain.PluginInactive, Cause: cause}
}
