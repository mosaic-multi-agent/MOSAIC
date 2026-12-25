package main

// Tests the file operations of the real file system that replacing a stored
// report relies on.

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

// failOnPanic turns a panic into a failure of this test only, so that the
// other tests of the package still run.
func failOnPanic(t *testing.T) {
	t.Helper()
	if r := recover(); r != nil {
		t.Fatalf("panic: %v", r)
	}
}

func newTestFile(t *testing.T, dir, name, content string) string {
	t.Helper()
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	return p
}

func TestOSFileSystem_Rename_ReplacesExistingFile(t *testing.T) {
	defer failOnPanic(t)
	dir := t.TempDir()
	source := newTestFile(t, dir, "new.tmp", "new")
	target := newTestFile(t, dir, "report.json", "old")

	if err := (osFileSystem{}).Rename(source, target); err != nil {
		t.Fatalf("Rename: %v", err)
	}

	if data, err := os.ReadFile(target); err != nil || string(data) != "new" {
		t.Errorf("target = %q, %v, want the renamed content", data, err)
	}
	if _, err := os.Stat(source); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("source still exists: %v", err)
	}
}

func TestOSFileSystem_Remove_DeletesFile(t *testing.T) {
	defer failOnPanic(t)
	p := newTestFile(t, t.TempDir(), "report.json", "old")

	if err := (osFileSystem{}).Remove(p); err != nil {
		t.Fatalf("Remove: %v", err)
	}

	if _, err := os.Stat(p); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("file still exists: %v", err)
	}
}
