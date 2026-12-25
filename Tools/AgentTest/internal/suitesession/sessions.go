// Package suitesession offers all actions on saved suites to both frontends.
package suitesession

import (
	"context"
	"errors"
	"strings"
	"time"

	"mosaic-agent-test/internal/authoring"
	"mosaic-agent-test/internal/domain"
	"mosaic-agent-test/internal/preflight"
	"mosaic-agent-test/internal/report"
	"mosaic-agent-test/internal/savedsuite"
	"mosaic-agent-test/internal/suite"
	"mosaic-agent-test/internal/suitecheck"
)

// Sessions are all actions on saved suites. Both frontends use only this
// interface; *Service implements it.
type Sessions interface {
	// Preflight validates a suite the way its run will see it.
	Preflight(in preflight.Input) (preflight.Plan, authoring.Report, error)
	// Start saves all suites and returns them as a queue. No run starts yet.
	Start(ctx context.Context, suites []NewSuite) (Queue, error)
	List() ([]savedsuite.Summary, error)
	// Check compares a saved suite with the current state and changes nothing.
	Check(ctx context.Context, id string, sel Selection) (Check, error)
	// Continue opens an unfinished or finished suite as a queue of one.
	// confirmed are the IDs of the changed tests the user agreed to restart.
	Continue(ctx context.Context, id string, sel Selection, confirmed []string) (Queue, error)
	// Report builds the report of a saved suite, partial when unfinished.
	Report(id string) (report.Result, error)
	Delete(id string) error
}

// Queue is a started session. Its suites are in use until Close.
type Queue interface {
	Suites() []QueuedSuite
	// Next runs the next suite. ok is false when none is left or the session
	// has ended.
	Next(ctx context.Context, o RunOptions) (outcome Outcome, ok bool)
	Close() error
}

// NewSuite is one suite to start.
type NewSuite struct {
	Input             preflight.Input
	Plan              preflight.Plan // result of Preflight for Input
	WorkspaceRoot     string
	Retention         domain.RetentionPolicy
	MaxConcurrentRuns int                  // 0: default
	Block             domain.BlockSettings // zero fields: defaults
}

// Selection is the harness and model the user asks for now. Empty: as saved.
type Selection struct{ HarnessID, SubjectModel string }

// Check is the result of comparing a saved suite with the current state.
type Check struct {
	suitecheck.Outcome
	Summary   savedsuite.Summary
	Remaining int // repetitions to run after a confirmed restart
}

// QueuedSuite is one suite of a queue.
type QueuedSuite struct {
	SavedSuiteID, SuiteID, SuitePath string
	Done, Planned                    int
}

// RunOptions are what a frontend supplies for one suite run.
type RunOptions struct {
	Progress domain.ProgressSink
	Pause    *suite.PauseControl
	Control  *suite.RunControl
}

// Outcome is how one suite of a queue ended.
type Outcome struct {
	Suite  QueuedSuite
	Report report.Result // partial unless End.Reason is EndComplete
	End    suite.End
}

// RefusedError says why a saved suite cannot go on.
type RefusedError struct{ Refusals []suitecheck.Refusal }

func (e *RefusedError) Error() string {
	details := make([]string, len(e.Refusals))
	for i, r := range e.Refusals {
		details[i] = r.Detail
	}
	return "suitesession: the saved suite cannot go on: " + strings.Join(details, "; ")
}

// ConfirmationError names the changed tests the user has to agree to restart.
type ConfirmationError struct{ Changed []suitecheck.ChangedTest }

func (e *ConfirmationError) Error() string {
	ids := make([]string, len(e.Changed))
	for i, c := range e.Changed {
		ids[i] = c.ID
	}
	return "suitesession: changed tests need confirmation to restart: " + strings.Join(ids, ", ")
}

// ErrNothingToRun means all repetitions are done and no test changed.
var ErrNothingToRun = errors.New("suitesession: all repetitions are done and no test changed")

// Deps are the collaborators of the service.
type Deps struct {
	Store        *savedsuite.Store
	Fingerprints Fingerprints
	Harness      HarnessFactory
	Clock        domain.Clock
	Wait         func(ctx context.Context, d time.Duration) error
	RunID        func(testID string, runNumber, attempt int) string
	ToolVersion  string
}

// Fingerprints is implemented by *fingerprint.Fingerprinter.
type Fingerprints interface {
	Agents(ctx context.Context, harnessID, catalogFolder string, tests []preflight.ResolvedTest) (map[string]string, error)
	Test(t preflight.ResolvedTest, catalogFolder, fixtureRoot string) (string, error)
}

// HarnessConfig is what a harness is bound to.
type HarnessConfig struct {
	HarnessID, WorkspaceRoot, FixtureRoot, CatalogFolder string
	Retention                                            domain.RetentionPolicy
	Progress                                             domain.ProgressSink
}

// Harness is the wired harness of one configuration.
type Harness struct {
	Runner    suite.TestRunner
	Preflight func(preflight.Input) (preflight.Plan, authoring.Report)
}

// HarnessFactory binds a configuration to the wired harness.
type HarnessFactory func(HarnessConfig) (Harness, error)
