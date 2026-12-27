package runstate_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"mosaic-agent-test/internal/domain"
	"mosaic-agent-test/internal/runstate"
)

// livingHolder is a lock of a process that is alive (this one), told apart from
// any lock a store writes itself by its nonce.
func livingHolder(dir, nonce string, acquiredAt time.Time) domain.LockInfo {
	return domain.LockInfo{PID: os.Getpid(), Host: "elsewhere", AcquiredAt: acquiredAt, ControlDir: dir, Nonce: nonce}
}

// newInitializedStore returns a fresh control directory with a state document.
func newInitializedStore(t *testing.T, clock domain.Clock) (runstate.Store, string) {
	t.Helper()
	dir := t.TempDir()
	store := runstate.NewStore(dir, clock)
	if err := store.Initialize(newState()); err != nil {
		t.Fatalf("Initialize returned unexpected error: %v", err)
	}
	return store, dir
}

// removeLockFile removes the lock file, waiting out a contender that is reading
// it at that moment.
func removeLockFile(t *testing.T, dir string) {
	t.Helper()
	path := filepath.Join(dir, domain.LockFileName)
	var err error
	for i := 0; i < 500; i++ {
		if err = os.Remove(path); err == nil {
			return
		}
		time.Sleep(time.Millisecond)
	}
	t.Errorf("removing the lock file: %v", err)
}

// assertLockHeldBy checks that the lock file is still the one with nonce.
func assertLockHeldBy(t *testing.T, dir, nonce string) {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(dir, domain.LockFileName))
	if err != nil {
		t.Fatalf("the holder's lock file is gone: %v", err)
	}
	var info domain.LockInfo
	if err := json.Unmarshal(data, &info); err != nil {
		t.Fatalf("the holder's lock file is unreadable: %v (%s)", err, data)
	}
	if info.Nonce != nonce {
		t.Fatalf("lock belongs to nonce %q, want the holder's %q", info.Nonce, nonce)
	}
}

func readSequence(t *testing.T, store runstate.Store) int {
	t.Helper()
	s, err := store.Read()
	if err != nil {
		t.Fatalf("Read returned unexpected error: %v", err)
	}
	return s.SequenceCounter
}

func setSequence(n int) func(domain.RunState) (domain.RunState, error) {
	return func(s domain.RunState) (domain.RunState, error) {
		s.SequenceCounter = n
		return s, nil
	}
}

// countingClock counts how often the time was asked for, so a test can tell
// that a waiting process has looked at the clock again.
type countingClock struct {
	*fakeClock
	calls atomic.Int64
}

func (c *countingClock) Now() time.Time {
	c.calls.Add(1)
	return c.fakeClock.Now()
}

// awaitCalls returns once Now was called n times or done is closed.
func (c *countingClock) awaitCalls(t *testing.T, n int64, done <-chan struct{}) {
	t.Helper()
	deadline := time.After(10 * time.Second)
	for c.calls.Load() < n {
		select {
		case <-done:
			return
		case <-deadline:
			t.Fatalf("the waiting Update stopped looking at the clock")
		case <-time.After(time.Millisecond):
		}
	}
}
