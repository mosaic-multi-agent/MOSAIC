package app

import (
	"path/filepath"

	"mosaic-deploy/internal/domain"
)

// isSameNameForeignFile reports whether the index holds a file with the agent's numeric id at
// plannedPath that is not corroborated as the agent's deployed copy: a file of unknown origin
// at the agent's own file name.
func isSameNameForeignFile(agent domain.Agent, index DeployedAgentIndex, ev idMatchEvidence, plannedPath string) bool {
	entries := index.Lookup(agent.NumericID)
	planned := filepath.FromSlash(plannedPath)
	corroborated := ev.corroborated(agent.Key, entries)
	for _, e := range entries {
		if filepath.FromSlash(e.TargetPath) != planned {
			continue
		}
		if !containsEntryAt(corroborated, planned) {
			return true
		}
	}
	return false
}

// containsEntryAt reports whether entries has a member at the (separator-normalised) path.
func containsEntryAt(entries []DeployedAgentEntry, path string) bool {
	for _, e := range entries {
		if filepath.FromSlash(e.TargetPath) == path {
			return true
		}
	}
	return false
}

// probeSameNameForeignFile reads the file at the planned path and marks it present, foreign
// and not parse-failed, so it takes the conflict path in every agent format.
func probeSameNameForeignFile(workspace, plannedPath, modelKey string, src *domain.HarnessDescriptor) domain.DeployedArtifactState {
	state := probeDeployedArtifact(workspace, plannedPath, modelKey, domain.ArtifactAgent, src)
	state.Present = true
	state.ParseFailed = false
	state.ParseProblem = ""
	state.Foreign = true
	state.ExistingPath = ""
	return state
}
