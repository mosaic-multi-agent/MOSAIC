package domain

import "time"

// RepetitionResult is one finished repetition of one test.
type RepetitionResult struct {
	TestID     string // TestDefinition.Name, the same value as RunKey.TestName
	Number     int    // repetition number from 1
	Attempts   []TestResult
	FinishedAt time.Time
}

// RunOutputKind names why the output of a run is kept.
type RunOutputKind string

const (
	OutputFailedLaunch RunOutputKind = "failed_launch"
	OutputTimeout      RunOutputKind = "timeout"
)

// RunOutput is the kept output of one run.
type RunOutput struct {
	Key      RunKey
	Kind     RunOutputKind
	ExitCode int
	Stdout   string
	Stderr   string
	Message  string
	EndedAt  time.Time
}
