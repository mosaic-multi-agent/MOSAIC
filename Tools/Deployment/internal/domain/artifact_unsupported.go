package domain

// ArtifactUnsupportedError is ErrArtifactUnsupported together with the module's own words.
type ArtifactUnsupportedError struct {
	Reason string // error.message of the module, verbatim; may be empty
}

// Error returns ErrArtifactUnsupported's text, followed by the reason when there is one.
func (e *ArtifactUnsupportedError) Error() string {
	if e.Reason == "" {
		return ErrArtifactUnsupported.Error()
	}
	return ErrArtifactUnsupported.Error() + ": " + e.Reason
}

// Unwrap returns ErrArtifactUnsupported.
func (e *ArtifactUnsupportedError) Unwrap() error {
	return ErrArtifactUnsupported
}
