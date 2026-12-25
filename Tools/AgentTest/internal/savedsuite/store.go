package savedsuite

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"

	"mosaic-agent-test/internal/domain"
)

// validID matches the IDs newID makes. Nothing else ever names a folder.
var validID = regexp.MustCompile(`^[0-9]{8}-[0-9]{6}-[0-9a-f]{8}$`)

// stagingPrefix marks the folder of a suite that is still being created.
const stagingPrefix = ".new-"

// Store is the set of saved suites below one folder.
type Store struct{ root string }

// NewStore returns the store of the saved suites below root (absolute path).
// It creates nothing until the first Create.
func NewStore(root string) *Store { return &Store{root: root} }

// Create saves new suites, one per header, and returns them opened for use in
// the same order. Either all exist afterwards or none.
func (s *Store) Create(headers []Header) ([]*Handle, error) {
	handles := make([]*Handle, 0, len(headers))
	for _, header := range headers {
		h, err := s.createOne(header)
		if err != nil {
			for _, created := range handles {
				err = errors.Join(err, s.remove(created.dir, created.lock))
			}
			return nil, fmt.Errorf("savedsuite: create saved suite %q: %w", header.SuiteID, err)
		}
		handles = append(handles, h)
	}
	return handles, nil
}

func newID(header Header) (string, error) {
	random := make([]byte, 4)
	if _, err := rand.Read(random); err != nil {
		return "", err
	}
	return header.StartedAt.UTC().Format("20060102-150405") + "-" + hex.EncodeToString(random), nil
}

// createOne builds the suite in a staging folder and moves it into place.
func (s *Store) createOne(header Header) (*Handle, error) {
	id, err := newID(header)
	if err != nil {
		return nil, err
	}
	header.ID = id
	staging := filepath.Join(s.root, stagingPrefix+id)
	dir := filepath.Join(s.root, id)
	if err := os.MkdirAll(staging, 0o700); err != nil {
		return nil, err
	}
	defer func() { _ = removeAll(staging) }() // gone already after a successful move

	if err := writeNewFile(filepath.Join(staging, recordsName(0)), nil); err != nil {
		return nil, err
	}
	if err := writeManifest(staging, manifest{Format: manifestFormat, Header: header}); err != nil {
		return nil, err
	}
	if _, err := os.Lstat(dir); !errors.Is(err, fs.ErrNotExist) {
		return nil, fmt.Errorf("folder of saved suite %s already exists", id)
	}
	if err := rename(staging, dir); err != nil {
		return nil, err
	}
	h, err := s.Open(id)
	if err != nil {
		return nil, errors.Join(err, removeAll(dir))
	}
	return h, nil
}

// find returns the folder of a saved suite.
func (s *Store) find(id string) (string, error) {
	if !validID.MatchString(id) {
		return "", ErrNotFound
	}
	dir := filepath.Join(s.root, id)
	info, err := os.Lstat(dir)
	if errors.Is(err, fs.ErrNotExist) || (err == nil && !info.IsDir()) {
		return "", ErrNotFound
	}
	if err != nil {
		return "", err
	}
	if _, err := os.Lstat(filepath.Join(dir, manifestName)); errors.Is(err, fs.ErrNotExist) {
		return "", ErrNotFound
	} else if err != nil {
		return "", err
	}
	return dir, nil
}

// lockSuite takes the exclusive use of an existing saved suite.
func (s *Store) lockSuite(id string) (string, *fileLock, error) {
	dir, err := s.find(id)
	if err != nil {
		return "", nil, err
	}
	lock, err := acquireLock(filepath.Join(dir, lockName))
	if err != nil {
		return "", nil, err
	}
	// The suite may have been deleted while the lock was being taken.
	if _, err := s.find(id); err != nil {
		return "", nil, errors.Join(err, lock.release())
	}
	return dir, lock, nil
}

// Open opens a saved suite for exclusive use.
func (s *Store) Open(id string) (*Handle, error) {
	dir, lock, err := s.lockSuite(id)
	if err != nil {
		return nil, fmt.Errorf("savedsuite: open %q: %w", id, err)
	}
	state, err := readState(dir)
	if err != nil {
		return nil, fmt.Errorf("savedsuite: open %q: %w", id, errors.Join(err, lock.release()))
	}
	return newHandle(dir, lock, state), nil
}

// Load reads a saved suite without opening it, also while it is in use.
func (s *Store) Load(id string) (Suite, error) {
	dir, err := s.find(id)
	if err == nil {
		var state savedState
		if state, err = readState(dir); err == nil {
			return state.suite(), nil
		}
	}
	return Suite{}, fmt.Errorf("savedsuite: load %q: %w", id, err)
}

// List returns every saved suite, newest start first, damaged ones included.
func (s *Store) List() ([]Summary, error) {
	entries, err := os.ReadDir(s.root)
	if errors.Is(err, fs.ErrNotExist) {
		return []Summary{}, nil
	}
	if err != nil {
		return nil, fmt.Errorf("savedsuite: list saved suites: %w", err)
	}
	list := []Summary{}
	for _, entry := range entries {
		dir, err := s.find(entry.Name())
		if errors.Is(err, ErrNotFound) {
			continue
		}
		summary := Summary{ID: entry.Name()}
		if err != nil {
			summary.Problem = err.Error()
		} else {
			summary = summarize(entry.Name(), dir)
		}
		list = append(list, summary)
	}
	slices.SortStableFunc(list, func(a, b Summary) int { return b.StartedAt.Compare(a.StartedAt) })
	return list, nil
}

func summarize(id, dir string) Summary {
	summary := Summary{ID: id, InUse: lockHeld(filepath.Join(dir, lockName))}
	state, err := readState(dir)
	if err != nil {
		summary.Problem = err.Error()
	}
	header := state.manifest.Header
	summary.SuiteID = header.SuiteID
	summary.HarnessID = header.Subject.HarnessID
	summary.Model = header.Subject.Model
	summary.SuitePath = header.Inputs.SuitePath
	summary.StartedAt = header.StartedAt
	summary.Done = len(state.records)
	for _, test := range header.Tests {
		summary.Planned += test.Repetitions
	}
	return summary
}

// Outputs returns the kept output of a saved suite, oldest first.
func (s *Store) Outputs(id string) ([]domain.RunOutput, error) {
	dir, err := s.find(id)
	if err == nil {
		var outputs []domain.RunOutput
		if outputs, err = readOutputs(dir); err == nil {
			return outputs, nil
		}
	}
	return nil, fmt.Errorf("savedsuite: outputs of %q: %w", id, err)
}

// Delete removes a saved suite with everything belonging to it.
func (s *Store) Delete(id string) error {
	dir, lock, err := s.lockSuite(id)
	if err == nil {
		err = s.remove(dir, lock)
	}
	if err != nil {
		return fmt.Errorf("savedsuite: delete %q: %w", id, err)
	}
	return nil
}

// remove deletes the folder of a locked suite and ends the lock. The manifest
// goes after the data, so an interrupted delete leaves a suite that is still
// listed and can be deleted again.
func (s *Store) remove(dir string, lock *fileLock) (err error) {
	released := false
	defer func() {
		if !released {
			err = errors.Join(err, lock.release())
		}
	}()
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		if entry.Name() == manifestName || entry.Name() == lockName {
			continue
		}
		if err := removeAll(filepath.Join(dir, entry.Name())); err != nil {
			return err
		}
	}
	if err := removeAll(filepath.Join(dir, manifestName)); err != nil {
		return err
	}
	// An open file cannot be removed on Windows.
	released = true
	if err := lock.release(); err != nil {
		return err
	}
	return removeAll(dir)
}
