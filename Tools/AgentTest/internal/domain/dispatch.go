package domain

import "strings"

// ArtifactDirection says which artifact list of a task message is meant.
type ArtifactDirection string

const (
	ArtifactInput  ArtifactDirection = "input"
	ArtifactOutput ArtifactDirection = "output"
)

// ArtifactRef names one artifact by any of its spellings.
type ArtifactRef struct {
	Direction ArtifactDirection
	Spellings []string // at least one; any one is enough
}

// IsZero reports whether r names no artifact.
func (r ArtifactRef) IsZero() bool {
	return r.Direction == "" && len(r.Spellings) == 0
}

// ExpandRunID returns a copy of r with the run ID placeholder replaced in
// every spelling. An empty runID changes nothing.
func (r ArtifactRef) ExpandRunID(runID string) ArtifactRef {
	r.Spellings = expandRunIDInPaths(r.Spellings, runID)
	return r
}

// DispatchSelector names a dispatch by agent and artifact, without a position.
type DispatchSelector struct {
	Identity CollaboratorIdentity
	Artifact ArtifactRef
	Match    int // 1-based; 0 means exactly one dispatch must fit
}

// ExpandRunID returns a copy of s with the run ID placeholder replaced. An
// empty runID changes nothing.
func (s DispatchSelector) ExpandRunID(runID string) DispatchSelector {
	s.Artifact = s.Artifact.ExpandRunID(runID)
	return s
}

// expandRunIDInPaths returns a copy of paths with the run ID placeholder
// replaced. It keeps nil and empty apart.
func expandRunIDInPaths(paths []string, runID string) []string {
	if paths == nil {
		return nil
	}
	out := make([]string, len(paths))
	for i, p := range paths {
		if runID != "" {
			out[i] = strings.ReplaceAll(p, RunIDPlaceholder, runID)
		} else {
			out[i] = p
		}
	}
	return out
}
