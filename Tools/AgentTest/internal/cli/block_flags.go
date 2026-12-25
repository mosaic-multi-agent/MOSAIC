package cli

// The run options that set how a block is ridden out.

import (
	"fmt"
	"strconv"
	"time"

	"mosaic-agent-test/internal/domain"
)

// resolveBlockSettings reads the --block-* flags. A flag that is absent leaves
// its field zero, which selects the default.
func resolveBlockSettings(inv parsedInvocation) (domain.BlockSettings, error) {
	var s domain.BlockSettings
	var err error
	if s.FailedLaunches, err = blockCount(inv, "block-after"); err != nil {
		return s, err
	}
	if s.Tries, err = blockCount(inv, "block-tries"); err != nil {
		return s, err
	}
	if v, ok := inv.flags["block-max-wait"]; ok {
		d, err := time.ParseDuration(v)
		if err != nil || d <= 0 {
			return s, usageError{fmt.Sprintf("invalid --block-max-wait value %q: must be a duration above 0, such as 30m", v)}
		}
		s.LongestWait = d
	}
	return s, nil
}

// blockCount reads a whole number from 1, zero when the flag is absent.
func blockCount(inv parsedInvocation, name string) (int, error) {
	v, ok := inv.flags[name]
	if !ok {
		return 0, nil
	}
	n, err := strconv.Atoi(v)
	if err != nil || n < 1 {
		return 0, usageError{fmt.Sprintf("invalid --%s value %q: must be an integer >= 1", name, v)}
	}
	return n, nil
}
