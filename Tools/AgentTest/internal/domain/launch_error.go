package domain

// SubjectLaunchedError marks an error that occurred after the subject process
// had been launched. An error without it makes no such claim and is treated as
// "the subject did not start".
type SubjectLaunchedError struct{ Err error }

// Error returns the text of Err, unchanged.
func (e *SubjectLaunchedError) Error() string {
	return e.Err.Error()
}

// Unwrap returns Err.
func (e *SubjectLaunchedError) Unwrap() error {
	return e.Err
}
