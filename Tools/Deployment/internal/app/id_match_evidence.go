package app

// id_match_evidence.go declares the shared rule that decides which of the files carrying a
// catalog agent's numeric id are that agent's deployed copy.

import (
	"strings"

	"mosaic-common/agentfields"
	"mosaic-common/docformat"
	"mosaic-deploy/internal/domain"
)

// idMatchEvidence is the manifest-side evidence for numeric-id matches in one run, for the
// run's own harness. The zero value means "no manifest evidence": only a deploy stamp
// corroborates.
type idMatchEvidence struct {
	// recorded maps an agent key to the normalised paths of its manifest records whose file
	// exists.
	recorded map[string][]string
	// vanished holds the agent keys that have a manifest record whose file is missing.
	vanished map[string]bool
}

// newIDMatchEvidence builds the evidence from the run's reconciled manifest, for agent records
// of harness harnessID only. A "recorded" agent record is one the reconciled manifest keeps
// (its file exists); a "vanished" agent record is one reconciliation dropped because its file
// is missing. Records of other harnesses are ignored. Never fails.
func newIDMatchEvidence(rm reconciledManifest, harnessID string) idMatchEvidence {
	ev := idMatchEvidence{recorded: map[string][]string{}, vanished: map[string]bool{}}
	for _, e := range rm.Snapshot.Manifest.Entries {
		if e.Harness == harnessID && e.Ref.Kind == domain.ArtifactAgent {
			ev.recorded[e.Ref.Key] = append(ev.recorded[e.Ref.Key], normaliseEvidencePath(e.TargetPath))
		}
	}
	for _, d := range rm.Dropped {
		e := d.Entry
		if d.Reason == domain.DropReasonMissing && e.Harness == harnessID && e.Ref.Kind == domain.ArtifactAgent {
			ev.vanished[e.Ref.Key] = true
		}
	}
	return ev
}

// corroborated returns the members of entries that count as the deployed copy of the catalog
// agent with key agentKey. entries are all index entries carrying that agent's numeric id.
// Result order is input order; nil when none qualifies. Pure.
//
// An entry has strong evidence when it carries a deploy stamp or the manifest holds a record
// of the agent at its path. When any entry has strong evidence, exactly those entries are
// returned. Otherwise every entry is returned when the agent has a vanished record and no
// record on disk (a rename), else none.
func (e idMatchEvidence) corroborated(agentKey string, entries []DeployedAgentEntry) []DeployedAgentEntry {
	var strong []DeployedAgentEntry
	for _, entry := range entries {
		if entry.Stamped || e.recordedAt(agentKey, entry.TargetPath) {
			strong = append(strong, entry)
		}
	}
	if len(strong) > 0 {
		return strong
	}
	if len(entries) > 0 && e.vanished[agentKey] && len(e.recorded[agentKey]) == 0 {
		return append([]DeployedAgentEntry(nil), entries...)
	}
	return nil
}

// recordedAt reports whether the manifest holds a record of agentKey at path.
func (e idMatchEvidence) recordedAt(agentKey, path string) bool {
	norm := normaliseEvidencePath(path)
	for _, p := range e.recorded[agentKey] {
		if p == norm {
			return true
		}
	}
	return false
}

// normaliseEvidencePath compares paths the way domain.Manifest.LookupAt does.
func normaliseEvidencePath(p string) string {
	return strings.ReplaceAll(p, "\\", "/")
}

// frontmatterStamped reports whether fm carries a MOSAIC deploy stamp: a non-empty scalar for
// any key agentfields.VersionStampKeys recognises (current or older stamp).
func frontmatterStamped(fm *docformat.Frontmatter) bool {
	_, ok := agentfields.ReadVersionStamp(func(key string) string {
		if v, found := fm.Get(key); found && v.Kind == domain.KindScalar {
			return v.Scalar
		}
		return ""
	})
	return ok
}
