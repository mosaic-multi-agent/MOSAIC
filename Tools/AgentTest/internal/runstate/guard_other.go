//go:build !windows

package runstate

import (
	"os"
	"syscall"
)

// tryGuard takes the guard at path without waiting. It is an advisory file
// lock, which ends with unlock or the end of the process. The file stays:
// removing it would let two processes lock different files at one path.
func tryGuard(path string) (unlock func(), ok bool) {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o644)
	if err != nil {
		return nil, false
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		_ = f.Close()
		return nil, false
	}
	return func() { _ = f.Close() }, true
}
