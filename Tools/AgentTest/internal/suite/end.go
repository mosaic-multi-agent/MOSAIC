package suite

// EndReason names why a suite run ended.
type EndReason string

const (
	EndComplete       EndReason = "complete"
	EndStopped        EndReason = "stopped"         // user, either way, or ctx cancelled
	EndBlocked        EndReason = "blocked"         // launches kept failing
	EndSubjectChanged EndReason = "subject_changed" // CheckSubject returned an error
	EndSaveFailed     EndReason = "save_failed"     // Recorder returned an error
)

// End tells how a suite run ended.
type End struct {
	Reason  EndReason
	Message string // for EndBlocked: the last launch failure message
	Err     error  // for EndSubjectChanged and EndSaveFailed
}

// End tells how Run ended. Valid after Run has returned.
func (s *Suite) End() End {
	return s.end
}
