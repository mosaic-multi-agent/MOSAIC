//go:build windows

package contract

import (
	"os"
	"sync"
	"syscall"
	"testing"
	"time"
)

// HoldUnreadable writes content to path and keeps the file from being opened,
// as a writer holding it does. It becomes readable after the given time, or not
// before the test ends when that time is zero.
func HoldUnreadable(t *testing.T, path, content string, after time.Duration) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("writing %s: %v", path, err)
	}
	name, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		t.Fatalf("naming %s: %v", path, err)
	}
	// Share mode 0 refuses every other open until the handle is closed.
	handle, err := syscall.CreateFile(name, syscall.GENERIC_READ, 0, nil,
		syscall.OPEN_EXISTING, syscall.FILE_ATTRIBUTE_NORMAL, 0)
	if err != nil {
		t.Fatalf("holding %s: %v", path, err)
	}
	var once sync.Once
	release := func() { once.Do(func() { _ = syscall.CloseHandle(handle) }) }
	if after > 0 {
		time.AfterFunc(after, release)
	}
	t.Cleanup(release)
}
