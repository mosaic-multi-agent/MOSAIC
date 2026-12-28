package domain

// UnsupportedArtifact is an artifact a run skips because the harness does not support its kind.
type UnsupportedArtifact struct {
	Ref    ArtifactRef
	Reason string // the module's own words
}

// Message returns the line shown on every surface.
func (u UnsupportedArtifact) Message() string {
	line := string(u.Ref.Kind) + " " + u.Ref.Key + " skipped: the harness does not support it"
	if u.Reason != "" {
		line += " (" + u.Reason + ")"
	}
	return line
}
