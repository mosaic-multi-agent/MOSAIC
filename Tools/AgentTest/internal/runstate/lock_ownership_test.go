package runstate_test

// A process that lost its lock commits nothing and removes no other lock. The
// loss is forced by replacing the lock file inside mutate.

import (
	"errors"
	"testing"

	"mosaic-agent-test/internal/domain"
	"mosaic-agent-test/internal/runstate"
)

func TestUpdate_AFormerHolderCannotOverwriteANewerUpdate(t *testing.T) {
	clock := newFakeClock()
	store, dir := newInitializedStore(t, clock)
	other := runstate.NewStore(dir, clock)

	_, err := store.Update(func(s domain.RunState) (domain.RunState, error) {
		removeLockFile(t, dir)
		if _, otherErr := other.Update(setSequence(10)); otherErr != nil {
			t.Errorf("newer Update: %v", otherErr)
		}
		s.SequenceCounter = 1
		return s, nil
	})

	if !errors.Is(err, runstate.ErrLockLost) {
		t.Errorf("err = %v, want ErrLockLost", err)
	}
	if got := readSequence(t, store); got != 10 {
		t.Errorf("SequenceCounter = %d, want the newer 10", got)
	}
}

func TestUpdate_AFormerHolderLeavesTheNewHoldersLockAlone(t *testing.T) {
	clock := newFakeClock()
	store, dir := newInitializedStore(t, clock)

	_, err := store.Update(func(s domain.RunState) (domain.RunState, error) {
		removeLockFile(t, dir)
		writeLockFile(t, dir, livingHolder(dir, "new-holder", clock.Now()))
		s.SequenceCounter = 1
		return s, nil
	})

	if !errors.Is(err, runstate.ErrLockLost) {
		t.Errorf("err = %v, want ErrLockLost", err)
	}
	assertLockHeldBy(t, dir, "new-holder")
	if got := readSequence(t, store); got != 0 {
		t.Errorf("SequenceCounter = %d, want nothing committed", got)
	}
}

func TestUpdate_AFailingMutateReleasesNoOtherHoldersLock(t *testing.T) {
	clock := newFakeClock()
	store, dir := newInitializedStore(t, clock)
	planted := errors.New("planted mutate failure")

	_, err := store.Update(func(s domain.RunState) (domain.RunState, error) {
		removeLockFile(t, dir)
		writeLockFile(t, dir, livingHolder(dir, "new-holder", clock.Now()))
		return s, planted
	})

	if !errors.Is(err, planted) {
		t.Errorf("err = %v, want the mutate failure", err)
	}
	assertLockHeldBy(t, dir, "new-holder")
}
