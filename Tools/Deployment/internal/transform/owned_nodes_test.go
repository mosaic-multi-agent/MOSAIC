package transform_test

// owned_nodes_test.go specifies the per-region node list of an agent's Deploy-owned content
// record: which regions get an entry, how entries are keyed and named, and that an edit changes
// the entry of the innermost region it lies in, while content that is not Deploy-owned changes
// no entry.

import (
	"reflect"
	"strings"
	"testing"

	"mosaic-deploy/internal/domain"
	"mosaic-deploy/internal/transform"
)

func TestOwnedContentOf_Agent_NodesListBodyThenRegionsDepthFirst(t *testing.T) {
	got := mustOwnedAgent(t, nestedAgentLF)

	var keys []string
	for _, n := range got.Nodes {
		keys = append(keys, n.Key)
		if !strings.HasPrefix(n.Hash, "sha256:") {
			t.Errorf("node %q hash = %q; want sha256: form", n.Key, n.Hash)
		}
	}
	if !reflect.DeepEqual(keys, nestedKeys) {
		t.Errorf("node keys = %v; want %v", keys, nestedKeys)
	}
}

func TestOwnedContentOf_Agent_NodeNamesAreTheRegionTagNames(t *testing.T) {
	got := mustOwnedAgent(t, nestedAgentLF)

	names := map[string]string{}
	for _, n := range got.Nodes {
		names[n.Key] = n.Name
	}
	want := map[string]string{
		domain.OutsideRegionsName: domain.OutsideRegionsName,
		"Identity":                "Identity",
		"Identity/AvailableWorkflows/Workflow:alpha": "Workflow:alpha",
		"Identity/AuthorityHierarchy":                "AuthorityHierarchy",
		"Constraints/Rule":                           "Rule",
		"Constraints/Rule#2":                         "Rule",
	}
	for key, name := range want {
		if names[key] != name {
			t.Errorf("node %q name = %q; want %q", key, names[key], name)
		}
	}
}

func TestOwnedContentOf_Agent_RegionsAndOutsideNodeKeepTheTopLevelBasis(t *testing.T) {
	got := mustOwnedAgent(t, nestedAgentLF)

	var names []string
	for _, r := range got.Regions {
		names = append(names, r.Name)
	}
	want := []string{domain.OutsideRegionsName, "Identity", "Constraints"}
	if !reflect.DeepEqual(names, want) {
		t.Errorf("region names = %v; want the top-level regions %v", names, want)
	}
	if len(got.Nodes) == 0 {
		t.Fatal("record carries no Nodes")
	}
}

func TestOwnedContentOf_Agent_EditChangesOnlyTheInnermostRegionNode(t *testing.T) {
	cases := []struct {
		name, old, repl string
		want            []string
	}{
		{"workflow text", "Alpha text.", "Alpha text edited.", []string{"Identity/AvailableWorkflows/Workflow:alpha"}},
		{"other workflow text", "Beta text.", "Beta text edited.", []string{"Identity/AvailableWorkflows/Workflow:beta"}},
		{"nested managed region", "Authority text.", "Authority text edited.", []string{"Identity/AuthorityHierarchy"}},
		{"parent direct text", "Identity prose.", "Identity prose edited.", []string{"Identity"}},
		{"outside text", "Outside prose that Deploy owns.", "Outside prose edited.", []string{domain.OutsideRegionsName}},
		{"second same-named sibling", "Second rule.", "Second rule edited.", []string{"Constraints/Rule#2"}},
		{"first same-named sibling", "First rule.", "First rule edited.", []string{"Constraints/Rule"}},
		{"top-level text", "Constraint prose.", "Constraint prose edited.", []string{"Constraints"}},
	}
	base := mustOwnedAgent(t, nestedAgentLF)
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := mustOwnedAgent(t, replaceOnce(t, nestedAgentLF, tc.old, tc.repl))

			requireChangedKeys(t, base, got, tc.want...)
			if got.Hash == base.Hash {
				t.Error("whole Deploy-owned Hash is unchanged by an edit of Deploy-owned content")
			}
		})
	}
}

func TestOwnedContentOf_Agent_NodesIgnoreContentThatIsNotDeployOwned(t *testing.T) {
	cases := []struct{ name, old, repl string }{
		{"custom region content", "<CustomInner type=\"managed\">\nCustom inner text.", "<CustomInner type=\"managed\">\nCustom inner edited."},
		{"custom region replaced", "Custom inner text.", "Rewritten custom body.\nMore custom lines."},
		{"project region nested content", "Project inner text.", "Project inner edited."},
		{"project region new text", "<IdentityExtension type=\"project\">\n", "<IdentityExtension type=\"project\">\nTeam rules.\n"},
		{"infrastructure declaration content", "Scout declaration.", "Scout declaration edited."},
		{"infrastructure declaration added", "</InfrastructureAgent>\n", "</InfrastructureAgent>\n<InfrastructureAgent type=\"core\" name=\"extra\" version=\"1.0\">\nExtra.\n</InfrastructureAgent>\n"},
	}
	base := mustOwnedAgent(t, nestedAgentLF)
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := mustOwnedAgent(t, replaceOnce(t, nestedAgentLF, tc.old, tc.repl))

			requireChangedKeys(t, base, got)
			if got.Hash != base.Hash {
				t.Error("whole Deploy-owned Hash changed for content that is not Deploy-owned")
			}
		})
	}
}

func TestOwnedContentOf_Agent_NestedRegionsOfExcludedContentHaveNoNode(t *testing.T) {
	got := mustOwnedAgent(t, nestedAgentLF)

	keys := map[string]bool{}
	for _, n := range got.Nodes {
		keys[n.Key] = true
	}
	for _, absent := range []string{
		"Identity/TeamNotes", "Identity/TeamNotes/CustomInner",
		"Identity/IdentityExtension/ProjectInner",
		"Identity/InfrastructureAgents/InfrastructureAgent:scout",
	} {
		if keys[absent] {
			t.Errorf("node %q exists; regions nested in custom, project and infrastructure content are not listed", absent)
		}
	}
	if !keys["Identity/IdentityExtension"] || !keys["Identity/InfrastructureAgents"] {
		t.Error("project and infrastructure regions themselves have an entry (tags only)")
	}
}

func TestOwnedContentOf_Agent_AddingOrRemovingCustomRegionChangesNoNode(t *testing.T) {
	base := mustOwnedAgent(t, nestedAgentLF)
	customBlock := "<TeamNotes type=\"custom\">\n<CustomInner type=\"managed\">\nCustom inner text.\n</CustomInner>\n</TeamNotes>\n"
	without := replaceOnce(t, nestedAgentLF, customBlock, "")
	withExtra := replaceOnce(t, nestedAgentLF, "</Constraints>", "\n<MoreNotes type=\"custom\">\nNotes.\n</MoreNotes>\n\n</Constraints>")

	requireChangedKeys(t, base, mustOwnedAgent(t, without))
	requireChangedKeys(t, base, mustOwnedAgent(t, withExtra))
}

func TestOwnedContentOf_Agent_ChildRegionChangesAreNamedOnTheParentAndTheChild(t *testing.T) {
	cases := []struct {
		name, old, repl string
		want            []string
	}{
		{"workflow removed", "<Workflow type=\"managed\" name=\"alpha\" version=\"1.0\">\nAlpha text.\n</Workflow>\n", "",
			[]string{"Identity/AvailableWorkflows", "Identity/AvailableWorkflows/Workflow:alpha"}},
		{"workflow renamed", "name=\"alpha\"", "name=\"gamma\"",
			[]string{"Identity/AvailableWorkflows", "Identity/AvailableWorkflows/Workflow:alpha", "Identity/AvailableWorkflows/Workflow:gamma"}},
		{"third same-named sibling added", "</Rule>\n</Constraints>", "</Rule>\n<Rule type=\"managed\">\nThird rule.\n</Rule>\n</Constraints>",
			[]string{"Constraints", "Constraints/Rule#3"}},
	}
	base := mustOwnedAgent(t, nestedAgentLF)
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			text := replaceOnce(t, nestedAgentLF, tc.old, tc.repl)

			requireChangedKeys(t, base, mustOwnedAgent(t, text), tc.want...)
		})
	}
}

func TestOwnedContentOf_Agent_MovingChildRegionPastDirectTextChangesOnlyTheParentNode(t *testing.T) {
	moved := replaceOnce(t, nestedAgentLF, "Identity prose.\n", "")
	moved = replaceOnce(t, moved, "</AuthorityHierarchy>\n", "</AuthorityHierarchy>\nIdentity prose.\n")

	requireChangedKeys(t, mustOwnedAgent(t, nestedAgentLF), mustOwnedAgent(t, moved), "Identity")
}

func TestOwnedContentOf_Agent_ReorderingSiblingRegionsChangesOnlyTheParentNode(t *testing.T) {
	alpha := "<Workflow type=\"managed\" name=\"alpha\" version=\"1.0\">\nAlpha text.\n</Workflow>\n"
	beta := "<Workflow type=\"managed\" name=\"beta\" version=\"1.0\">\nBeta text.\n</Workflow>\n"
	swapped := replaceOnce(t, nestedAgentLF, alpha+beta, beta+alpha)

	requireChangedKeys(t, mustOwnedAgent(t, nestedAgentLF), mustOwnedAgent(t, swapped), "Identity/AvailableWorkflows")
}

func TestOwnedContentOf_Agent_WhitespaceDifferencesChangeNoNode(t *testing.T) {
	base := mustOwnedAgent(t, nestedAgentLF)
	spaced := replaceOnce(t, nestedAgentLF, "Alpha text.\n", "\n  Alpha text.   \n\n")

	got := mustOwnedAgent(t, spaced)

	requireChangedKeys(t, base, got)
	if got.Hash != base.Hash {
		t.Error("whole Hash changed for whitespace the record ignores")
	}
}

func TestOwnedContentOf_Agent_BOMAndLineEndingsDoNotChangeNodes(t *testing.T) {
	base := mustOwnedAgent(t, nestedAgentLF)
	crlf := strings.ReplaceAll(nestedAgentLF, "\n", "\r\n")

	const bom = "\xEF\xBB\xBF"
	for name, text := range map[string]string{"CRLF": crlf, "BOM": bom + nestedAgentLF, "BOM and CRLF": bom + crlf} {
		t.Run(name, func(t *testing.T) {
			got := mustOwnedAgent(t, text)

			if len(got.Nodes) == 0 || !reflect.DeepEqual(got.Nodes, base.Nodes) {
				t.Errorf("nodes differ from the LF form:\ngot:  %+v\nwant: %+v", got.Nodes, base.Nodes)
			}
		})
	}
}

func TestOwnedContentOf_Agent_AnyHashDifferenceShowsInSomeNode(t *testing.T) {
	base := mustOwnedAgent(t, nestedAgentLF)
	edits := []struct{ old, repl string }{
		{"Alpha text.", "Alpha edited."},
		{"Authority text.", "Authority edited."},
		{"Identity prose.", "Identity edited."},
		{"Outside prose that Deploy owns.", "Outside edited."},
		{"Second rule.", "Second rule edited."},
		{"<Rule type=\"managed\">\nFirst rule.\n</Rule>\n", ""},
		{"<AuthorityHierarchy type=\"managed\">", "<AuthorityHierarchy type=\"managed\" version=\"2\">"},
	}
	for _, e := range edits {
		t.Run(e.old, func(t *testing.T) {
			got := mustOwnedAgent(t, replaceOnce(t, nestedAgentLF, e.old, e.repl))

			if got.Hash == base.Hash {
				t.Fatal("edit left the whole Hash unchanged")
			}
			if len(got.Nodes) == 0 || len(changedNodeKeys(base, got)) == 0 {
				t.Error("whole Hash changed but no node differs; the edit would be missed")
			}
		})
	}
}

func TestOwnedContentOf_Agent_SameInputSameNodes(t *testing.T) {
	a := mustOwnedAgent(t, nestedAgentLF)
	b := mustOwnedAgent(t, nestedAgentLF)

	if len(a.Nodes) == 0 || !reflect.DeepEqual(a.Nodes, b.Nodes) {
		t.Errorf("nodes differ between two computations of the same input: %+v vs %+v", a.Nodes, b.Nodes)
	}
}

func TestOwnedContentOf_SkillAndHook_HaveNoNodes(t *testing.T) {
	for _, kind := range []domain.ArtifactKind{domain.ArtifactSkill, domain.ArtifactHook} {
		got, err := transform.OwnedContentOf(kind, []byte(nestedAgentLF))
		if err != nil {
			t.Fatalf("OwnedContentOf(%s): %v", kind, err)
		}
		if got.Nodes != nil {
			t.Errorf("%s: Nodes = %+v; want nil", kind, got.Nodes)
		}
	}
}
