//go:build !windows

package contract

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// HoldUnreadable leaves at path something that exists and cannot be read. After
// the given time it is replaced in one step by a file holding content; with zero
// it stays unreadable.
func HoldUnreadable(t *testing.T, path, content string, after time.Duration) {
	t.Helper()
	if err := os.Symlink(t.TempDir(), path); err != nil {
		t.Fatalf("linking %s: %v", path, err)
	}
	if after <= 0 {
		return
	}
	next := filepath.Join(t.TempDir(), "next")
	if err := os.WriteFile(next, []byte(content), 0o644); err != nil {
		t.Fatalf("writing %s: %v", next, err)
	}
	replaced := make(chan error, 1)
	time.AfterFunc(after, func() { replaced <- os.Rename(next, path) })
	t.Cleanup(func() {
		if err := <-replaced; err != nil {
			t.Errorf("replacing %s: %v", path, err)
		}
	})
}
