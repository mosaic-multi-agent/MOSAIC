package domain

import (
	"context"
	"path/filepath"
)

// PluginStatusReporter reports whether this tool's plugin is active in a run.
type PluginStatusReporter interface {
	PluginStatus(ctx context.Context, sb Sandbox) (PluginStatus, error)
}

// PluginState is what is known about the plugin of a run.
type PluginState string

const (
	PluginPending  PluginState = "pending"  // no proof yet
	PluginActive   PluginState = "active"   // proven for this run
	PluginInactive PluginState = "inactive" // proven not to work
)

// PluginStatus is one answer of a PluginStatusReporter.
type PluginStatus struct {
	State PluginState
	Cause string // non-empty when Inactive
}

// HaltPluginInactive is the reason a dispatch is refused because the plugin is
// not proven active.
const HaltPluginInactive HaltReason = "plugin_inactive"

// DispositionInfrastructureStop is the disposition of a run the tool stopped
// because of its own failure.
const DispositionInfrastructureStop RunDisposition = "infrastructure_stop"

// InfrastructureStopName is the control directory file that asks for the run
// to be stopped. Its content is the cause, as text.
const InfrastructureStopName = "infrastructure-stop"

// HarnessFaultsDirName is the control directory folder in which a plugin leaves
// one JSON file per fault that only it can see.
const HarnessFaultsDirName = "harness-faults"

// HarnessFaultsDir is the path of the fault file folder.
func (s Sandbox) HarnessFaultsDir() string {
	return filepath.Join(s.ControlDir, HarnessFaultsDirName)
}

// InfrastructureStopPath is the path of the stop file.
func (s Sandbox) InfrastructureStopPath() string {
	return filepath.Join(s.ControlDir, InfrastructureStopName)
}
