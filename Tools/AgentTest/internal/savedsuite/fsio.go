package savedsuite

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"syscall"
	"time"
)

// Other programs on Windows, such as antivirus or indexing, briefly lock files.
const (
	transientRetries = 500
	transientDelay   = time.Millisecond

	errnoAccessDenied     = syscall.Errno(5)
	errnoSharingViolation = syscall.Errno(32)
)

// retry runs op again while it fails with a short-lived Windows file lock.
func retry(op func() error) error {
	err := op()
	if runtime.GOOS != "windows" {
		return err
	}
	for i := 0; i < transientRetries; i++ {
		if !errors.Is(err, errnoSharingViolation) && !errors.Is(err, errnoAccessDenied) {
			break
		}
		time.Sleep(transientDelay)
		err = op()
	}
	return err
}

func readFile(path string) (data []byte, err error) {
	err = retry(func() error {
		data, err = os.ReadFile(path)
		return err
	})
	return data, err
}

func rename(from, to string) error {
	return retry(func() error { return os.Rename(from, to) })
}

func removeAll(path string) error {
	return retry(func() error { return os.RemoveAll(path) })
}

// writeNewFile writes a file that no reader looks at yet and flushes it.
func writeNewFile(path string, data []byte) error {
	var f *os.File
	err := retry(func() (err error) {
		f, err = os.OpenFile(path, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
		return err
	})
	if err != nil {
		return err
	}
	_, err = f.Write(data)
	return errors.Join(err, f.Sync(), f.Close())
}

// writeFileAtomic replaces path as a whole: readers see the old or the new
// content, also after a crash.
func writeFileAtomic(path string, data []byte) error {
	tmp := filepath.Join(filepath.Dir(path), "."+filepath.Base(path)+".tmp")
	if err := writeNewFile(tmp, data); err != nil {
		return err
	}
	if err := rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}

// appendAt cuts the file to size, dropping what an unfinished write left, and
// writes data there. A failed write is cut off again.
func appendAt(path string, size int64, data []byte) error {
	var f *os.File
	err := retry(func() (err error) {
		f, err = os.OpenFile(path, os.O_WRONLY, 0o600)
		return err
	})
	if err != nil {
		return err
	}
	err = f.Truncate(size)
	if err == nil {
		_, err = f.WriteAt(data, size)
	}
	if err == nil {
		err = f.Sync()
	}
	if err != nil {
		_ = f.Truncate(size)
	}
	return errors.Join(err, f.Close())
}
