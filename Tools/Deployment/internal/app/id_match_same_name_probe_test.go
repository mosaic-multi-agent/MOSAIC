package app

// id_match_same_name_probe_test.go verifies what probeDeployedStateWithIndex reports for an
// agent file that sits at the agent's own planned path.
//
// Verified behaviours:
//   - A file carrying the agent's id at the planned path with no deploy stamp and no manifest
//     record is reported present and foreign (never parse-failed, no on-disk path), in Markdown
//     and Codex harnesses, also when a corroborated copy exists under another name.
//   - A stamped file, or an unstamped file recorded at that path, is not foreign.
//   - A file at the planned path with a different id is reported as before (not present).
//   - A corroborated file under another name is reported present with its on-disk path.

import (
	"path/filepath"
	"testing"

	"mosaic-deploy/internal/domain"
	"mosaic-deploy/internal/plan"
)

const sameNameFile = "agent-a.md"

// probeAgentWith probes the evidence agent, planned at agents-dir/agent-a<ext>, over the
// workspace through the id index built from it.
func probeAgentWith(t *testing.T, ws, planned string, desc *domain.HarnessDescriptor, ev idMatchEvidence) domain.DeployedArtifactState {
	t.Helper()
	agent := evidenceAgent()
	index, _ := buildDeployedAgentIndex(ws, filepath.ToSlash(filepath.Dir(planned)), desc)
	paths := plan.PlannedPaths{{Ref: domain.ArtifactRef{Kind: domain.ArtifactAgent, Key: agent.Key}, TargetPath: planned}}
	result, err := probeDeployedStateWithIndex(ws, paths, "model", nil, index, ev,
		map[string]domain.Agent{agent.Key: agent}, nil, desc)
	if err != nil {
		t.Fatalf("probeDeployedStateWithIndex: %v", err)
	}
	return result[planned]
}

func plannedMarkdown() string { return filepath.Join(evidenceAgentsDir, sameNameFile) }

func assertForeignAtPlannedPath(t *testing.T, state domain.DeployedArtifactState) {
	t.Helper()
	if !state.Present || !state.Foreign {
		t.Errorf("Present, Foreign = %v, %v; want true, true for a file of unknown origin at the planned path", state.Present, state.Foreign)
	}
	if state.ParseFailed {
		t.Error("ParseFailed = true; a cleanly parsed file must not be parse-failed")
	}
	if state.ExistingPath != "" {
		t.Errorf("ExistingPath = %q, want empty: the file sits at the planned path", state.ExistingPath)
	}
}

func TestProbeDeployedStateWithIndex_SameNamePlainIDFile_IsPresentAndForeign(t *testing.T) {
	defer failOnPanic(t)
	ws := t.TempDir()
	writeMarkdownIDFile(t, filepath.Join(ws, evidenceAgentsDir), sameNameFile, evidenceAgentID, "")

	state := probeAgentWith(t, ws, plannedMarkdown(), &domain.HarnessDescriptor{}, idMatchEvidence{})

	assertForeignAtPlannedPath(t, state)
}

func TestProbeDeployedStateWithIndex_SameNamePlainIDFile_WithStampedRenamedCopy_IsStillForeignAtPlannedPath(t *testing.T) {
	defer failOnPanic(t)
	ws := t.TempDir()
	dir := filepath.Join(ws, evidenceAgentsDir)
	writeMarkdownIDFile(t, dir, sameNameFile, evidenceAgentID, "")
	writeMarkdownIDFile(t, dir, "renamed.md", evidenceAgentID, stampKeys()[0])

	state := probeAgentWith(t, ws, plannedMarkdown(), &domain.HarnessDescriptor{}, idMatchEvidence{})

	assertForeignAtPlannedPath(t, state)
}

func TestProbeDeployedStateWithIndex_CodexSameNameUnstampedIDFile_IsPresentAndForeign(t *testing.T) {
	defer failOnPanic(t)
	ws := t.TempDir()
	dir := filepath.Join(ws, ".codex", "agents")
	writeCodexIDFile(t, dir, "agent-a.toml", evidenceAgentID, false)

	state := probeAgentWith(t, ws, filepath.Join(".codex", "agents", "agent-a.toml"), codexProbeDesc(), idMatchEvidence{})

	assertForeignAtPlannedPath(t, state)
}

func TestProbeDeployedStateWithIndex_SameNameStampedFile_IsNotForeign(t *testing.T) {
	defer failOnPanic(t)
	ws := t.TempDir()
	writeMarkdownIDFile(t, filepath.Join(ws, evidenceAgentsDir), sameNameFile, evidenceAgentID, stampKeys()[0])

	state := probeAgentWith(t, ws, plannedMarkdown(), &domain.HarnessDescriptor{}, idMatchEvidence{})

	if !state.Present || state.Foreign {
		t.Errorf("Present, Foreign = %v, %v; want true, false for a stamped deployment", state.Present, state.Foreign)
	}
	if state.ExistingPath != "" {
		t.Errorf("ExistingPath = %q, want empty for a file at the planned path", state.ExistingPath)
	}
}

func TestProbeDeployedStateWithIndex_SameNameUnstampedFileRecordedAtThatPath_IsNotForeign(t *testing.T) {
	defer failOnPanic(t)
	ws := t.TempDir()
	writeMarkdownIDFile(t, filepath.Join(ws, evidenceAgentsDir), sameNameFile, evidenceAgentID, "")
	ev := evidenceFor(t, evidenceHarness, recordedAt(evidenceAgentKey, plannedMarkdown()))

	state := probeAgentWith(t, ws, plannedMarkdown(), &domain.HarnessDescriptor{}, ev)

	if !state.Present || state.Foreign {
		t.Errorf("Present, Foreign = %v, %v; want true, false for a recorded deployment", state.Present, state.Foreign)
	}
}

func TestProbeDeployedStateWithIndex_SameNameFileWithDifferentID_KeepsTodaysResult(t *testing.T) {
	defer failOnPanic(t)
	ws := t.TempDir()
	writeMarkdownIDFile(t, filepath.Join(ws, evidenceAgentsDir), sameNameFile, "999", "")

	state := probeAgentWith(t, ws, plannedMarkdown(), &domain.HarnessDescriptor{}, idMatchEvidence{})

	if state.Present || state.Foreign {
		t.Errorf("Present, Foreign = %v, %v; want false, false: a file with another id is not this agent's", state.Present, state.Foreign)
	}
}

func TestProbeDeployedStateWithIndex_CorroboratedRenamedCopy_ReportsOnDiskPath(t *testing.T) {
	defer failOnPanic(t)
	ws := t.TempDir()
	writeMarkdownIDFile(t, filepath.Join(ws, evidenceAgentsDir), "renamed.md", evidenceAgentID, stampKeys()[0])

	state := probeAgentWith(t, ws, plannedMarkdown(), &domain.HarnessDescriptor{}, idMatchEvidence{})

	if !state.Present || state.Foreign {
		t.Fatalf("Present, Foreign = %v, %v; want true, false", state.Present, state.Foreign)
	}
	want := filepath.ToSlash(filepath.Join(evidenceAgentsDir, "renamed.md"))
	if got := filepath.ToSlash(state.ExistingPath); got != want {
		t.Errorf("ExistingPath = %q, want %q (the file on disk)", got, want)
	}
}

func TestProbeDeployedStateWithIndex_CorroboratedFileAtPlannedPath_HasNoOnDiskPath(t *testing.T) {
	defer failOnPanic(t)
	ws := t.TempDir()
	writeMarkdownIDFile(t, filepath.Join(ws, evidenceAgentsDir), sameNameFile, evidenceAgentID, stampKeys()[0])

	state := probeAgentWith(t, ws, plannedMarkdown(), &domain.HarnessDescriptor{}, idMatchEvidence{})

	if state.ExistingPath != "" {
		t.Errorf("ExistingPath = %q, want empty: the state was read at the planned path", state.ExistingPath)
	}
}
