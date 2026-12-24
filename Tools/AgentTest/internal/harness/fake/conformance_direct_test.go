package fake_test

// The scripted adapter meets all four direct delivery abilities, and these are
// the seams the conformance suite drives them through.

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"mosaic-agent-test/internal/domain"
	"mosaic-agent-test/internal/harness/contract"
	"mosaic-agent-test/internal/harness/fake"
)

// pluginProofName is the proof file a provisioned scripted plugin leaves in the
// control directory.
const pluginProofName = "plugin-active.json"

func nativeRelease(token string) json.RawMessage {
	b, _ := json.Marshal(map[string]string{"phase": "release", "token": token})
	return b
}

func nativeDispatchFailed(token, reason string) json.RawMessage {
	b, _ := json.Marshal(map[string]string{"phase": "dispatch_failed", "token": token, "reason": reason})
	return b
}

// arrangePlugin changes the proof file of a provisioned sandbox.
func arrangePlugin(t *testing.T, sb domain.Sandbox, c contract.PluginCondition) {
	t.Helper()
	path := filepath.Join(sb.ControlDir, pluginProofName)
	var content string
	switch c {
	case contract.PluginWorking:
		return
	case contract.PluginMissing:
		if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
			t.Fatalf("removing the plugin proof: %v", err)
		}
		return
	case contract.PluginBroken:
		content = `{"run_id":"` + sb.Key.RunID + `","attached":false}`
	case contract.PluginOfOtherRun:
		content = `{"run_id":"some-other-run","attached":true}`
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("writing the plugin proof: %v", err)
	}
}

// deliverObserve reads a reply, taking the delivered text from the body.
func deliverObserve(t *testing.T, native []byte) contract.ObservedEffect {
	t.Helper()
	effect := conformanceObserve(t, native)
	if effect.Kind == domain.OutcomeDeliver {
		var w wireReply
		if err := json.Unmarshal(native, &w); err != nil {
			t.Fatalf("deliverObserve: %v", err)
		}
		if err := json.Unmarshal(w.Body, &effect.Reply); err != nil {
			t.Fatalf("deliverObserve: the body of a delivery is not a JSON string: %s", w.Body)
		}
	}
	return effect
}

func directConfig() contract.Config {
	cfg := newConformanceConfig()
	cfg.Observe = deliverObserve
	return cfg
}

func TestConformance_DirectDelivery(t *testing.T) {
	cfg := directConfig()
	for name, check := range map[string]func(*testing.T, contract.Config) error{
		"supply":    contract.CheckReplySupply,
		"linking":   contract.CheckReplyLinking,
		"release":   contract.CheckReleaseControl,
		"detection": contract.CheckPluginDetection,
	} {
		t.Run(name, func(t *testing.T) {
			if err := check(t, cfg); err != nil {
				t.Error(err)
			}
		})
	}
}

// The whole suite, so that the ability checks are also reached the way every
// adapter reaches them.
func TestConformance_DirectDeliverySuite(t *testing.T) {
	contract.Run(t, directConfig())
}

func TestDeprovision_RemovesThePluginProof(t *testing.T) {
	a := fake.New(fake.Options{Plugin: fake.PluginActive})
	sb := fakeSandbox(t, t.TempDir())
	prov, err := a.Provision(context.Background(), domain.ProvisionRequest{Sandbox: sb})
	if err != nil {
		t.Fatalf("Provision: %v", err)
	}
	proof := filepath.Join(sb.ControlDir, pluginProofName)
	if _, err := os.Stat(proof); err != nil {
		t.Fatalf("Provision left no plugin proof: %v", err)
	}

	if err := a.Deprovision(context.Background(), prov); err != nil {
		t.Fatalf("Deprovision: %v", err)
	}

	if _, err := os.Stat(proof); !os.IsNotExist(err) {
		t.Errorf("stat of the plugin proof after Deprovision = %v, want not exist", err)
	}
}

func TestPluginStatus_FollowsTheSelectedMode(t *testing.T) {
	cases := []struct {
		mode   fake.PluginMode
		active bool
	}{
		{fake.PluginActive, true},
		{fake.PluginMissing, false},
		{fake.PluginBroken, false},
	}
	for _, c := range cases {
		t.Run("mode "+string(c.mode), func(t *testing.T) {
			a := fake.New(fake.Options{Plugin: c.mode})
			sb := fakeSandbox(t, t.TempDir())
			if _, err := a.Provision(context.Background(), domain.ProvisionRequest{Sandbox: sb}); err != nil {
				t.Fatalf("Provision: %v", err)
			}

			status, err := a.PluginStatus(context.Background(), sb)

			if err != nil {
				t.Fatalf("PluginStatus: %v", err)
			}
			if got := status.State == domain.PluginActive; got != c.active {
				t.Errorf("state = %q, want active = %v", status.State, c.active)
			}
			if status.State == domain.PluginInactive && status.Cause == "" {
				t.Error("an inactive plugin has no cause")
			}
		})
	}
}

// Without a provisioned sandbox there is nothing to read, and the mode alone
// decides.
func TestPluginStatus_UnprovisionedSandboxFollowsTheMode(t *testing.T) {
	sb := fakeSandbox(t, t.TempDir())

	working, err := fake.New(fake.Options{}).PluginStatus(context.Background(), sb)
	if err != nil {
		t.Fatalf("PluginStatus: %v", err)
	}
	broken, err := fake.New(fake.Options{Plugin: fake.PluginBroken}).PluginStatus(context.Background(), sb)
	if err != nil {
		t.Fatalf("PluginStatus: %v", err)
	}

	if working.State != domain.PluginActive || broken.State == domain.PluginActive {
		t.Errorf("states = %q and %q, want active and not active", working.State, broken.State)
	}
}
