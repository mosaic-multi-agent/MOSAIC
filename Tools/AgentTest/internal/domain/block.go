package domain

import (
	"errors"
	"time"
)

// BlockSettings are the run settings for blocks.
type BlockSettings struct {
	FailedLaunches int
	LongestWait    time.Duration
	Tries          int
}

// DefaultBlockSettings are the settings used when none are given.
func DefaultBlockSettings() BlockSettings {
	return BlockSettings{FailedLaunches: 5, LongestWait: 30 * time.Minute, Tries: 15}
}

// Validate returns an error that names the first field below its minimum:
// 1 for the counts, above 0 for the wait.
func (s BlockSettings) Validate() error {
	switch {
	case s.FailedLaunches < 1:
		return errors.New("block settings: FailedLaunches must be at least 1")
	case s.LongestWait <= 0:
		return errors.New("block settings: LongestWait must be above 0")
	case s.Tries < 1:
		return errors.New("block settings: Tries must be at least 1")
	}
	return nil
}

// BlockStatus is what frontends show during a block.
type BlockStatus struct {
	Message   string    // message of the latest failed launch, never empty
	NextTry   time.Time // when the next try is due; its start while Trying
	TriesLeft int       // tries that have not started yet
	Trying    bool      // a single try is running
}
