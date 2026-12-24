package contract

import (
	"fmt"
	"testing"

	"mosaic-agent-test/internal/domain"
)

// awkwardReply holds the characters a careless encoding changes: quotes, line
// breaks, tabs, white space, angle brackets, ampersands and non-ASCII text.
const awkwardReply = "{ \"status_code\" : \"SUCCESS\",\n\t\"note\": \"<a&b> \u00e9\u4e2d\U0001F600 \\\"q\\\"\" }\n"

// CheckReplySupply requires that a delivered reply reaches the harness exactly
// as given, and that a refusal is seen as a refusal.
func CheckReplySupply(t *testing.T, cfg Config) error {
	t.Helper()

	adapter := cfg.New(t, t.TempDir())
	d, err := acceptDispatch(t, cfg, adapter, "Worker", "Worker#1")
	if err != nil {
		return fmt.Errorf("reply supply: %w", err)
	}
	if err := expectDelivery(t, cfg, adapter, d, awkwardReply); err != nil {
		return fmt.Errorf("reply supply: %w", err)
	}

	refused, err := acceptDispatch(t, cfg, adapter, "Worker", "Worker#2")
	if err != nil {
		return fmt.Errorf("reply supply: %w", err)
	}
	got, err := answerRelease(t, cfg, adapter, refused, domain.InterceptionOutcome{
		Kind:       domain.OutcomeHalt,
		HaltReason: domain.HaltDispatchClosed,
		Message:    "This operation could not be completed.",
	})
	if err != nil {
		return fmt.Errorf("reply supply: %w", err)
	}
	if got.Kind != domain.OutcomeHalt {
		return fmt.Errorf("reply supply: a refusal is observed as %q", got.Kind)
	}
	return nil
}
