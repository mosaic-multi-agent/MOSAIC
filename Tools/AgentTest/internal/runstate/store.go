// Package runstate implements the crash-safe, lock-guarded run state
// document that is the only channel through which independent interceptor
// processes share state.
package runstate

import (
	"errors"
	"time"

	"mosaic-agent-test/internal/domain"
)

// Store is the crash-safe, lock-guarded run state document.
// Every mutation goes through Update; there is no unguarded write path.
type Store interface {
	// Initialize writes the first state document. It fails if one already
	// exists, so a second setup for the same run is a loud error.
	Initialize(s domain.RunState) error

	// Read returns the current state without taking the lock.
	// Returns ErrStateAbsent, ErrStateCorrupt or ErrStateUnreadable as
	// distinct, errors.Is-matchable conditions.
	Read() (domain.RunState, error)

	// Update performs a lock-guarded read-modify-write. mutate receives the
	// current state and returns the state to commit. The commit is atomic
	// (write-temp-then-rename), so no reader can observe a partial document
	// and an interrupted commit leaves the previous state readable.
	//
	// mutate MUST NOT perform I/O: the lock sits on the critical path of a
	// live agent turn and the guarded section is a read-modify-write of one
	// small document.
	//
	// Update waits up to AcquireTimeout for the lock and returns an error
	// wrapping ErrLockTimeout when it does not get it. It commits only while
	// the lock is still its own, and returns ErrLockLost otherwise.
	//
	// When the lock was reclaimed from a dead holder, the returned
	// UpdateResult reports it. Update does not itself write to the
	// invocation log; the caller appends the run-level record, because
	// runstate may not import invlog.
	Update(mutate func(domain.RunState) (domain.RunState, error)) (UpdateResult, error)
}

// UpdateResult is what Update reports about one lock-guarded mutation.
type UpdateResult struct {
	State         domain.RunState
	LockReclaimed bool
	PriorHolder   domain.LockInfo // populated only when LockReclaimed
}

// AcquireTimeout is the longest time one Update waits for the lock. It is long
// enough for a busy machine, and short enough that a stuck lock is reported
// before a harness ends the interceptor call (30s at the shortest), with room
// for the interceptor process to start on a loaded machine.
const AcquireTimeout = 20 * time.Second

// Distinct read conditions. Conflating them makes every later diagnosis
// wrong: absent means setup never ran, corrupt means setup ran and
// something broke.
var (
	ErrStateAbsent     = errors.New("runstate: state document absent")
	ErrStateCorrupt    = errors.New("runstate: state document corrupt")
	ErrStateUnreadable = errors.New("runstate: state document unreadable")
	ErrLockTimeout     = errors.New("runstate: lock acquisition timed out")
	ErrLockLost        = errors.New("runstate: lock was reclaimed by another holder")
)

// NewStore constructs a Store rooted at controlDir, using clock for lock
// acquisition timing.
func NewStore(controlDir string, clock domain.Clock) Store {
	return &store{controlDir: controlDir, clock: clock}
}
