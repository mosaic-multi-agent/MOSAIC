package suite

import (
	"context"
	"time"

	"mosaic-agent-test/internal/domain"
)

// Options are the collaborators and knobs one suite run needs.
type Options struct {
	Runner   TestRunner
	Progress domain.ProgressSink
	Clock    domain.Clock

	// MaxConcurrentRuns bounds how many runs of a single test are in flight at
	// once. Tests execute one at a time: the next test starts only when the
	// current one has no repetition left to do. The bound applies once a
	// warm-up run was not a failed launch; until then every run goes alone.
	//
	// 1 is strictly sequential.
	//
	// It replaces MaxConcurrentTests, which was declared, never read, and
	// carried a rationale for sequential repetitions ("overlapping samples
	// make a burst of load part of what is being measured") that does not
	// apply here: this tool asserts routing decisions, not latency or
	// throughput under load.
	//
	// Deliberately not named for "concurrency": internal/concurrency already
	// means peak collaborator invocations in flight within one run, which is
	// a different thing entirely.
	//
	// Zero selects DefaultMaxConcurrentRuns.
	MaxConcurrentRuns int

	// RunID authors the run identity for one attempt. The third
	// argument is the zero-based attempt index within the repetition:
	// 0 for the first run of a repetition in this session, one higher for
	// every further run of it.
	// Injected so evidence, log locations and golden reports are
	// reproducible in tests; each call for the same (testID,
	// runNumber) pair must produce a different id for a different
	// attempt, so the retry can get its own sandbox.
	//
	// Contract: whatever this returns MUST satisfy domain.ValidRunID,
	// because the logger bundle silently buckets anything else under
	// "unknown-run" and cost attribution then fails for a reason no
	// message names.
	RunID func(testID string, runNumber, attempt int) string

	// Retention is the run-level sandbox retention policy, decided by the
	// frontend. The concrete TestRunner this Suite is bound to (see
	// internal/runner and the composition root's wiring) is the one that
	// actually carries it into each attempt's runner.Request.Retention: a
	// TestRunner implementation binds Retention at construction alongside
	// its other per-invocation configuration, the same way it already binds
	// SelfPath and LoggerBundleDir. Recorded here so the value the suite was
	// configured with and the value reaching the runner are the same one,
	// checkable field-for-field rather than trusted by comment.
	Retention domain.RetentionPolicy

	// ToolVersion is the version of the mosaic-agent-test binary for this
	// invocation. Set on the Result returned by report.Build at the production
	// call site (Run method), not by Build itself, so Build's parameter list
	// remains unchanged. Empty means not recorded (test doubles that do not
	// supply a version, or pre-feature invocations).
	ToolVersion string

	// Pause, when non-nil, is checked by workers before picking up each new
	// work item. When paused, workers block until resumed or the context is
	// cancelled. When nil, workers never pause (backward compatible).
	//
	// The caller retains a reference to the same PauseControl it passes here,
	// enabling external triggering (TUI keybinding, CLI signal) without the
	// suite needing to know about frontends.
	Pause *PauseControl

	// Done are repetitions finished in earlier sessions.
	Done []domain.RepetitionResult

	// Recorder may be nil: nothing is saved.
	Recorder Recorder

	// Control may be nil: only ctx can stop the suite.
	Control *RunControl

	// CheckSubject, when set, is called before the first run and before runs
	// start again after a pause, and before every try of a block. An error stops
	// the suite.
	CheckSubject func(ctx context.Context) error

	// StartedAt is the start time in the report. Zero: the time Run is called.
	StartedAt time.Time

	// SavedSuiteID is put into the report.
	SavedSuiteID string

	// Block are the block settings. A zero field selects its default.
	Block domain.BlockSettings

	// Wait waits for d or until ctx ends. Nil: real time.
	Wait func(ctx context.Context, d time.Duration) error
}
