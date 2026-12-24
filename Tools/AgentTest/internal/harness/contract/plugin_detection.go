package contract

import (
	"fmt"
	"testing"

	"mosaic-agent-test/internal/domain"
)

// CheckPluginDetection requires that a working plugin is reported active, and
// that a missing plugin, a broken one and proof left by another run never are.
func CheckPluginDetection(t *testing.T, cfg Config) error {
	t.Helper()

	if _, ok := cfg.New(t, t.TempDir()).(domain.PluginStatusReporter); !ok {
		return fmt.Errorf("plugin detection: the adapter is not a domain.PluginStatusReporter")
	}
	if cfg.ArrangePlugin == nil {
		return fmt.Errorf("plugin detection: Config.ArrangePlugin is nil, so no plugin condition can be arranged")
	}

	conditions := []PluginCondition{PluginWorking, PluginMissing, PluginBroken, PluginOfOtherRun}
	for _, c := range conditions {
		status, err := pluginStatusUnder(t, cfg, c)
		if err != nil {
			return fmt.Errorf("plugin detection: %s: %w", c, err)
		}
		if active := status.State == domain.PluginActive; active != (c == PluginWorking) {
			return fmt.Errorf("plugin detection: %s plugin reported %q", c, status.State)
		}
		if status.State == domain.PluginInactive && status.Cause == "" {
			return fmt.Errorf("plugin detection: %s plugin reported inactive without a cause", c)
		}
	}
	return nil
}

// pluginStatusUnder provisions a fresh sandbox, arranges c in it and asks the
// adapter for the plugin status.
func pluginStatusUnder(t *testing.T, cfg Config, c PluginCondition) (domain.PluginStatus, error) {
	t.Helper()

	dir := t.TempDir()
	adapter := cfg.New(t, dir)
	reporter, ok := adapter.(domain.PluginStatusReporter)
	if !ok {
		return domain.PluginStatus{}, fmt.Errorf("the adapter is not a domain.PluginStatusReporter")
	}
	sb := newSandbox(t, dir)
	prov, err := adapter.Provision(testContext(), buildProvisionRequest(sb, cfg.Subject))
	if err != nil {
		return domain.PluginStatus{}, fmt.Errorf("Provision: %w", err)
	}
	t.Cleanup(func() { _ = adapter.Deprovision(testContext(), prov) })

	cfg.ArrangePlugin(t, sb, c)
	return reporter.PluginStatus(testContext(), sb)
}
