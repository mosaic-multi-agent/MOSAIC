package domain

import (
	"time"
)

// RunIDPlaceholder is expanded to the run's identifier in every authored
// surface whose content may reference the run's identity:
//
//   - a seed file's declared path
//   - a seed file's content (inline or $ref-resolved)
//   - a stub side effect's declared create-file path
//   - a stub side effect's content (inline or $ref-resolved)
//   - a stub's response content (the JSON returned to the subject)
//   - the registry's generic response content
//
// A stub's response is test-author-authored fixture content simulating
// what a sub-agent would say. Expanding {run_id} in it resolves a
// placeholder the test author deliberately wrote so the same fixture
// works across different run IDs. This does not alter anything the
// subject generated -- only framework-controlled content.
const RunIDPlaceholder = "{run_id}"

// RunState is the document shared between the driver and every interceptor
// process. It is read-modify-written as a unit, which is why it is one JSON
// document rather than a directory of shards.
type RunState struct {
	SchemaVersion int    `json:"schema_version"`
	TestID        string `json:"test_id"`
	RunNumber     int    `json:"run_number"`

	// RunID is the run's identifier, persisted by the driver at setup so
	// every short-lived interceptor process can read it back. An interceptor
	// process has no other reach to it: it receives only its workspace,
	// control directory, harness and phase. This is the same reason TestID
	// and RunNumber live here rather than arriving as flags.
	RunID string `json:"run_id"`

	// SequenceCounter is the global 1-based invocation counter. It names
	// invocations; it is never used to match a stub.
	SequenceCounter int `json:"sequence_counter"`

	// CollaboratorCounters maps CollaboratorIdentity.Key() to the number of
	// invocations seen for that identity. The per-identity ordinal used for
	// matching is this value plus one.
	CollaboratorCounters map[string]int `json:"collaborator_counters"`

	// EarlyExitThreshold is the invocation count after which every further
	// call halts. Zero means no threshold.
	EarlyExitThreshold int  `json:"early_exit_threshold"`
	EarlyExitTriggered bool `json:"early_exit_triggered"`
	TurnLimit          int  `json:"turn_limit"`

	// Dispatches holds every numbered dispatch, including refused ones, in
	// sequence order.
	Dispatches []TrackedDispatch `json:"dispatches,omitempty"`

	// FinishedSeqs records the sequence number of every finished dispatch. The
	// early stop is decided from it.
	FinishedSeqs map[int]bool `json:"finished_seqs,omitempty"`
}

// StateDelta is the mutation a decision implies. The pure core returns it;
// the imperative shell applies it inside the lock.
type StateDelta struct {
	SequenceIncrement      int
	CollaboratorIncrements map[string]int
	SetEarlyExitTriggered  bool

	// TrackDispatches appends to RunState.Dispatches.
	TrackDispatches []TrackedDispatch

	// SettleDispatches finishes waiting dispatches. Settling one that is not
	// waiting has no effect.
	SettleDispatches []DispatchSettlement

	// FinishSeqs marks these sequence numbers in RunState.FinishedSeqs.
	FinishSeqs []int
}

// Apply is a pure state transition, so a test can assert on a delta without a
// filesystem and the shell has exactly one way to mutate state.
//
// Apply never mutates s: every map it touches is copied first, so the
// receiver remains valid for a caller that still holds it (e.g. a retried
// read-modify-write).
func (s RunState) Apply(d StateDelta) RunState {
	next := s

	next.CollaboratorCounters = cloneIntMap(s.CollaboratorCounters)

	next.SequenceCounter += d.SequenceIncrement

	for key, inc := range d.CollaboratorIncrements {
		if next.CollaboratorCounters == nil {
			next.CollaboratorCounters = map[string]int{}
		}
		next.CollaboratorCounters[key] += inc
	}

	if d.SetEarlyExitTriggered {
		next.EarlyExitTriggered = true
	}

	next.Dispatches = applyDispatches(s.Dispatches, d)
	next.FinishedSeqs = applyFinished(s.FinishedSeqs, d.FinishSeqs)

	return next
}

func cloneIntMap(m map[string]int) map[string]int {
	if m == nil {
		return nil
	}
	out := make(map[string]int, len(m))
	for k, v := range m {
		out[k] = v
	}
	return out
}

// NextOrdinal reports the per-identity ordinal the next call to id will
// carry.
func (s RunState) NextOrdinal(id CollaboratorIdentity) int {
	return s.CollaboratorCounters[id.Key()] + 1
}

// LockInfo records who holds the runstate lock, so liveness and staleness
// are decidable by another process.
type LockInfo struct {
	PID        int       `json:"pid"`
	Host       string    `json:"host"`
	AcquiredAt time.Time `json:"acquired_at"`
	ControlDir string    `json:"control_dir"`
	Nonce      string    `json:"nonce"` // distinguishes reclaim attempts
}
