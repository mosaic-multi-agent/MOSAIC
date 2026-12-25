package savedsuite

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sync"

	"mosaic-agent-test/internal/domain"
	"mosaic-agent-test/internal/suitecheck"
)

var errClosed = errors.New("savedsuite: handle is closed")

type repetitionKey struct {
	test   string
	number int
}

// Handle is a saved suite opened for exclusive use.
type Handle struct {
	mu    sync.Mutex
	dir   string
	lock  *fileLock // nil after Close
	state savedState
	saved map[repetitionKey]bool
}

func newHandle(dir string, lock *fileLock, state savedState) *Handle {
	h := &Handle{dir: dir, lock: lock, state: state}
	h.index()
	return h
}

func (h *Handle) index() {
	h.saved = map[repetitionKey]bool{}
	for _, r := range h.state.records {
		h.saved[repetitionKey{r.TestID, r.Number}] = true
	}
}

// Suite returns the saved state, including what this handle has written.
func (h *Handle) Suite() Suite {
	h.mu.Lock()
	defer h.mu.Unlock()
	s := h.state.suite()
	s.Header.Tests = slices.Clone(s.Header.Tests)
	return s
}

// SaveRepetition saves one finished repetition. It may be called concurrently.
func (h *Handle) SaveRepetition(r domain.RepetitionResult) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.lock == nil {
		return errClosed
	}
	if err := h.checkNew(r); err != nil {
		return err
	}
	line, err := encodeRecord(r)
	if err != nil {
		return fmt.Errorf("savedsuite: save %q repetition %d: %w", r.TestID, r.Number, err)
	}
	// What is kept in memory is what a reader of the file gets.
	stored, err := decodeRecord(line[:len(line)-1])
	if err != nil {
		return fmt.Errorf("savedsuite: save %q repetition %d: %w", r.TestID, r.Number, err)
	}
	path := filepath.Join(h.dir, recordsName(h.state.manifest.Generation))
	if err := appendAt(path, h.state.size, line); err != nil {
		return fmt.Errorf("savedsuite: save %q repetition %d: %w", r.TestID, r.Number, err)
	}
	h.state.size += int64(len(line))
	h.state.records = append(h.state.records, stored)
	h.saved[repetitionKey{r.TestID, r.Number}] = true
	return nil
}

// checkNew refuses a repetition that is not planned or already saved.
func (h *Handle) checkNew(r domain.RepetitionResult) error {
	tests := h.state.manifest.Header.Tests
	i := slices.IndexFunc(tests, func(t TestPlan) bool { return t.ID == r.TestID })
	switch {
	case i < 0:
		return fmt.Errorf("savedsuite: test %q is not planned", r.TestID)
	case r.Number < 1 || r.Number > tests[i].Repetitions:
		return fmt.Errorf("savedsuite: repetition %d of %q is not planned", r.Number, r.TestID)
	case h.saved[repetitionKey{r.TestID, r.Number}]:
		return fmt.Errorf("savedsuite: repetition %d of %q is already saved", r.Number, r.TestID)
	}
	return nil
}

// SaveOutput keeps the output of one run. It may be called concurrently.
func (h *Handle) SaveOutput(o domain.RunOutput) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.lock == nil {
		return errClosed
	}
	if err := writeOutput(h.dir, o); err != nil {
		return fmt.Errorf("savedsuite: save output of run %q: %w", o.Key.RunID, err)
	}
	return nil
}

// RestartTests drops all repetitions of the given tests and records their new
// plans and the new subject, in one step. Kept output stays.
func (h *Handle) RestartTests(plans []TestPlan, subject suitecheck.Subject) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.lock == nil {
		return errClosed
	}
	next := h.state.manifest
	next.Generation++
	next.Header.Subject = subject
	next.Header.Tests = slices.Clone(next.Header.Tests)
	restarted := map[string]bool{}
	for _, plan := range plans {
		i := slices.IndexFunc(next.Header.Tests, func(t TestPlan) bool { return t.ID == plan.ID })
		if i < 0 {
			return fmt.Errorf("savedsuite: test %q is not planned", plan.ID)
		}
		next.Header.Tests[i] = plan
		restarted[plan.ID] = true
	}
	if err := h.replaceState(next, restarted); err != nil {
		return fmt.Errorf("savedsuite: restart tests: %w", err)
	}
	return nil
}

// replaceState writes the record file of the next generation without the
// dropped tests, then makes it current by replacing the manifest.
func (h *Handle) replaceState(next manifest, dropped map[string]bool) error {
	var content []byte
	var kept []domain.RepetitionResult
	for _, r := range h.state.records {
		if dropped[r.TestID] {
			continue
		}
		line, err := encodeRecord(r)
		if err != nil {
			return err
		}
		content = append(content, line...)
		kept = append(kept, r)
	}
	encoded, err := marshal(next)
	if err != nil {
		return err
	}
	stored, err := unmarshal[manifest](encoded)
	if err != nil {
		return err
	}
	if err := writeNewFile(filepath.Join(h.dir, recordsName(next.Generation)), content); err != nil {
		return err
	}
	if err := writeFileAtomic(filepath.Join(h.dir, manifestName), encoded); err != nil {
		return err
	}
	// A leftover record file is ignored, so failing to remove it does no harm.
	_ = os.Remove(filepath.Join(h.dir, recordsName(h.state.manifest.Generation)))
	h.state = savedState{manifest: stored, records: kept, size: int64(len(content))}
	h.index()
	return nil
}

// Close ends the exclusive use. Further calls do nothing.
func (h *Handle) Close() error {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.lock == nil {
		return nil
	}
	err := h.lock.release()
	h.lock = nil
	return err
}
