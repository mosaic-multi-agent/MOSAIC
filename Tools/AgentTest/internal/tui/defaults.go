package tui

// defaults.go defines the types that carry suite-level declared defaults and
// the provenance vocabulary that labels where a displayed value came from.
// These types support Stage 10's requirement that the repetitions setting
// displays the suite file's actual authored default (a number, not a generic
// label) and marks whether that number is a suite default or a user override.

import "mosaic-agent-test/internal/tui/screens"

// SuiteDefaults is what a suite runs when the user sets nothing.
type SuiteDefaults struct {
	// Repetitions covers every test of the suite. Nil means the counts cannot
	// be determined.
	Repetitions *screens.RepetitionRange
}

// SettingProvenance names the source of a displayed setting value.
type SettingProvenance int

const (
	// ProvenanceSuiteDefault means the value comes from the suite file's
	// declared default, resolved via Options.ResolveSuiteDefaults.
	ProvenanceSuiteDefault SettingProvenance = iota

	// ProvenanceUserOverride means the user has explicitly changed the
	// value from the default (via the TUI settings screen or a CLI flag).
	ProvenanceUserOverride

	// ProvenanceUnknown means the suite's defaults could not be resolved
	// (the resolver returned an error or is nil), so whether the displayed
	// value is a default or a user override cannot be determined.
	ProvenanceUnknown
)
