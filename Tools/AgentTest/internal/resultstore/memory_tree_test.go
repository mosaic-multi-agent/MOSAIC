package resultstore_test

// An in-memory file tree that lists subdirectories and can fail at a chosen
// changing call, plus the rename and remove operations of fakeFS.

import (
	"errors"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"

	"mosaic-agent-test/internal/resultstore"
)

func (f *fakeFS) Rename(oldPath, newPath string) error {
	data, ok := f.files[oldPath]
	if !ok {
		return &os.PathError{Op: "rename", Path: oldPath, Err: os.ErrNotExist}
	}
	delete(f.files, oldPath)
	f.files[newPath] = data
	return nil
}

func (f *fakeFS) Remove(p string) error {
	if _, ok := f.files[p]; !ok {
		return &os.PathError{Op: "remove", Path: p, Err: os.ErrNotExist}
	}
	delete(f.files, p)
	return nil
}

var errInjected = errors.New("injected file system failure")

type memTree struct {
	files map[string][]byte
	dirs  map[string]bool
	// failAt is the number of the changing call that fails; 0 fails none.
	failAt int
	calls  int
	failed bool
	// failReadBelow and failListBelow make reading a file, or listing a
	// folder, at or below the given path fail; empty fails none.
	failReadBelow string
	failListBelow string
	// afterChange runs after every changing call.
	afterChange func()
}

func newTestTree() *memTree {
	return &memTree{files: map[string][]byte{}, dirs: map[string]bool{}}
}

func clean(p string) string { return path.Clean(filepath.ToSlash(p)) }

func isBelow(p, root string) bool {
	return root != "" && (clean(p) == root || strings.HasPrefix(clean(p), root+"/"))
}

func (m *memTree) seed(p string, data []byte) {
	m.files[clean(p)] = data
	m.addDirs(path.Dir(clean(p)))
}

func (m *memTree) addDirs(p string) {
	for ; p != "/" && p != "."; p = path.Dir(p) {
		m.dirs[p] = true
	}
}

// change counts a changing call and reports whether it has to fail.
func (m *memTree) change() bool {
	m.calls++
	if m.calls == m.failAt {
		m.failed = true
		return true
	}
	return false
}

func (m *memTree) changed() {
	if m.afterChange != nil {
		m.afterChange()
	}
}

func (m *memTree) ReadFile(p string) ([]byte, error) {
	if isBelow(p, m.failReadBelow) {
		return nil, errInjected
	}
	data, ok := m.files[clean(p)]
	if !ok {
		return nil, &os.PathError{Op: "open", Path: p, Err: os.ErrNotExist}
	}
	return data, nil
}

// WriteFile leaves half of the data behind when it fails, as an interrupted
// write does.
func (m *memTree) WriteFile(p string, data []byte) error {
	defer m.changed()
	m.addDirs(path.Dir(clean(p)))
	if m.change() {
		m.files[clean(p)] = append([]byte(nil), data[:len(data)/2]...)
		return errInjected
	}
	m.files[clean(p)] = append([]byte(nil), data...)
	return nil
}

func (m *memTree) Rename(oldPath, newPath string) error {
	defer m.changed()
	if m.change() {
		return errInjected
	}
	data, ok := m.files[clean(oldPath)]
	if !ok {
		return &os.PathError{Op: "rename", Path: oldPath, Err: os.ErrNotExist}
	}
	delete(m.files, clean(oldPath))
	m.files[clean(newPath)] = data
	return nil
}

func (m *memTree) Remove(p string) error {
	defer m.changed()
	if m.change() {
		return errInjected
	}
	if _, ok := m.files[clean(p)]; !ok {
		return &os.PathError{Op: "remove", Path: p, Err: os.ErrNotExist}
	}
	delete(m.files, clean(p))
	return nil
}

func (m *memTree) MkdirAll(p string) error {
	defer m.changed()
	if m.change() {
		return errInjected
	}
	m.addDirs(clean(p))
	return nil
}

func (m *memTree) Stat(p string) (resultstore.FileInfo, error) {
	if _, ok := m.files[clean(p)]; ok {
		return resultstore.FileInfo{Name: path.Base(clean(p))}, nil
	}
	if m.dirs[clean(p)] {
		return resultstore.FileInfo{Name: path.Base(clean(p)), IsDir: true}, nil
	}
	return resultstore.FileInfo{}, &os.PathError{Op: "stat", Path: p, Err: os.ErrNotExist}
}

func (m *memTree) ListDir(p string) ([]string, error) {
	if isBelow(p, m.failListBelow) {
		return nil, errInjected
	}
	dir := clean(p)
	if !m.dirs[dir] {
		return nil, &os.PathError{Op: "readdir", Path: p, Err: os.ErrNotExist}
	}
	var names []string
	for f := range m.files {
		if path.Dir(f) == dir {
			names = append(names, path.Base(f))
		}
	}
	for d := range m.dirs {
		if path.Dir(d) == dir {
			names = append(names, path.Base(d))
		}
	}
	sort.Strings(names)
	return names, nil
}

// reportFiles returns the .json files below root, which summaries would read.
func (m *memTree) reportFiles(root string) map[string]string {
	out := map[string]string{}
	for f, data := range m.files {
		if strings.HasPrefix(f, root+"/") && strings.HasSuffix(f, ".json") {
			out[f] = string(data)
		}
	}
	return out
}
