package tui

// The screens and setting kinds of the stop choice and the block settings.

const (
	// ScreenStopChoice asks how a running session is to be stopped.
	ScreenStopChoice Screen = "stop_choice"
	// ScreenBlockAfter, ScreenBlockMaxWait and ScreenBlockTries edit the block
	// settings.
	ScreenBlockAfter   Screen = "block_after"
	ScreenBlockMaxWait Screen = "block_max_wait"
	ScreenBlockTries   Screen = "block_tries"
)

const (
	SettingBlockAfter   SettingKind = "block_after"    // --block-after
	SettingBlockMaxWait SettingKind = "block_max_wait" // --block-max-wait
	SettingBlockTries   SettingKind = "block_tries"    // --block-tries
)
