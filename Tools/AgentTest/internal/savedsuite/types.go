// Package savedsuite keeps the state of suite executions on disk.
package savedsuite

import (
	"errors"
	"time"

	"mosaic-agent-test/internal/domain"
	"mosaic-agent-test/internal/suitecheck"
)

var (
	ErrNotFound = errors.New("savedsuite: no saved suite with this ID")
	ErrInUse    = errors.New("savedsuite: saved suite is used by a running session")
	ErrDamaged  = errors.New("savedsuite: saved suite data cannot be read")
)

// Header describes one suite execution.
type Header struct {
	ID        string // set by Create
	SuiteID   string
	StartedAt time.Time
	Subject   suitecheck.Subject
	Tests     []TestPlan // in plan order
	Inputs    Inputs

	WorkspaceRoot     string
	Retention         domain.RetentionPolicy
	MaxConcurrentRuns int
	Block             domain.BlockSettings
}

// TestPlan is what was planned for one test.
type TestPlan struct {
	suitecheck.Test
	NumericID   int
	Description string
	Layer       domain.TestLayer
	Settings    domain.RunSettings
}

// Inputs are what the suite was validated from. All paths are absolute.
type Inputs struct {
	SuitePath     string
	FixtureRoot   string
	CatalogFolder string
	Timeout       *time.Duration
	TurnLimit     *int
	Repetitions   *int
	TestIDs       []string
}

// Suite is the saved state of one suite execution.
type Suite struct {
	Header      Header
	Repetitions []domain.RepetitionResult
}

// Summary is the line of one saved suite in a list.
type Summary struct {
	ID, SuiteID, HarnessID, Model string
	SuitePath                     string // Inputs.SuitePath
	StartedAt                     time.Time
	Done, Planned                 int
	InUse                         bool
	Problem                       string
}
