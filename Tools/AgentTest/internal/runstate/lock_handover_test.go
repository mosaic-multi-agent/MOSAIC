package runstate_test

// The lock changes hands between a process inspecting a dead holder's lock and
// trying to take it over. The order is forced through the store's seam.

import (
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"mosaic-agent-test/internal/domain"
	"mosaic-agent-test/internal/runstate"
)

const deadHolderPID = 999999991

func plantDeadHolder(t *testing.T, dir string, at time.Time) {
	t.Helper()
	writeLockFile(t, dir, domain.LockInfo{PID: deadHolderPID, Host: "nowhere", AcquiredAt: at, ControlDir: dir, Nonce: "dead"})
}

func TestUpdate_ANewHolderKeepsTheLockThatChangedHandsAfterInspection(t *testing.T) {
	clock := newFakeClock()
	store, dir := newInitializedStore(t, clock)
	plantDeadHolder(t, dir, clock.Now())
	var once sync.Once
	stop := func() {}
	runstate.SetBeforeTakeover(store, func() {
		once.Do(func() {
			removeLockFile(t, dir)
			writeLockFile(t, dir, livingHolder(dir, "new-holder", clock.Now()))
			stop = clock.startTicking(100 * time.Millisecond)
		})
	})

	_, err := store.Update(setSequence(1))
	stop()

	if !errors.Is(err, runstate.ErrLockTimeout) {
		t.Fatalf("err = %v, want ErrLockTimeout: the new holder never released", err)
	}
	assertLockHeldBy(t, dir, "new-holder")
	if got := readSequence(t, store); got != 0 {
		t.Errorf("SequenceCounter = %d, want the state untouched", got)
	}
}

// rivalTakeover lets a second store take the dead holder's lock and hold it for
// a moment, at the point where the late store is about to take it over.
type rivalTakeover struct {
	holding atomic.Bool
	done    chan struct{}
	result  runstate.UpdateResult
	err     error
}

func (r *rivalTakeover) run(rival runstate.Store, inside chan<- struct{}) {
	defer close(r.done)
	r.result, r.err = rival.Update(func(s domain.RunState) (domain.RunState, error) {
		r.holding.Store(true)
		close(inside)
		time.Sleep(200 * time.Millisecond)
		s.SequenceCounter++
		r.holding.Store(false)
		return s, nil
	})
}

func TestUpdate_ALateTakeoverWaitsForTheProcessThatTookOverFirst(t *testing.T) {
	clock := newFakeClock()
	late, dir := newInitializedStore(t, clock)
	plantDeadHolder(t, dir, clock.Now())
	rival := &rivalTakeover{done: make(chan struct{})}
	var once sync.Once
	runstate.SetBeforeTakeover(late, func() {
		once.Do(func() {
			inside := make(chan struct{})
			go rival.run(runstate.NewStore(dir, clock), inside)
			select {
			case <-inside:
			case <-time.After(5 * time.Second):
				t.Error("the first process never took over the dead holder's lock")
			}
		})
	})

	overlapped := false
	result, err := late.Update(func(s domain.RunState) (domain.RunState, error) {
		overlapped = rival.holding.Load()
		s.SequenceCounter++
		return s, nil
	})
	select {
	case <-rival.done:
	case <-time.After(10 * time.Second):
		t.Fatalf("the first process never finished: the takeover seam was not reached (late Update: %v)", err)
	}

	if err != nil || rival.err != nil {
		t.Fatalf("late Update: %v, first Update: %v, want both to succeed", err, rival.err)
	}
	if overlapped {
		t.Error("the late process took the lock away from the living new holder")
	}
	if !rival.result.LockReclaimed || result.LockReclaimed {
		t.Errorf("LockReclaimed: first = %v, late = %v, want exactly the first", rival.result.LockReclaimed, result.LockReclaimed)
	}
	if got := readSequence(t, late); got != 2 {
		t.Errorf("SequenceCounter = %d, want 2: an update was lost", got)
	}
}
