package main

// dryrun_parity_fixtures_test.go builds the fixture workspace for the dry-run warning parity
// tests: a deployed workspace whose catalog has since dropped one deployed workflow (kept as
// deployed by update), whose orchestrator sources lack the orchestrator region the harness
// injections supply (undelivered orchestrator content), and whose subagent carries the
// orchestrator-only region (role-forbidden region). The orchestrators are newer in the catalog
// than in the workspace, and the deployed subagent file has no manifest record, so the next run
// cannot confirm it as its own and must decide the conflict. Nothing here reads the shipped
// catalog. Nothing in this file is a test itself.

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/goccy/go-yaml"
)

const (
	parityWorkflow     = "parity-wf"
	parityGoneWorkflow = "parity-gone-wf"
	parityForbidden    = "parity-forbidden"
	parityPlain        = "parity-plain"
)

// parityAgentSource returns a subagent source; withOrchestratorRegion adds the orchestrator-only region.
func parityAgentSource(key string, withOrchestratorRegion bool) string {
	doc := "---\nid: \"" + key + "-001\"\nversion: \"1.0.0\"\nname: " + key + "\n" +
		"description: Fixture agent.\nrole: subagent\nrequired_skills: []\n---\n\n" +
		"<Identity type=\"core\">\nStatic identity of " + key + ".\n</Identity>\n\n" + migProtocolRegion +
		"\n<Constraints type=\"core\">\nStatic constraints.\n" +
		"<HarnessConstraints type=\"managed\">\n</HarnessConstraints>\n"
	if withOrchestratorRegion {
		doc += "<OrchestratorHarnessConstraints type=\"managed\">\n</OrchestratorHarnessConstraints>\n"
	}
	return doc + "</Constraints>\n"
}

// parityOrchestratorSource returns an orchestrator source with the workflows region and the shared
// harness region but without the orchestrator harness region.
func parityOrchestratorSource(name, version string) string {
	return "---\nversion: \"" + version + "\"\nname: " + name + "\ndescription: Orchestrator.\nrole: orchestrator\n---\n\n" +
		"<Identity type=\"core\">\nStatic identity of " + name + ".\n</Identity>\n\n" + migProtocolRegion +
		"\n<AvailableWorkflows type=\"managed\">\n</AvailableWorkflows>\n" +
		"\n<Constraints type=\"core\">\nStatic constraints.\n" +
		"<HarnessConstraints type=\"managed\">\n</HarnessConstraints>\n</Constraints>\n"
}

// parityWorkflowSource returns a workflow referencing the given agents, with its workflow section.
func parityWorkflowSource(id string, agents ...string) string {
	doc := "---\nid: " + id + "\nversion: \"1.0.0\"\nname: " + id + "\ndescription: A workflow.\n" +
		"hint: Hint.\nreferenced_agents:\n"
	for _, key := range agents {
		doc += "  - " + key + "\n"
	}
	return doc + "---\n\n<Workflow type=\"core\" name=\"" + id + "\" version=\"1.0.0\">\n## " + id + "\nContent.\n</Workflow>\n"
}

// parityWriteCatalog replaces the default catalog sources of the mosaic root. withGone keeps the
// workflow that is later dropped; version is the version of the orchestrators.
func parityWriteCatalog(t *testing.T, mosaicRoot, version string, withGone bool) {
	t.Helper()
	def := filepath.Join(mosaicRoot, "Catalog")
	for _, rel := range []string{"Subagents", "Workflows", "Orchestrator"} {
		if err := os.RemoveAll(filepath.Join(def, rel)); err != nil {
			t.Fatalf("clear %s: %v", rel, err)
		}
	}
	writeStackFile(t, def, filepath.Join("Subagents", "Test", parityForbidden+".md"), []byte(parityAgentSource(parityForbidden, true)))
	writeStackFile(t, def, filepath.Join("Subagents", "Test", parityPlain+".md"), []byte(parityAgentSource(parityPlain, false)))
	writeStackFile(t, def, filepath.Join("Workflows", "Test", parityWorkflow+".md"),
		[]byte(parityWorkflowSource(parityWorkflow, parityForbidden, parityPlain)))
	if withGone {
		writeStackFile(t, def, filepath.Join("Workflows", "Test", parityGoneWorkflow+".md"),
			[]byte(parityWorkflowSource(parityGoneWorkflow, parityPlain)))
	}
	migWriteInjections(t, def, migSharedNewVersion, migOrchNewVersion, "OrchestratorHarnessConstraints", []string{migOldRule})
	for _, name := range migOrchestrators {
		writeStackFile(t, def, filepath.Join("Orchestrator", name+".md"), []byte(parityOrchestratorSource(name, version)))
	}
}

// newParityWorkspace returns a freshly prepared workspace of the mosaic root: both workflows
// deployed from orchestrator version 1.0.0, then the catalog moved to orchestrator version 2.0.0
// without the gone workflow, and the manifest record of the subagent dropped.
func newParityWorkspace(t *testing.T, mosaicRoot string) string {
	t.Helper()
	parityWriteCatalog(t, mosaicRoot, "1.0.0", true)
	ws := t.TempDir()
	deployWithStack(t, mosaicRoot, ws, parityWorkflow+","+parityGoneWorkflow)
	parityWriteCatalog(t, mosaicRoot, "2.0.0", false)
	parityDropManifestEntry(t, ws, parityForbidden)
	return ws
}

// parityDropManifestEntry removes the manifest entry of the agent key, so its deployed file is
// one the tool cannot confirm as its own.
func parityDropManifestEntry(t *testing.T, ws, key string) {
	t.Helper()
	var doc yaml.MapSlice
	if err := yaml.UnmarshalWithOptions(readManifestBytes(t, ws), &doc, yaml.UseOrderedMap()); err != nil {
		t.Fatalf("parse manifest: %v", err)
	}
	dropped := 0
	for i, top := range doc {
		if top.Key != "entries" {
			continue
		}
		entries, _ := top.Value.([]interface{})
		kept := make([]interface{}, 0, len(entries))
		for _, e := range entries {
			if fields, ok := e.(yaml.MapSlice); ok && parityEntryKey(fields) == key {
				dropped++
				continue
			}
			kept = append(kept, e)
		}
		doc[i].Value = kept
	}
	if dropped != 1 {
		t.Fatalf("dropped %d manifest entries for %s, want 1", dropped, key)
	}
	out, err := yaml.Marshal(doc)
	if err != nil {
		t.Fatalf("encode manifest: %v", err)
	}
	if err := os.WriteFile(manifestPath(ws), out, 0o644); err != nil {
		t.Fatalf("write manifest: %v", err)
	}
}

// parityEntryKey returns the ref key of a manifest entry.
func parityEntryKey(fields yaml.MapSlice) string {
	for _, f := range fields {
		if f.Key != "ref" {
			continue
		}
		ref, _ := f.Value.(yaml.MapSlice)
		for _, r := range ref {
			if r.Key == "key" {
				s, _ := r.Value.(string)
				return s
			}
		}
	}
	return ""
}

// parityWarningSet returns the distinct "warning: " lines of a run's stdout and stderr, sorted,
// with the workspace path replaced so runs in different workspaces compare equal.
func parityWarningSet(run binaryRun, ws string) []string {
	seen := map[string]bool{}
	for _, l := range strings.Split(strings.ReplaceAll(run.Stdout+"\n"+run.Stderr, "\r\n", "\n"), "\n") {
		if strings.HasPrefix(l, "warning: ") {
			seen[strings.ReplaceAll(l, ws, "<workspace>")] = true
		}
	}
	out := make([]string, 0, len(seen))
	for l := range seen {
		out = append(out, l)
	}
	sort.Strings(out)
	return out
}

// countWarningsContaining returns how many lines of set contain every part.
func countWarningsContaining(set []string, parts ...string) int {
	n := 0
	for _, l := range set {
		all := true
		for _, p := range parts {
			all = all && strings.Contains(l, p)
		}
		if all {
			n++
		}
	}
	return n
}
