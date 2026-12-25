package savedsuite

import (
	"errors"
	"os"
	"time"
)

// The exclusive use of a saved suite is an operating system lock on a file in
// its folder. The system releases it when the holding process ends in any way,
// so a killed session never blocks.
const (
	lockWait = 200 * time.Millisecond
	lockPoll = 5 * time.Millisecond
)

type fileLock struct{ f *os.File }

// acquireLock locks the file at path, creating it if needed. It waits briefly,
// because listing holds the lock for a moment to see whether a suite is in use.
func acquireLock(path string) (*fileLock, error) {
	var f *os.File
	err := retry(func() (err error) {
		f, err = os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o600)
		return err
	})
	if err != nil {
		return nil, err
	}
	deadline := time.Now().Add(lockWait)
	for {
		err = lockFile(f)
		if !errors.Is(err, ErrInUse) || time.Now().After(deadline) {
			break
		}
		time.Sleep(lockPoll)
	}
	if err != nil {
		_ = f.Close()
		return nil, err
	}
	return &fileLock{f: f}, nil
}

func (l *fileLock) release() error {
	return errors.Join(unlockFile(l.f), l.f.Close())
}

// lockHeld reports whether a running session holds the lock at path.
func lockHeld(path string) bool {
	f, err := os.OpenFile(path, os.O_RDWR, 0o600)
	if err != nil {
		return false
	}
	defer f.Close()
	if err := lockFile(f); err != nil {
		return errors.Is(err, ErrInUse)
	}
	_ = unlockFile(f)
	return false
}
