package app

// id_match_resolution_test.go verifies the corroboration rule as seen through the id index
// (buildDeployedAgentIndex records the deploy stamp per file), path resolution
// (resolveDeployedPath) and the deployed-state probe (probeDeployedStateWithIndex).
//
// Verified behaviours:
//   - The index marks a file Stamped for every recognised stamp key (current harness version
//     stamp and older transform version stamp), for Markdown and Codex files, and leaves a
//     plain-id file unstamped; a plain TOML id in Codex is not an id.
//   - A foreign file (plain id, no stamp, no record) is not resolved as the agent.
//   - Each evidence kind resolves the file: stamp, record at own path, record at a vanished path.
//   - A foreign file next to a corroborated copy is not an ambiguity; two corroborated copies
//     still give ErrAmbiguousDeployedID and the error names only the corroborated paths.
//   - The probe reports a foreign file under another name as not deployed at the planned path.

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"mosaic-deploy/internal/domain"
	"mosaic-deploy/internal/plan"
)

func evidenceAgent() domain.Agent {
	return domain.Agent{Key: evidenceAgentKey, NumericID: evidenceAgentID, Role: domain.RoleWorker}
}

// ---------------------------------------------------------------------------
// Index: Stamped flag
// ---------------------------------------------------------------------------

func TestBuildDeployedAgentIndex_EachStampKey_MarksEntryStamped(t *testing.T) {
	for _, key := range stampKeys() {
		t.Run(key, func(t *testing.T) {
			ws := t.TempDir()
			writeMarkdownIDFile(t, filepath.Join(ws, evidenceAgentsDir), "agent.md", evidenceAgentID, key)

			index, _ := buildDeployedAgentIndex(ws, evidenceAgentsDir, &domain.HarnessDescriptor{})

			entries := index.Lookup(evidenceAgentID)
			if len(entries) != 1 || !entries[0].Stamped {
				t.Errorf("entries = %+v, want one entry with Stamped true for stamp key %q", entries, key)
			}
		})
	}
}

func TestBuildDeployedAgentIndex_PlainIDFile_IsIndexedUnstamped(t *testing.T) {
	ws := t.TempDir()
	writeMarkdownIDFile(t, filepath.Join(ws, evidenceAgentsDir), "plain.md", evidenceAgentID, "")

	index, _ := buildDeployedAgentIndex(ws, evidenceAgentsDir, &domain.HarnessDescriptor{})

	entries := index.Lookup(evidenceAgentID)
	if len(entries) != 1 {
		t.Fatalf("entries = %+v, want the plain-id file still indexed once", entries)
	}
	if entries[0].Stamped {
		t.Error("entry.Stamped = true for a file with only a plain id, want false")
	}
}

func TestBuildDeployedAgentIndex_Codex_StampInCommentBlock_MarksEntryStamped(t *testing.T) {
	ws := t.TempDir()
	dir := filepath.Join(ws, ".codex/agents")
	writeCodexIDFile(t, dir, "stamped.toml", "99", true)
	writeCodexIDFile(t, dir, "bare.toml", "98", false)

	index, _ := buildDeployedAgentIndex(ws, ".codex/agents", codexIndexDesc())

	if e := index.Lookup("99"); len(e) != 1 || !e[0].Stamped {
		t.Errorf("Lookup(99) = %+v, want one stamped entry", e)
	}
	if e := index.Lookup("98"); len(e) != 1 || e[0].Stamped {
		t.Errorf("Lookup(98) = %+v, want one unstamped entry", e)
	}
}

func TestBuildDeployedAgentIndex_Codex_PlainTomlID_IsNotIndexed(t *testing.T) {
	ws := t.TempDir()
	writePlainTomlIDFile(t, filepath.Join(ws, ".codex/agents"), "plain.toml", "55")

	index, _ := buildDeployedAgentIndex(ws, ".codex/agents", codexIndexDesc())

	if e := index.Lookup("55"); len(e) != 0 {
		t.Errorf("Lookup(55) = %+v, want none: a plain TOML id is not an agent id", e)
	}
}

// ---------------------------------------------------------------------------
// resolveDeployedPath
// ---------------------------------------------------------------------------

func TestResolveDeployedPath_ForeignFile_IsNotResolved(t *testing.T) {
	defer failOnPanic(t)
	index := DeployedAgentIndex{evidenceAgentID: {entryAt("foreign.md", false)}}

	path, err := resolveDeployedPath(evidenceAgent(), index, idMatchEvidence{}, filepath.Join(evidenceAgentsDir, "agent-a.md"))

	if err != nil {
		t.Fatalf("resolveDeployedPath: unexpected error %v", err)
	}
	if path != "" {
		t.Errorf("path = %q, want \"\": a plain-id file without evidence is not the agent's deployed copy", path)
	}
}

func TestResolveDeployedPath_StampedRenamedCopy_IsResolved(t *testing.T) {
	defer failOnPanic(t)
	stamped := entryAt("renamed.md", true)
	index := DeployedAgentIndex{evidenceAgentID: {stamped}}

	path, err := resolveDeployedPath(evidenceAgent(), index, idMatchEvidence{}, "unused")

	if err != nil || path != stamped.TargetPath {
		t.Errorf("path, err = %q, %v; want %q, nil", path, err, stamped.TargetPath)
	}
}

func TestResolveDeployedPath_RecordAtOwnPath_ResolvesUnstampedFile(t *testing.T) {
	defer failOnPanic(t)
	plain := entryAt("agent-a.md", false)
	ev := evidenceFor(t, evidenceHarness, recordedAt(evidenceAgentKey, plain.TargetPath))
	index := DeployedAgentIndex{evidenceAgentID: {plain}}

	path, err := resolveDeployedPath(evidenceAgent(), index, ev, "unused")

	if err != nil || path != plain.TargetPath {
		t.Errorf("path, err = %q, %v; want %q, nil", path, err, plain.TargetPath)
	}
}

func TestResolveDeployedPath_RecordAtVanishedPath_ResolvesRenamedUnstampedFile(t *testing.T) {
	defer failOnPanic(t)
	renamed := entryAt("renamed.md", false)
	ev := evidenceFor(t, evidenceHarness, vanishedAt(evidenceAgentKey, filepath.Join(evidenceAgentsDir, "agent-a.md")))
	index := DeployedAgentIndex{evidenceAgentID: {renamed}}

	path, err := resolveDeployedPath(evidenceAgent(), index, ev, "unused")

	if err != nil || path != renamed.TargetPath {
		t.Errorf("path, err = %q, %v; want %q, nil", path, err, renamed.TargetPath)
	}
}

func TestResolveDeployedPath_VanishedRecordNextToPresentRecord_ForeignFileIsNotResolved(t *testing.T) {
	defer failOnPanic(t)
	foreign := entryAt("foreign.md", false)
	own := entryAt("agent-a.md", false)
	ev := evidenceFor(t, evidenceHarness,
		vanishedAt(evidenceAgentKey, filepath.Join(evidenceAgentsDir, "old.md")),
		recordedAt(evidenceAgentKey, own.TargetPath),
	)
	index := DeployedAgentIndex{evidenceAgentID: {foreign}}

	path, err := resolveDeployedPath(evidenceAgent(), index, ev, "unused")

	if err != nil {
		t.Fatalf("resolveDeployedPath: unexpected error %v", err)
	}
	if path != "" {
		t.Errorf("path = %q, want \"\": another present file is the agent's recorded deployment, so the vanished record is no rename evidence", path)
	}
}

func TestResolveDeployedPath_ForeignNextToCorroboratedCopy_IsNotAmbiguous(t *testing.T) {
	defer failOnPanic(t)
	stamped := entryAt("real.md", true)
	foreign := entryAt("foreign.md", false)
	index := DeployedAgentIndex{evidenceAgentID: {foreign, stamped}}

	path, err := resolveDeployedPath(evidenceAgent(), index, idMatchEvidence{}, "unused")

	if err != nil {
		t.Fatalf("resolveDeployedPath: %v; a foreign file must never count towards ambiguity", err)
	}
	if path != stamped.TargetPath {
		t.Errorf("path = %q, want the corroborated copy %q", path, stamped.TargetPath)
	}
}

func TestResolveDeployedPath_TwoCorroboratedCopies_StillAmbiguousNamingOnlyThem(t *testing.T) {
	defer failOnPanic(t)
	one, two := entryAt("one.md", true), entryAt("two.md", true)
	foreign := entryAt("foreign.md", false)
	index := DeployedAgentIndex{evidenceAgentID: {one, foreign, two}}

	_, err := resolveDeployedPath(evidenceAgent(), index, idMatchEvidence{}, "unused")

	if !errors.Is(err, ErrAmbiguousDeployedID) {
		t.Fatalf("err = %v, want ErrAmbiguousDeployedID", err)
	}
	for _, e := range []DeployedAgentEntry{one, two} {
		if !strings.Contains(err.Error(), e.TargetPath) {
			t.Errorf("error %q does not name corroborated path %q", err, e.TargetPath)
		}
	}
	if strings.Contains(err.Error(), foreign.TargetPath) {
		t.Errorf("error %q names the foreign path %q, want only corroborated paths", err, foreign.TargetPath)
	}
}

// ---------------------------------------------------------------------------
// probeDeployedStateWithIndex
// ---------------------------------------------------------------------------

func probeEvidenceAgent(t *testing.T, ws string, index DeployedAgentIndex, ev idMatchEvidence) domain.DeployedArtifactState {
	t.Helper()
	agent := evidenceAgent()
	planned := filepath.Join(evidenceAgentsDir, "agent-a.md")
	paths := plan.PlannedPaths{{Ref: domain.ArtifactRef{Kind: domain.ArtifactAgent, Key: agent.Key}, TargetPath: planned}}
	result, err := probeDeployedStateWithIndex(ws, paths, "", nil, index, ev,
		map[string]domain.Agent{agent.Key: agent}, nil, &domain.HarnessDescriptor{})
	if err != nil {
		t.Fatalf("probeDeployedStateWithIndex: %v", err)
	}
	return result[planned]
}

func TestProbeDeployedStateWithIndex_ForeignFileUnderOtherName_AgentIsNotPresent(t *testing.T) {
	defer failOnPanic(t)
	ws := t.TempDir()
	writeMarkdownIDFile(t, filepath.Join(ws, evidenceAgentsDir), "foreign.md", evidenceAgentID, "")
	index, _ := buildDeployedAgentIndex(ws, evidenceAgentsDir, &domain.HarnessDescriptor{})

	state := probeEvidenceAgent(t, ws, index, idMatchEvidence{})

	if state.Present {
		t.Error("state.Present = true; the agent must count as not deployed when only a foreign file carries its id")
	}
}

func TestProbeDeployedStateWithIndex_RecordAtOwnPath_UnstampedFileIsPresent(t *testing.T) {
	defer failOnPanic(t)
	ws := t.TempDir()
	writeMarkdownIDFile(t, filepath.Join(ws, evidenceAgentsDir), "agent-a.md", evidenceAgentID, "")
	index, _ := buildDeployedAgentIndex(ws, evidenceAgentsDir, &domain.HarnessDescriptor{})
	ev := evidenceFor(t, evidenceHarness, recordedAt(evidenceAgentKey, filepath.Join(evidenceAgentsDir, "agent-a.md")))

	state := probeEvidenceAgent(t, ws, index, ev)

	if !state.Present {
		t.Error("state.Present = false; an unstamped file at the agent's recorded path is its deployed copy")
	}
}

func TestProbeDeployedStateWithIndex_VanishedRecord_RenamedUnstampedFileIsPresent(t *testing.T) {
	defer failOnPanic(t)
	ws := t.TempDir()
	writeMarkdownIDFile(t, filepath.Join(ws, evidenceAgentsDir), "renamed.md", evidenceAgentID, "")
	index, _ := buildDeployedAgentIndex(ws, evidenceAgentsDir, &domain.HarnessDescriptor{})
	ev := evidenceFor(t, evidenceHarness, vanishedAt(evidenceAgentKey, filepath.Join(evidenceAgentsDir, "agent-a.md")))

	state := probeEvidenceAgent(t, ws, index, ev)

	if !state.Present {
		t.Error("state.Present = false; the renamed file is the deployed copy of the record that vanished")
	}
}

func TestProbeDeployedStateWithIndex_StampedRenamedCopy_AgentIsPresent(t *testing.T) {
	defer failOnPanic(t)
	ws := t.TempDir()
	writeMarkdownIDFile(t, filepath.Join(ws, evidenceAgentsDir), "renamed.md", evidenceAgentID, stampKeys()[0])
	index, _ := buildDeployedAgentIndex(ws, evidenceAgentsDir, &domain.HarnessDescriptor{})

	state := probeEvidenceAgent(t, ws, index, idMatchEvidence{})

	if !state.Present {
		t.Error("state.Present = false; a stamped renamed copy must still be found by id")
	}
	if _, err := os.Stat(filepath.Join(ws, evidenceAgentsDir, "renamed.md")); err != nil {
		t.Errorf("renamed file changed by probing: %v", err)
	}
}
