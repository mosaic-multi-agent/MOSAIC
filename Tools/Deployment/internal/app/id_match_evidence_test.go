package app

// id_match_evidence_test.go verifies idMatchEvidence.corroborated, the single rule that decides
// which files carrying a catalog agent's numeric id are that agent's deployed copy.
//
// Verified behaviours:
//   - A stamped file is corroborated without any manifest evidence.
//   - A file with only a plain id, no stamp and no record is foreign (not returned).
//   - A manifest record at the file's own path (separator-normalised) corroborates it.
//   - A record of another agent, or of another harness, does not corroborate it.
//   - A record at a vanished path corroborates an unstamped file (rename) only when no
//     record of the agent is present on disk; records of other harnesses do not count.
//   - An entry without strong evidence is never returned next to one with strong evidence.
//   - Several corroborated entries are returned together, in input order.

import (
	"path/filepath"
	"testing"
)

func TestCorroborated_StampedEntry_IsCorroboratedWithoutManifest(t *testing.T) {
	defer failOnPanic(t)
	stamped := entryAt("renamed.md", true)

	got := idMatchEvidence{}.corroborated(evidenceAgentKey, []DeployedAgentEntry{stamped})

	if !samePaths(got, stamped) {
		t.Errorf("corroborated = %v, want the stamped entry only", pathsOf(got))
	}
}

func TestCorroborated_PlainIDWithoutEvidence_IsForeign(t *testing.T) {
	defer failOnPanic(t)
	plain := entryAt("other.md", false)

	got := idMatchEvidence{}.corroborated(evidenceAgentKey, []DeployedAgentEntry{plain})

	if len(got) != 0 {
		t.Errorf("corroborated = %v, want none: no stamp and no record means foreign", pathsOf(got))
	}
}

func TestCorroborated_RecordAtOwnPath_CorroboratesUnstampedFile(t *testing.T) {
	defer failOnPanic(t)
	plain := entryAt("agent-a.md", false)
	ev := evidenceFor(t, evidenceHarness, recordedAt(evidenceAgentKey, plain.TargetPath))

	got := ev.corroborated(evidenceAgentKey, []DeployedAgentEntry{plain})

	if !samePaths(got, plain) {
		t.Errorf("corroborated = %v, want the recorded file", pathsOf(got))
	}
}

func TestCorroborated_RecordPathCompareIsSeparatorNormalised(t *testing.T) {
	defer failOnPanic(t)
	plain := entryAt("agent-a.md", false)
	// The manifest stores forward slashes; the index entry uses the OS separator.
	ev := evidenceFor(t, evidenceHarness, recordedAt(evidenceAgentKey, filepath.ToSlash(plain.TargetPath)))

	got := ev.corroborated(evidenceAgentKey, []DeployedAgentEntry{plain})

	if !samePaths(got, plain) {
		t.Errorf("corroborated = %v, want the file recorded with slash separators", pathsOf(got))
	}
}

func TestCorroborated_RecordOfAnotherAgentAtPath_DoesNotCorroborate(t *testing.T) {
	defer failOnPanic(t)
	plain := entryAt("agent-a.md", false)
	ev := evidenceFor(t, evidenceHarness, recordedAt("agent-b", plain.TargetPath))

	got := ev.corroborated(evidenceAgentKey, []DeployedAgentEntry{plain})

	if len(got) != 0 {
		t.Errorf("corroborated = %v, want none: the record belongs to another agent", pathsOf(got))
	}
}

func TestCorroborated_RecordOfAnotherHarness_DoesNotCorroborate(t *testing.T) {
	defer failOnPanic(t)
	plain := entryAt("agent-a.md", false)
	ev := evidenceFor(t, evidenceHarness, evidenceRecord{
		Harness: "other-harness", Key: evidenceAgentKey, Path: plain.TargetPath, OnDisk: true,
	})

	got := ev.corroborated(evidenceAgentKey, []DeployedAgentEntry{plain})

	if len(got) != 0 {
		t.Errorf("corroborated = %v, want none: only the run's own harness records count", pathsOf(got))
	}
}

func TestCorroborated_RecordPresentElsewhere_DoesNotCorroborateOtherFile(t *testing.T) {
	defer failOnPanic(t)
	foreign := entryAt("foreign.md", false)
	ev := evidenceFor(t, evidenceHarness, recordedAt(evidenceAgentKey, filepath.Join(evidenceAgentsDir, "real.md")))

	got := ev.corroborated(evidenceAgentKey, []DeployedAgentEntry{foreign})

	if len(got) != 0 {
		t.Errorf("corroborated = %v, want none: the agent's recorded copy is another file", pathsOf(got))
	}
}

func TestCorroborated_VanishedRecord_CorroboratesRenamedUnstampedFile(t *testing.T) {
	defer failOnPanic(t)
	renamed := entryAt("renamed.md", false)
	ev := evidenceFor(t, evidenceHarness, vanishedAt(evidenceAgentKey, filepath.Join(evidenceAgentsDir, "agent-a.md")))

	got := ev.corroborated(evidenceAgentKey, []DeployedAgentEntry{renamed})

	if !samePaths(got, renamed) {
		t.Errorf("corroborated = %v, want the renamed file: its recorded path no longer exists", pathsOf(got))
	}
}

func TestCorroborated_VanishedRecordNextToPresentRecord_DoesNotCorroborate(t *testing.T) {
	defer failOnPanic(t)
	foreign := entryAt("foreign.md", false)
	ev := evidenceFor(t, evidenceHarness,
		vanishedAt(evidenceAgentKey, filepath.Join(evidenceAgentsDir, "old.md")),
		recordedAt(evidenceAgentKey, filepath.Join(evidenceAgentsDir, "agent-a.md")),
	)

	got := ev.corroborated(evidenceAgentKey, []DeployedAgentEntry{foreign})

	if len(got) != 0 {
		t.Errorf("corroborated = %v, want none: another present file is the agent's recorded deployment", pathsOf(got))
	}
}

func TestCorroborated_VanishedRecordOfAnotherHarness_DoesNotCorroborate(t *testing.T) {
	defer failOnPanic(t)
	plain := entryAt("renamed.md", false)
	ev := evidenceFor(t, evidenceHarness, evidenceRecord{
		Harness: "other-harness", Key: evidenceAgentKey, Path: filepath.Join(evidenceAgentsDir, "gone.md"), OnDisk: false,
	})

	got := ev.corroborated(evidenceAgentKey, []DeployedAgentEntry{plain})

	if len(got) != 0 {
		t.Errorf("corroborated = %v, want none: a vanished record of another harness is no rename evidence", pathsOf(got))
	}
}

func TestCorroborated_VanishedRecordOfAnotherAgent_DoesNotCorroborate(t *testing.T) {
	defer failOnPanic(t)
	plain := entryAt("renamed.md", false)
	ev := evidenceFor(t, evidenceHarness, vanishedAt("agent-b", filepath.Join(evidenceAgentsDir, "gone.md")))

	got := ev.corroborated(evidenceAgentKey, []DeployedAgentEntry{plain})

	if len(got) != 0 {
		t.Errorf("corroborated = %v, want none: the vanished record is for another agent", pathsOf(got))
	}
}

func TestCorroborated_StampedCopyBeatsRenameEvidenceForPlainFile(t *testing.T) {
	defer failOnPanic(t)
	stamped := entryAt("renamed.md", true)
	plain := entryAt("foreign.md", false)
	ev := evidenceFor(t, evidenceHarness, vanishedAt(evidenceAgentKey, filepath.Join(evidenceAgentsDir, "agent-a.md")))

	got := ev.corroborated(evidenceAgentKey, []DeployedAgentEntry{plain, stamped})

	if !samePaths(got, stamped) {
		t.Errorf("corroborated = %v, want only the stamped copy; a plain-id file next to it is foreign", pathsOf(got))
	}
}

func TestCorroborated_RecordedCopyBeatsPlainFile(t *testing.T) {
	defer failOnPanic(t)
	recorded := entryAt("agent-a.md", false)
	plain := entryAt("foreign.md", false)
	ev := evidenceFor(t, evidenceHarness, recordedAt(evidenceAgentKey, recorded.TargetPath))

	got := ev.corroborated(evidenceAgentKey, []DeployedAgentEntry{plain, recorded})

	if !samePaths(got, recorded) {
		t.Errorf("corroborated = %v, want only the recorded file", pathsOf(got))
	}
}

func TestCorroborated_TwoStampedEntries_AreBothReturnedInInputOrder(t *testing.T) {
	defer failOnPanic(t)
	first, second := entryAt("b.md", true), entryAt("a.md", true)

	got := idMatchEvidence{}.corroborated(evidenceAgentKey, []DeployedAgentEntry{first, second})

	if !samePaths(got, first, second) {
		t.Errorf("corroborated = %v, want both stamped entries in input order", pathsOf(got))
	}
}

func TestCorroborated_RenameEvidenceOnly_ReturnsEveryEntry(t *testing.T) {
	defer failOnPanic(t)
	first, second := entryAt("one.md", false), entryAt("two.md", false)
	ev := evidenceFor(t, evidenceHarness, vanishedAt(evidenceAgentKey, filepath.Join(evidenceAgentsDir, "agent-a.md")))

	got := ev.corroborated(evidenceAgentKey, []DeployedAgentEntry{first, second})

	if !samePaths(got, first, second) {
		t.Errorf("corroborated = %v, want both entries: rename evidence cannot tell them apart", pathsOf(got))
	}
}
