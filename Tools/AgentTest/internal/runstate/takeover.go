package runstate

import (
	"os"

	"mosaic-agent-test/internal/domain"
)

// takeOver replaces the lock of the dead holder with one naming own, and
// reports whether it did.
//
// Inspecting a lock and replacing it are two steps, so takeovers are
// serialised by a guard and the holder is read again under it. A dead holder
// releases nothing and nobody else replaces its lock while the guard is held,
// so what was read is what gets replaced. The guard is an operating-system
// file lock, which ends with its process and so can never be left stuck.
func (s *store) takeOver(dead, own domain.LockInfo) bool {
	unlock, ok := tryGuard(s.lockPath() + ".takeover")
	if !ok {
		return false
	}
	defer unlock()

	claimPath := s.lockPath() + ".claim"
	if err := createClaim(claimPath, own); err != nil {
		return false
	}
	defer os.Remove(claimPath) // nothing left to remove after a successful rename

	replaced := false
	err := retryTransientWindowsIO(func() error {
		current, readErr := readLockFile(s.lockPath())
		if readErr != nil {
			return readErr
		}
		if current.Nonce != dead.Nonce || current.PID != dead.PID {
			return nil
		}
		if renameErr := os.Rename(claimPath, s.lockPath()); renameErr != nil {
			return renameErr
		}
		replaced = true
		return nil
	})
	return err == nil && replaced
}

// createClaim writes the lock that is to replace a dead holder's. The guard
// keeps the path to one writer, so a leftover of a killed process is removed.
func createClaim(path string, own domain.LockInfo) error {
	if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
		return err
	}
	return createLockFileExclusive(path, own)
}
