package domain

// StateResidue is what a run's correlation state still held when the run
// ended. Captured from the persisted run state at snapshot time and carried
// on the evidence, so the verdict engine can raise a condition about it
// without reading a file.
type StateResidue struct {
	// Unreadable is set when the run state could not be read back at
	// snapshot time, so an unreadable state is never folded into the
	// evidence as an empty one that reads like "nothing leaked". Empty
	// otherwise.
	Unreadable string

	// Held are replies that had not been released when the run ended.
	Held []HeldReply
}

// HeldReply is one reply still held at end of run.
type HeldReply struct {
	Seq      int
	Identity CollaboratorIdentity
	// Awaiting describes the unmet release condition; empty when there is none.
	Awaiting string
	// GivenUp is true when the harness ended the wait before the run ended.
	GivenUp bool
}
