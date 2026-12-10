package domain

// RetryKind marks a dispatch step the engine produced as a mechanical
// re-dispatch of the same assignment.
type RetryKind string

const (
	RetryNone            RetryKind = ""
	RetryPartiallyDone   RetryKind = "partially-done"
	RetryToolUnavailable RetryKind = "tool-unavailable" // BLOCKED E501, Tier 1
	// RetryScheduleDefect marks the Runner's own re-dispatch of the row that
	// produced a defective block schedule. Mechanical: the anti-loop guard
	// does not count it.
	RetryScheduleDefect RetryKind = "schedule-defect"
	// RetryHarnessError marks the engine's mechanical re-dispatch after a
	// HARNESS_ERROR attempt. Mechanical: the anti-loop guard does not count it.
	RetryHarnessError RetryKind = "harness-error"
	// RetryRawTextBypass marks the immediate one-shot re-run of a dispatch whose
	// answer was unparseable or empty. It is never an engine step; it labels the
	// retry a pending in-run request replaces.
	RetryRawTextBypass RetryKind = "raw-text-bypass"
)
