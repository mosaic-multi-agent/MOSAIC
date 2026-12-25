package cli

// The block flags have equivalents among the TUI's settings.

import (
	"slices"
	"testing"
)

func TestCLITUIParity_BlockFlags_AreInParityDeclaration(t *testing.T) {
	for _, flag := range []string{"block-after", "block-max-wait", "block-tries"} {
		if !slices.Contains(TUIParityFlags, flag) {
			t.Errorf("TUIParityFlags lacks %q", flag)
		}
	}
}
