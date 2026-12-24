package contract

import (
	"fmt"
	"testing"

	"mosaic-agent-test/internal/domain"
)

// CheckReplyLinking requires that every dispatch keeps its own non-empty,
// run-unique token across pre, release and dispatch-failed calls: two agents
// and two copies of one agent, delivered in reverse order, each get their own
// reply.
func CheckReplyLinking(t *testing.T, cfg Config) error {
	t.Helper()

	adapter := cfg.New(t, t.TempDir())
	plan := []struct{ agent, instance, reply string }{
		{"Worker", "Worker#1", `{"status_code":"SUCCESS","note":"copy"}`},
		{"Worker", "Worker#2", `{"status_code":"SUCCESS","note":"copy"}`},
		{"Reviewer", "Reviewer#1", `{"status_code":"SUCCESS","note":"first"}`},
		{"Reviewer", "Reviewer#2", `{"status_code":"SUCCESS","note":"second"}`},
	}

	var accepted []acceptedDispatch
	seen := map[string]bool{}
	for _, p := range plan {
		d, err := acceptDispatch(t, cfg, adapter, p.agent, p.instance)
		if err != nil {
			return fmt.Errorf("reply linking: %w", err)
		}
		if seen[d.token] {
			return fmt.Errorf("reply linking: token %q is used by two dispatches", d.token)
		}
		seen[d.token] = true
		accepted = append(accepted, d)
	}

	if err := checkFailureLinking(cfg, adapter, accepted[1]); err != nil {
		return fmt.Errorf("reply linking: %w", err)
	}

	for i := len(accepted) - 1; i >= 0; i-- {
		if i == 1 {
			continue // failed on the harness side; nothing is delivered
		}
		if err := expectDelivery(t, cfg, adapter, accepted[i], plan[i].reply); err != nil {
			return fmt.Errorf("reply linking: %w", err)
		}
	}
	return nil
}

// checkFailureLinking requires a harness-side failure to name only the dispatch
// that failed.
func checkFailureLinking(cfg Config, adapter domain.HarnessAdapter, d acceptedDispatch) error {
	if cfg.NativeDispatchFailed == nil {
		return fmt.Errorf("Config.NativeDispatchFailed is nil, so a harness-side failure cannot be driven")
	}
	call, err := adapter.TranslateCall(domain.PhaseDispatchFailed,
		[]byte(cfg.NativeDispatchFailed(d.native, "the harness rejected the dispatch")))
	if err != nil {
		return fmt.Errorf("dispatch-failed call: %w", err)
	}
	if call.Phase != domain.PhaseDispatchFailed {
		return fmt.Errorf("dispatch-failed call translated as phase %q", call.Phase)
	}
	if call.CorrelationToken != d.token {
		return fmt.Errorf("dispatch-failed call carries token %q, its pre call carried %q",
			call.CorrelationToken, d.token)
	}
	return nil
}
