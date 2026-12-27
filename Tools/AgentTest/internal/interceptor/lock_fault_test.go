package interceptor_test

// A lock a living process never releases: the call is refused within the bound
// the harness limits leave, and the fault names the lock. A call that lost the
// lock before it could commit is refused too.

import (
	"os"
	"testing"
	"time"

	"mosaic-agent-test/internal/domain"
	"mosaic-agent-test/internal/runstate"
)

// lostLockStore is a store whose lock is always gone by the time it commits.
type lostLockStore struct{ runstate.Store }

func (lostLockStore) Update(func(domain.RunState) (domain.RunState, error)) (runstate.UpdateResult, error) {
	return runstate.UpdateResult{}, runstate.ErrLockLost
}

func TestRun_LostLock_ReleaseIsRefusedAndTheFaultCarriesTheError(t *testing.T) {
	h := acceptedHarness(t)
	adapter := record(&h)
	h.Config.State = lostLockStore{h.Config.State}

	refusedRelease(t, h.Config, adapter, "a")

	assertFault(t, h.Log, runstate.ErrLockLost.Error())
}

// plantStuckLock leaves a lock of a living process (this one) acquired age ago.
func plantStuckLock(t *testing.T, h testHarness, age time.Duration) {
	t.Helper()
	writeLockFile(t, h.ControlDir, domain.LockInfo{
		PID: os.Getpid(), Host: "here", AcquiredAt: h.Clock.Now(), ControlDir: h.ControlDir, Nonce: "stuck-holder",
	})
	h.Clock.Advance(age)
}

// assertReportedInTime checks the fake time the call took against the bound:
// long enough to outlast a busy machine, below both harness call limits.
func assertReportedInTime(t *testing.T, waited time.Duration) {
	t.Helper()
	if waited < 15*time.Second || waited >= 30*time.Second {
		t.Errorf("reported after %s, want from 15s to below 30s", waited)
	}
}

func TestRun_StuckLock_ReleaseIsRefusedInTimeAndTheFaultNamesTheLock(t *testing.T) {
	h := acceptedHarness(t)
	adapter := record(&h)
	plantStuckLock(t, h, 0)
	start := h.Clock.Now()
	stop := h.Clock.startTicking(20 * time.Millisecond)
	defer stop()

	refusedRelease(t, h.Config, adapter, "a")

	assertReportedInTime(t, h.Clock.Now().Sub(start))
	assertFault(t, h.Log, domain.LockFileName)
}

func TestRun_StuckLock_AnOldLockOfALivingHolderRefusesTheDispatch(t *testing.T) {
	h := newHarness(t, baseState(), shellRegistry(shellStub("worker", 1, `"ok"`)))
	adapter := record(&h)
	plantStuckLock(t, h, time.Minute)
	start := h.Clock.Now()
	stop := h.Clock.startTicking(20 * time.Millisecond)
	defer stop()

	reply, exitCode, _ := run(t, h.Config, domain.PhasePre,
		encodePre(t, workerIdentity("worker"), "corr-1", "worker#1", "do work"))

	assertRefusal(t, adapter, reply, exitCode)
	assertReportedInTime(t, h.Clock.Now().Sub(start))
	assertFault(t, h.Log, domain.LockFileName)
	for _, r := range readLog(t, h.Log) {
		if r.Event == domain.RunEventLockReclaimed {
			t.Errorf("a living holder's lock was reported as reclaimed: %+v", r)
		}
	}
	if got := readState(t, h.Store).SequenceCounter; got != 0 {
		t.Errorf("SequenceCounter = %d, want the state untouched", got)
	}
}
