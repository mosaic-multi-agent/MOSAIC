package runstate

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"runtime"
	"strconv"
	"sync/atomic"
	"syscall"
	"time"

	"mosaic-agent-test/internal/domain"
)

const (
	initialBackoff = 5 * time.Millisecond
	maxBackoff     = 100 * time.Millisecond
)

var nonceCounter atomic.Int64

// newNonce returns a value unique enough to tell one acquisition's lock from
// every other; it guards against confusion, not against an adversary.
func newNonce() string {
	return time.Now().UTC().Format("20060102T150405.000000000") + "-" +
		strconv.Itoa(os.Getpid()) + "-" + strconv.FormatInt(nonceCounter.Add(1), 10)
}

func hostname() string {
	h, err := os.Hostname()
	if err != nil {
		return "unknown"
	}
	return h
}

// lockGrant is one successful acquisition.
type lockGrant struct {
	own         domain.LockInfo
	reclaimed   bool
	priorHolder domain.LockInfo // populated only when reclaimed
}

// acquireLock acquires the run-state lock, polling with backoff up to
// AcquireTimeout. Only the lock of a dead process is taken over. A living
// holder keeps its lock however old it is: taking it away would let two
// processes change the state at once.
func (s *store) acquireLock() (lockGrant, error) {
	start := s.clock.Now()
	deadline := start.Add(AcquireTimeout)
	backoff := initialBackoff

	for {
		own := domain.LockInfo{
			PID:        os.Getpid(),
			Host:       hostname(),
			AcquiredAt: s.clock.Now(),
			ControlDir: s.controlDir,
			Nonce:      newNonce(),
		}

		createErr := createLockFileExclusive(s.lockPath(), own)
		if createErr == nil {
			return lockGrant{own: own}, nil
		}
		// A transient error that outlasted its retries is contention, too.
		if !os.IsExist(createErr) && !isTransientWindowsIOError(createErr) {
			return lockGrant{}, createErr
		}

		// A read error (e.g. the holder released the lock after the failed
		// create) or a takeover that did not happen is not fatal.
		existing, readErr := readLockFile(s.lockPath())
		if readErr == nil && !domain.ProcessAlive(existing.PID) {
			if s.beforeTakeover != nil {
				s.beforeTakeover()
			}
			if s.takeOver(existing, own) {
				return lockGrant{own: own, reclaimed: true, priorHolder: existing}, nil
			}
		}

		if now := s.clock.Now(); !now.Before(deadline) {
			return lockGrant{}, s.timeoutError(now.Sub(start))
		}
		time.Sleep(backoff)
		backoff = min(backoff*2, maxBackoff)
	}
}

// timeoutError names the lock and, when readable, its holder, so that a fault
// report points at the cause.
func (s *store) timeoutError(waited time.Duration) error {
	err := fmt.Errorf("%w: %s not free after %s", ErrLockTimeout, s.lockPath(), waited.Round(time.Millisecond))
	holder, readErr := readLockFile(s.lockPath())
	if readErr != nil {
		return err
	}
	return fmt.Errorf("%w; held by pid=%d since %s", err, holder.PID, holder.AcquiredAt.Format(time.RFC3339Nano))
}

// ownsLock reports whether the lock file is still the one written for own.
func (s *store) ownsLock(own domain.LockInfo) bool {
	var current domain.LockInfo
	err := retryTransientWindowsIO(func() error {
		var readErr error
		current, readErr = readLockFile(s.lockPath())
		return readErr
	})
	return err == nil && current.Nonce == own.Nonce
}

// releaseLock removes the lock only while it is still own. No other process
// removes a living holder's lock, so it cannot change hands between the check
// and the removal.
func (s *store) releaseLock(own domain.LockInfo) {
	if !s.ownsLock(own) {
		return
	}
	_ = retryTransientWindowsIO(func() error { return os.Remove(s.lockPath()) })
}

const (
	transientIORetries = 500
	transientIODelay   = 1 * time.Millisecond
)

// retryTransientWindowsIO retries op a bounded number of times when it fails
// with one of Windows' transient file-contention errors:
//
//   - ERROR_SHARING_VIOLATION: Go's os package opens files on Windows
//     without FILE_SHARE_DELETE, so a concurrent, briefly-open os.ReadFile of
//     the same file (e.g. another contender polling lock liveness) can
//     transiently block a delete, rename, or open-for-write of it.
//   - ERROR_ACCESS_DENIED: Windows can report this, instead of "not found",
//     for a moment while it finishes tearing down a just-deleted or
//     just-renamed-away file before a new create at the same path is let
//     through.
//
// Both windows are a handful of microseconds under heavy concurrency; a
// short bounded retry clears them without changing any protocol semantics.
// On non-Windows platforms neither condition exists, so op runs exactly
// once.
func retryTransientWindowsIO(op func() error) error {
	if runtime.GOOS != "windows" {
		return op()
	}
	var err error
	for i := 0; i < transientIORetries; i++ {
		err = op()
		if err == nil || !isTransientWindowsIOError(err) {
			return err
		}
		time.Sleep(transientIODelay)
	}
	return err
}

// ERROR_SHARING_VIOLATION and ERROR_ACCESS_DENIED, per the Windows System
// Error Codes reference.
const (
	errnoSharingViolation = 32
	errnoAccessDenied     = 5
)

func isTransientWindowsIOError(err error) bool {
	if runtime.GOOS != "windows" {
		return false
	}
	var errno syscall.Errno
	if errors.As(err, &errno) {
		return errno == errnoSharingViolation || errno == errnoAccessDenied
	}
	return false
}

func createLockFileExclusive(path string, info domain.LockInfo) error {
	var f *os.File
	openErr := retryTransientWindowsIO(func() error {
		var err error
		f, err = os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
		return err
	})
	if openErr != nil {
		return openErr
	}
	defer f.Close()
	return json.NewEncoder(f).Encode(info)
}

func readLockFile(path string) (domain.LockInfo, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return domain.LockInfo{}, err
	}
	var info domain.LockInfo
	if err := json.Unmarshal(data, &info); err != nil {
		return domain.LockInfo{}, err
	}
	return info, nil
}
