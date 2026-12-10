package app

// id_match_scan_test.go verifies that Update's workspace scan applies the same corroboration
// rule as the id index in its numeric-id step.
//
// Verified behaviours:
//   - A foreign file (plain id, no stamp, no record) is not matched to the catalog agent by
//     id and is neither Matched nor HarnessOnly; its later steps apply as before.
//   - Each evidence kind matches by id: current stamp, older transform stamp, manifest record
//     at the file's own path, record at a vanished path (rename).
//   - A foreign file next to a corroborated copy of the same id is not matched; two corroborated
//     files with the same id both match (the ambiguity is reported by resolveDeployedPath).
//   - Codex: a stamped file with an id comment matches; an unstamped one and a plain TOML id do not.

import (
	"path/filepath"
	"testing"

	"mosaic-deploy/internal/domain"
)

const scanAgentsDir = ".mosaic"

// evidenceScanCatalog returns a catalog holding agent-a (id 42) and agent-b (no id clash).
func evidenceScanCatalog() *scanCatalog {
	cat := newScanCatalog()
	a := domain.Agent{Key: evidenceAgentKey, NumericID: evidenceAgentID, Role: domain.RoleSubagent}
	b := domain.Agent{Key: "agent-b", NumericID: "43", Role: domain.RoleSubagent}
	cat.byNumericID[a.NumericID], cat.byKey[a.Key] = a, a
	cat.byNumericID[b.NumericID], cat.byKey[b.Key] = b, b
	return cat
}

// matchedFiles returns the file names of the scan's Matched entries, in order.
func matchedFiles(scan WorkspaceAgentScan) []string {
	var out []string
	for _, m := range scan.Matched {
		out = append(out, m.FileName)
	}
	return out
}

func scanEvidenceDir(t *testing.T, ev idMatchEvidence, write func(dir string)) WorkspaceAgentScan {
	t.Helper()
	ws := t.TempDir()
	write(filepath.Join(ws, scanAgentsDir))
	scan, _ := scanWorkspaceAgents(ws, scanAgentsDir, evidenceScanCatalog(), &domain.HarnessDescriptor{}, ev)
	return scan
}

func TestScanWorkspaceAgents_ForeignIDFile_IsNotMatchedByID(t *testing.T) {
	defer failOnPanic(t)

	scan := scanEvidenceDir(t, idMatchEvidence{}, func(dir string) {
		writeMarkdownIDFile(t, dir, "foreign.md", evidenceAgentID, "")
	})

	if len(scan.Matched) != 0 || len(scan.HarnessOnly) != 0 {
		t.Errorf("Matched = %v, HarnessOnly = %d; a foreign file must be left alone",
			matchedFiles(scan), len(scan.HarnessOnly))
	}
}

func TestScanWorkspaceAgents_ForeignIDFile_StillMatchesByFileNameKey(t *testing.T) {
	defer failOnPanic(t)

	// A plain-id file named after another catalog agent: the filename-key step applies as today.
	scan := scanEvidenceDir(t, idMatchEvidence{}, func(dir string) {
		writeMarkdownIDFile(t, dir, "agent-b.md", evidenceAgentID, "")
	})

	if len(scan.Matched) != 1 {
		t.Fatalf("Matched = %v, want the filename-key match of agent-b", matchedFiles(scan))
	}
	if m := scan.Matched[0]; m.AgentKey != "agent-b" || m.MatchedBy != MatchByFileNameKey {
		t.Errorf("match = %+v, want agent-b by filename key, not agent-a by id", m)
	}
}

func TestScanWorkspaceAgents_EachStampKey_MatchesByID(t *testing.T) {
	for _, key := range stampKeys() {
		t.Run(key, func(t *testing.T) {
			defer failOnPanic(t)

			scan := scanEvidenceDir(t, idMatchEvidence{}, func(dir string) {
				writeMarkdownIDFile(t, dir, "renamed.md", evidenceAgentID, key)
			})

			if len(scan.Matched) != 1 || scan.Matched[0].AgentKey != evidenceAgentKey ||
				scan.Matched[0].MatchedBy != MatchByNumericID {
				t.Errorf("Matched = %+v, want renamed.md matched to agent-a by numeric id", scan.Matched)
			}
		})
	}
}

func TestScanWorkspaceAgents_RecordAtOwnPath_MatchesUnstampedFileByID(t *testing.T) {
	defer failOnPanic(t)
	ev := evidenceFor(t, evidenceHarness, recordedAt(evidenceAgentKey, filepath.Join(scanAgentsDir, "mine.md")))

	scan := scanEvidenceDir(t, ev, func(dir string) {
		writeMarkdownIDFile(t, dir, "mine.md", evidenceAgentID, "")
	})

	if len(scan.Matched) != 1 || scan.Matched[0].MatchedBy != MatchByNumericID {
		t.Errorf("Matched = %+v, want mine.md matched by numeric id through its manifest record", scan.Matched)
	}
}

func TestScanWorkspaceAgents_RecordAtVanishedPath_MatchesRenamedUnstampedFile(t *testing.T) {
	defer failOnPanic(t)
	ev := evidenceFor(t, evidenceHarness, vanishedAt(evidenceAgentKey, filepath.Join(scanAgentsDir, "agent-a.md")))

	scan := scanEvidenceDir(t, ev, func(dir string) {
		writeMarkdownIDFile(t, dir, "renamed.md", evidenceAgentID, "")
	})

	if len(scan.Matched) != 1 || scan.Matched[0].MatchedBy != MatchByNumericID {
		t.Errorf("Matched = %+v, want renamed.md matched by numeric id: its recorded path vanished", scan.Matched)
	}
}

func TestScanWorkspaceAgents_ForeignNextToCorroboratedCopy_OnlyCopyMatches(t *testing.T) {
	defer failOnPanic(t)

	scan := scanEvidenceDir(t, idMatchEvidence{}, func(dir string) {
		writeMarkdownIDFile(t, dir, "foreign.md", evidenceAgentID, "")
		writeMarkdownIDFile(t, dir, "real.md", evidenceAgentID, stampKeys()[0])
	})

	if got := matchedFiles(scan); len(got) != 1 || got[0] != "real.md" {
		t.Errorf("Matched = %v, want only real.md", got)
	}
}

func TestScanWorkspaceAgents_TwoCorroboratedFilesWithSameID_BothMatch(t *testing.T) {
	defer failOnPanic(t)

	scan := scanEvidenceDir(t, idMatchEvidence{}, func(dir string) {
		writeMarkdownIDFile(t, dir, "one.md", evidenceAgentID, stampKeys()[0])
		writeMarkdownIDFile(t, dir, "two.md", evidenceAgentID, stampKeys()[0])
	})

	if got := matchedFiles(scan); len(got) != 2 {
		t.Errorf("Matched = %v, want both stamped files", got)
	}
}

func TestScanWorkspaceAgents_Codex_OnlyStampedIDFileMatches(t *testing.T) {
	defer failOnPanic(t)
	ws := t.TempDir()
	dir := filepath.Join(ws, ".codex/agents")
	writeCodexIDFile(t, dir, "stamped.toml", evidenceAgentID, true)
	writeCodexIDFile(t, dir, "bare.toml", "43", false)
	writePlainTomlIDFile(t, dir, "plain.toml", "43")

	scan, _ := scanWorkspaceAgents(ws, ".codex/agents", evidenceScanCatalog(), codexIndexDesc(), idMatchEvidence{})

	if got := matchedFiles(scan); len(got) != 1 || got[0] != "stamped.toml" {
		t.Errorf("Matched = %v, want only stamped.toml; unstamped Codex id files are foreign", got)
	}
}
