package runstate_test

// How long an Update waits for the lock, what it says when it gives up, and
// which locks it must not take over.

import (
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"mosaic-agent-test/internal/domain"
	"mosaic-agent-test/internal/runstate"
)

// Both harness limits for a release call are at least 30s, and a waiting
// process must outlast a busy machine.
const (
	minReportedAfter = 15 * time.Second
	maxReportedAfter = 30 * time.Second
)

var waitedSeconds = regexp.MustCompile(`(^|[^0-9.:])(1[5-9]|2[0-9])(\.[0-9]+)? ?s`)

func TestUpdate_SucceedsWhenTheLockBecomesFreeAfterALongWait(t *testing.T) {
	clock := &countingClock{fakeClock: newFakeClock()}
	store, dir := newInitializedStore(t, clock)
	writeLockFile(t, dir, livingHolder(dir, "slow-holder", clock.fakeClock.Now()))

	var result runstate.UpdateResult
	var err error
	done := make(chan struct{})
	go func() {
		defer close(done)
		result, err = store.Update(setSequence(1))
	}()
	clock.awaitCalls(t, 3, done)
	clock.Advance(minReportedAfter)
	clock.awaitCalls(t, clock.calls.Load()+6, done)
	removeLockFile(t, dir)
	<-done

	if err != nil {
		t.Fatalf("Update after a %s wait returned: %v", minReportedAfter, err)
	}
	if result.LockReclaimed {
		t.Error("a lock that was released normally must not be reported as reclaimed")
	}
	if got := readSequence(t, store); got != 1 {
		t.Errorf("SequenceCounter = %d, want 1", got)
	}
}

func TestUpdate_AStuckLockIsReportedWithinTheBoundAndNamesTheCause(t *testing.T) {
	clock := newFakeClock()
	store, dir := newInitializedStore(t, clock)
	writeLockFile(t, dir, livingHolder(dir, "stuck-holder", clock.Now()))
	start := clock.Now()
	stop := clock.startTicking(20 * time.Millisecond)
	defer stop()
	mutated := false

	_, err := store.Update(func(s domain.RunState) (domain.RunState, error) {
		mutated = true
		return s, nil
	})
	waited := clock.Now().Sub(start)

	if !errors.Is(err, runstate.ErrLockTimeout) {
		t.Fatalf("err = %v, want ErrLockTimeout", err)
	}
	if waited < minReportedAfter || waited >= maxReportedAfter {
		t.Errorf("reported after %s, want from %s to below %s", waited, minReportedAfter, maxReportedAfter)
	}
	for _, want := range []string{domain.LockFileName, strconv.Itoa(os.Getpid()), "12:00:00"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("err = %q, want it to mention %q", err, want)
		}
	}
	// The time waited, in whole or fractional seconds within the bound.
	if !waitedSeconds.MatchString(err.Error()) {
		t.Errorf("err = %q, want it to name the time waited", err)
	}
	if mutated {
		t.Error("mutate ran although the lock was never acquired")
	}
	assertLockHeldBy(t, dir, "stuck-holder")
}

func TestUpdate_DoesNotTakeOverALivingHoldersLockHoweverOld(t *testing.T) {
	clock := newFakeClock()
	store, dir := newInitializedStore(t, clock)
	writeLockFile(t, dir, livingHolder(dir, "old-holder", clock.Now()))
	clock.Advance(10 * time.Minute)
	stop := clock.startTicking(100 * time.Millisecond)
	defer stop()

	_, err := store.Update(setSequence(1))

	if !errors.Is(err, runstate.ErrLockTimeout) {
		t.Fatalf("err = %v, want ErrLockTimeout", err)
	}
	assertLockHeldBy(t, dir, "old-holder")
	if got := readSequence(t, store); got != 0 {
		t.Errorf("SequenceCounter = %d, want the state untouched", got)
	}
}

func TestUpdate_DoesNotTakeOverALockThatNamesNoReadableHolder(t *testing.T) {
	clock := newFakeClock()
	store, dir := newInitializedStore(t, clock)
	path := filepath.Join(dir, domain.LockFileName)
	if err := os.WriteFile(path, []byte("{half"), 0o644); err != nil {
		t.Fatalf("planting the lock file: %v", err)
	}
	stop := clock.startTicking(100 * time.Millisecond)
	defer stop()

	_, err := store.Update(setSequence(1))

	if !errors.Is(err, runstate.ErrLockTimeout) {
		t.Fatalf("err = %v, want ErrLockTimeout", err)
	}
	if data, readErr := os.ReadFile(path); readErr != nil || string(data) != "{half" {
		t.Errorf("lock file = %q (%v), want it untouched", data, readErr)
	}
}
