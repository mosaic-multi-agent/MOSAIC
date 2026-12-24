package contract

import (
	"fmt"
	"testing"

	"mosaic-agent-test/internal/domain"
)

// CheckReleaseControl requires that "wait" is distinguishable from "deliver"
// and "halt", and that a waiting dispatch does not affect another.
func CheckReleaseControl(t *testing.T, cfg Config) error {
	t.Helper()

	adapter := cfg.New(t, t.TempDir())
	held, err := acceptDispatch(t, cfg, adapter, "Worker", "Worker#1")
	if err != nil {
		return fmt.Errorf("release control: %w", err)
	}
	other, err := acceptDispatch(t, cfg, adapter, "Worker", "Worker#2")
	if err != nil {
		return fmt.Errorf("release control: %w", err)
	}

	if err := expectWait(t, cfg, adapter, held); err != nil {
		return fmt.Errorf("release control: %w", err)
	}
	if err := expectDelivery(t, cfg, adapter, other, `{"note":"other"}`); err != nil {
		return fmt.Errorf("release control: %w", err)
	}
	if err := expectWait(t, cfg, adapter, held); err != nil {
		return fmt.Errorf("release control: %w", err)
	}
	if err := expectDelivery(t, cfg, adapter, held, `{"note":"held"}`); err != nil {
		return fmt.Errorf("release control: %w", err)
	}
	return nil
}

// expectWait answers d's release call "wait" and requires the harness to see
// neither a delivery nor a refusal.
func expectWait(t *testing.T, cfg Config, adapter domain.HarnessAdapter, d acceptedDispatch) error {
	t.Helper()

	got, err := answerRelease(t, cfg, adapter, d, domain.InterceptionOutcome{Kind: domain.OutcomeWait})
	if err != nil {
		return err
	}
	if got.Kind != domain.OutcomeWait {
		return fmt.Errorf("a wait answer is observed as %q", got.Kind)
	}
	if got.Reply != "" {
		return fmt.Errorf("a wait answer carries the reply %q", got.Reply)
	}
	return nil
}
