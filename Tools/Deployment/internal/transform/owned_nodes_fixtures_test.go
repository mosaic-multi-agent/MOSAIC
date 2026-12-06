package transform_test

// owned_nodes_fixtures_test.go holds the tool-local deployed agent text with nested regions and
// the helpers shared by the nested-region owned-content tests.

import (
	"testing"

	"mosaic-deploy/internal/domain"
)

// nestedAgentLF is a deployed orchestrator-like agent: text outside regions, a core region
// holding managed regions (workflows, infrastructure declarations, authority text), a project
// region and a custom region that each hold a nested region, and a second core region with two
// sibling regions of the same name.
const nestedAgentLF = `---
id: 98
version: 1.0.0
name: nested-agent
description: Agent used for nested Deploy-owned content tests
tools: [file_read]
---

Outside prose that Deploy owns.

<Identity type="core">
Identity prose.
<AvailableWorkflows type="managed">
<Workflow type="managed" name="alpha" version="1.0">
Alpha text.
</Workflow>
<Workflow type="managed" name="beta" version="1.0">
Beta text.
</Workflow>
</AvailableWorkflows>
<InfrastructureAgents type="managed">
<InfrastructureAgent type="core" name="scout" version="1.0">
Scout declaration.
</InfrastructureAgent>
</InfrastructureAgents>
<AuthorityHierarchy type="managed">
Authority text.
</AuthorityHierarchy>
<IdentityExtension type="project">
<ProjectInner type="managed">
Project inner text.
</ProjectInner>
</IdentityExtension>
<TeamNotes type="custom">
<CustomInner type="managed">
Custom inner text.
</CustomInner>
</TeamNotes>
</Identity>

<Constraints type="core">
Constraint prose.
<Rule type="managed">
First rule.
</Rule>
<Rule type="managed">
Second rule.
</Rule>
</Constraints>
`

// nestedKeys are the Keys of nestedAgentLF's Nodes, in document order.
var nestedKeys = []string{
	domain.OutsideRegionsName,
	"Identity",
	"Identity/AvailableWorkflows",
	"Identity/AvailableWorkflows/Workflow:alpha",
	"Identity/AvailableWorkflows/Workflow:beta",
	"Identity/InfrastructureAgents",
	"Identity/AuthorityHierarchy",
	"Identity/IdentityExtension",
	"Constraints",
	"Constraints/Rule",
	"Constraints/Rule#2",
}

// changedNodeKeys returns the Keys that occur in only one record or occur in both with a
// different Hash, as a set.
func changedNodeKeys(a, b domain.OwnedContent) map[string]bool {
	index := func(r domain.OwnedContent) map[string]string {
		m := map[string]string{}
		for _, n := range r.Nodes {
			m[n.Key] = n.Hash
		}
		return m
	}
	am, bm := index(a), index(b)
	out := map[string]bool{}
	for k, h := range am {
		if bh, ok := bm[k]; !ok || bh != h {
			out[k] = true
		}
	}
	for k := range bm {
		if _, ok := am[k]; !ok {
			out[k] = true
		}
	}
	return out
}

// requireChangedKeys fails unless the changed Keys of the two records are exactly want. It
// first requires both records to carry Nodes, so a record without Nodes cannot pass a
// "nothing changed" expectation by being empty.
func requireChangedKeys(t *testing.T, base, got domain.OwnedContent, want ...string) {
	t.Helper()
	if len(base.Nodes) == 0 || len(got.Nodes) == 0 {
		t.Fatalf("records carry no Nodes (base %d, edited %d)", len(base.Nodes), len(got.Nodes))
	}
	changed := changedNodeKeys(base, got)
	wantSet := map[string]bool{}
	for _, k := range want {
		wantSet[k] = true
	}
	for k := range changed {
		if !wantSet[k] {
			t.Errorf("node %q changed; want only %v", k, want)
		}
	}
	for k := range wantSet {
		if !changed[k] {
			t.Errorf("node %q did not change; want changes in %v", k, want)
		}
	}
}
