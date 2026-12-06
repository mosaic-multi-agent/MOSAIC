package app

// id_match_helpers_test.go holds the fixtures shared by the corroborated id matching tests:
// manifest evidence builders, stamped and foreign agent file writers and entry literals.

import (
	"os"
	"path/filepath"
	"testing"

	"mosaic-common/agentfields"
	"mosaic-deploy/internal/domain"
	"mosaic-deploy/internal/manifest"
)

const (
	// evidenceHarness is the harness id of the run in the evidence tests.
	evidenceHarness = "stub-harness"
	// evidenceAgentsDir is the agents directory used by the evidence tests.
	evidenceAgentsDir = ".mosaic"
	// evidenceAgentKey is the catalog agent key whose id the tests clash on.
	evidenceAgentKey = "agent-a"
	// evidenceAgentID is the numeric id of evidenceAgentKey.
	evidenceAgentID = "42"
)

// failOnPanic turns a panic of not yet implemented production code into a test failure, so
// the remaining tests of the package still run. Use it as `defer failOnPanic(t)`.
func failOnPanic(t *testing.T) {
	t.Helper()
	if r := recover(); r != nil {
		t.Fatalf("production code panicked: %v", r)
	}
}

// evidenceRecord is one manifest record for the evidence builders: where the agent was
// recorded and whether that file is still on disk.
type evidenceRecord struct {
	Harness string
	Key     string
	Path    string
	OnDisk  bool
}

// evidenceFor builds the run's evidence for harnessID from manifest records, reconciled
// against the on-disk flags exactly as the flows reconcile the loaded manifest.
func evidenceFor(t *testing.T, harnessID string, records ...evidenceRecord) idMatchEvidence {
	t.Helper()
	var entries []domain.ManifestEntry
	onDisk := map[string]bool{}
	for _, r := range records {
		entries = append(entries, domain.ManifestEntry{
			Harness:    r.Harness,
			Ref:        domain.ArtifactRef{Kind: domain.ArtifactAgent, Key: r.Key},
			TargetPath: filepath.ToSlash(r.Path),
		})
		onDisk[filepath.ToSlash(r.Path)] = r.OnDisk
	}
	snap := manifest.Snapshot{State: manifest.StatePresent, Manifest: domain.Manifest{Entries: entries}}
	rm := reconcileSnapshot(snap, func(p string) bool { return onDisk[filepath.ToSlash(p)] })
	return newIDMatchEvidence(rm, harnessID)
}

// recordedAt is a manifest record of the run's own harness whose file is on disk.
func recordedAt(key, path string) evidenceRecord {
	return evidenceRecord{Harness: evidenceHarness, Key: key, Path: path, OnDisk: true}
}

// vanishedAt is a manifest record of the run's own harness whose file is gone.
func vanishedAt(key, path string) evidenceRecord {
	return evidenceRecord{Harness: evidenceHarness, Key: key, Path: path, OnDisk: false}
}

// entryAt returns an index entry for evidenceAgentID at agents-dir/name.
func entryAt(name string, stamped bool) DeployedAgentEntry {
	return DeployedAgentEntry{
		NumericID:  evidenceAgentID,
		TargetPath: filepath.Join(evidenceAgentsDir, name),
		Stamped:    stamped,
	}
}

// pathsOf returns the target paths of entries, in order.
func pathsOf(entries []DeployedAgentEntry) []string {
	var out []string
	for _, e := range entries {
		out = append(out, e.TargetPath)
	}
	return out
}

// samePaths reports whether got holds exactly the paths of want, in order.
func samePaths(got []DeployedAgentEntry, want ...DeployedAgentEntry) bool {
	g, w := pathsOf(got), pathsOf(want)
	if len(g) != len(w) {
		return false
	}
	for i := range g {
		if g[i] != w[i] {
			return false
		}
	}
	return true
}

// stampKeys returns every key that stamps a Markdown agent file as MOSAIC-deployed: the
// current harness version stamp and the older transform version stamp, each in the prefixed
// and the plain spelling.
func stampKeys() []string { return agentfields.VersionStampKeys() }

// writeMarkdownIDFile writes a Markdown agent file with the given id. A non-empty stampKey
// adds that deploy stamp key to the frontmatter; "" writes a file with only a plain id.
func writeMarkdownIDFile(t *testing.T, dir, name, id, stampKey string) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatalf("MkdirAll(%q): %v", dir, err)
	}
	content := "---\nid: \"" + id + "\"\nversion: \"1.0.0\"\n"
	if stampKey != "" {
		content += stampKey + ": \"1.0.0\"\n"
	}
	content += "---\nDeployed content.\n"
	if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
		t.Fatalf("WriteFile(%q): %v", name, err)
	}
}

// writeCodexIDFile writes a Codex TOML agent file whose leading comment block carries the
// given id and, when stamped, the current harness version stamp. An unstamped file has only
// the id comment and the owned keys.
func writeCodexIDFile(t *testing.T, dir, name, id string, stamped bool) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatalf("MkdirAll(%q): %v", dir, err)
	}
	content := "# mosaic_id: " + id + "\n"
	if stamped {
		content += "# mosaic_harness_version: 2.0\n"
	}
	content += "\nsandbox_mode = \"read-only\"\ndeveloper_instructions = \"Deployed agent.\\n\"\n"
	if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
		t.Fatalf("WriteFile(%q): %v", name, err)
	}
}

// writePlainTomlIDFile writes a Codex TOML file with a plain TOML `id` key and no comment
// block: in Codex a plain TOML id is not an agent id.
func writePlainTomlIDFile(t *testing.T, dir, name, id string) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatalf("MkdirAll(%q): %v", dir, err)
	}
	content := "id = \"" + id + "\"\nsandbox_mode = \"read-only\"\ndeveloper_instructions = \"Other.\\n\"\n"
	if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
		t.Fatalf("WriteFile(%q): %v", name, err)
	}
}

// deployStampLine is the frontmatter line that marks a Markdown fixture as written by a MOSAIC
// deploy (the current harness version stamp). Fixtures that stand for MOSAIC-deployed agent
// files carry it; a fixture without it is a foreign file.
func deployStampLine() string { return stampKeys()[0] + ": \"1.0.0\"\n" }
