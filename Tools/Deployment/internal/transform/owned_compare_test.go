package transform_test

// owned_compare_test.go specifies the comparison of two Deploy-owned content records: equal
// whole hashes are no edit, records with node lists name the innermost changed regions, and a
// record without nodes (written by an older Deploy, or a skill or hook) falls back to the
// top-level region comparison.

import (
	"reflect"
	"testing"

	"mosaic-deploy/internal/domain"
	"mosaic-deploy/internal/transform"
)

// cmpNode builds a node entry whose Name is the last path element of key without a "#k" suffix.
func cmpNode(key, name, hash string) domain.RegionNode {
	return domain.RegionNode{Key: key, Name: name, Hash: hash}
}

// cmpRecord builds a record with the given whole hash and nodes.
func cmpRecord(hash string, nodes ...domain.RegionNode) domain.OwnedContent {
	return domain.OwnedContent{Hash: hash, Nodes: nodes}
}

func TestCompareOwnedContent_EqualHash_IsNotAnEdit(t *testing.T) {
	recorded := cmpRecord("sha256:same", cmpNode("Identity", "Identity", "a"))
	current := cmpRecord("sha256:same", cmpNode("Identity", "Identity", "b"))

	got := transform.CompareOwnedContent(recorded, current, nil)

	if got.Edited || len(got.Regions) != 0 {
		t.Errorf("got %+v; want no edit when the whole hashes are equal", got)
	}
}

func TestCompareOwnedContent_NodesOnBothSides_NamesChangedNodes(t *testing.T) {
	body := cmpNode(domain.OutsideRegionsName, domain.OutsideRegionsName, "b")
	identity := cmpNode("Identity", "Identity", "i")
	aw := cmpNode("Identity/AvailableWorkflows", "AvailableWorkflows", "aw")
	alpha := cmpNode("Identity/AvailableWorkflows/Workflow:alpha", "Workflow:alpha", "w1")
	alphaEdited := cmpNode(alpha.Key, alpha.Name, "w2")
	beta := cmpNode("Identity/AvailableWorkflows/Workflow:beta", "Workflow:beta", "w3")
	gamma := cmpNode("Identity/AvailableWorkflows/Workflow:gamma", "Workflow:gamma", "w4")
	awChanged := cmpNode(aw.Key, aw.Name, "aw2")
	cases := []struct {
		name              string
		recorded, current []domain.RegionNode
		want              []string
	}{
		{"edit inside nested region names the innermost only",
			[]domain.RegionNode{body, identity, aw, alpha, beta}, []domain.RegionNode{body, identity, aw, alphaEdited, beta},
			[]string{"Workflow:alpha"}},
		{"edit of body text",
			[]domain.RegionNode{body, identity}, []domain.RegionNode{cmpNode(body.Key, body.Name, "b2"), identity},
			[]string{domain.OutsideRegionsName}},
		{"edit of top-level region text",
			[]domain.RegionNode{body, identity, aw}, []domain.RegionNode{body, cmpNode("Identity", "Identity", "i2"), aw},
			[]string{"Identity"}},
		{"child added names parent and child",
			[]domain.RegionNode{body, identity, aw, alpha}, []domain.RegionNode{body, identity, awChanged, alpha, gamma},
			[]string{"AvailableWorkflows", "Workflow:gamma"}},
		{"child removed names parent and child, recorded first",
			[]domain.RegionNode{body, identity, aw, alpha, beta}, []domain.RegionNode{body, identity, awChanged, beta},
			[]string{"AvailableWorkflows", "Workflow:alpha"}},
		{"changes in recorded order then current order",
			[]domain.RegionNode{body, identity, aw, alpha}, []domain.RegionNode{body, cmpNode("Identity", "Identity", "i2"), aw, alphaEdited, gamma},
			[]string{"Identity", "Workflow:alpha", "Workflow:gamma"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := transform.CompareOwnedContent(cmpRecord("sha256:r", tc.recorded...), cmpRecord("sha256:c", tc.current...), nil)

			if !got.Edited {
				t.Errorf("Edited = false; want an edit")
			}
			if !reflect.DeepEqual(got.Regions, tc.want) {
				t.Errorf("Regions = %v; want %v", got.Regions, tc.want)
			}
		})
	}
}

func TestCompareOwnedContent_SeveralKeysWithOneName_NameAppearsOnce(t *testing.T) {
	recorded := cmpRecord("sha256:r",
		cmpNode("Constraints/Rule", "Rule", "r1"), cmpNode("Constraints/Rule#2", "Rule", "r2"))
	current := cmpRecord("sha256:c",
		cmpNode("Constraints/Rule", "Rule", "r1x"), cmpNode("Constraints/Rule#2", "Rule", "r2x"))

	got := transform.CompareOwnedContent(recorded, current, nil)

	if want := []string{"Rule"}; !got.Edited || !reflect.DeepEqual(got.Regions, want) {
		t.Errorf("got %+v; want an edit naming %v once", got, want)
	}
}

func TestCompareOwnedContent_SameNameUnderDifferentParents_ChangesOnlyTheChangedKey(t *testing.T) {
	recorded := cmpRecord("sha256:r",
		cmpNode("A/Rule", "Rule", "1"), cmpNode("B/Rule", "Rule", "2"), cmpNode("B", "B", "3"))
	current := cmpRecord("sha256:c",
		cmpNode("A/Rule", "Rule", "1"), cmpNode("B/Rule", "Rule", "2"), cmpNode("B", "B", "3x"))

	got := transform.CompareOwnedContent(recorded, current, nil)

	if want := []string{"B"}; !got.Edited || !reflect.DeepEqual(got.Regions, want) {
		t.Errorf("got %+v; want an edit naming only %v", got, want)
	}
}

func TestCompareOwnedContent_EmptyKeptList_BehavesLikeNil(t *testing.T) {
	recorded := cmpRecord("sha256:r", cmpNode("Identity/Workflow:alpha", "Workflow:alpha", "1"))
	current := cmpRecord("sha256:c", cmpNode("Identity/Workflow:alpha", "Workflow:alpha", "2"))

	got := transform.CompareOwnedContent(recorded, current, []string{})

	if want := []string{"Workflow:alpha"}; !got.Edited || !reflect.DeepEqual(got.Regions, want) {
		t.Errorf("got %+v; want an edit naming %v", got, want)
	}
}

func TestCompareOwnedContent_RecordWithoutNodes_FallsBackToTopLevelRegions(t *testing.T) {
	regions := func(identity, constraints string) []domain.RegionHash {
		return []domain.RegionHash{{Name: "Identity", Hash: identity}, {Name: "Constraints", Hash: constraints}}
	}
	withNodes := domain.OwnedContent{Hash: "sha256:c", Regions: regions("i2", "c1"),
		Nodes: []domain.RegionNode{cmpNode("Identity", "Identity", "x"), cmpNode("Identity/Workflow:alpha", "Workflow:alpha", "y")}}
	old := domain.OwnedContent{Hash: "sha256:r", Regions: regions("i1", "c1")}
	cases := []struct {
		name              string
		recorded, current domain.OwnedContent
		want              []string
	}{
		{"old recorded, new current", old, withNodes, []string{"Identity"}},
		{"new recorded, old current", withNodes, old, []string{"Identity"}},
		{"both old", old, domain.OwnedContent{Hash: "sha256:c", Regions: regions("i2", "c1")}, []string{"Identity"}},
		{"no regions either (skill or hook)", domain.OwnedContent{Hash: "sha256:r"}, domain.OwnedContent{Hash: "sha256:c"}, nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := transform.CompareOwnedContent(tc.recorded, tc.current, nil)

			if !got.Edited {
				t.Error("Edited = false; differing whole hashes without nodes on both sides are an edit")
			}
			if len(got.Regions) != len(tc.want) || (len(tc.want) > 0 && !reflect.DeepEqual(got.Regions, tc.want)) {
				t.Errorf("Regions = %v; want %v", got.Regions, tc.want)
			}
		})
	}
}

func TestCompareOwnedContent_RecordsFromOwnedContentOf_NameTheInnermostRegion(t *testing.T) {
	recorded := mustOwnedAgent(t, nestedAgentLF)
	current := mustOwnedAgent(t, replaceOnce(t, nestedAgentLF, "Beta text.", "Beta text edited."))

	got := transform.CompareOwnedContent(recorded, current, nil)

	if want := []string{"Workflow:beta"}; !got.Edited || !reflect.DeepEqual(got.Regions, want) {
		t.Errorf("got %+v; want an edit naming only %v", got, want)
	}
}

func TestCompareOwnedContent_RecordsFromOwnedContentOf_IgnoreExcludedContent(t *testing.T) {
	recorded := mustOwnedAgent(t, nestedAgentLF)
	current := mustOwnedAgent(t, replaceOnce(t, nestedAgentLF, "Custom inner text.", "Custom inner edited."))

	got := transform.CompareOwnedContent(recorded, current, nil)

	if got.Edited {
		t.Errorf("got %+v; an edit inside a custom region is not an edit of Deploy-owned content", got)
	}
}

func TestCompareOwnedContent_OldShapeRecordedAgainstFreshAgent_NoFalseEditWhenUnchanged(t *testing.T) {
	current := mustOwnedAgent(t, nestedAgentLF)
	recorded := domain.OwnedContent{Hash: current.Hash, Regions: current.Regions}

	got := transform.CompareOwnedContent(recorded, current, nil)

	if got.Edited {
		t.Errorf("got %+v; an unedited file whose stored record has no nodes is not an edit", got)
	}
}

func TestCompareOwnedContent_OldShapeRecordedAgainstEditedAgent_NamesTopLevelRegion(t *testing.T) {
	base := mustOwnedAgent(t, nestedAgentLF)
	recorded := domain.OwnedContent{Hash: base.Hash, Regions: base.Regions}
	current := mustOwnedAgent(t, replaceOnce(t, nestedAgentLF, "Alpha text.", "Alpha text edited."))

	got := transform.CompareOwnedContent(recorded, current, nil)

	if want := []string{"Identity"}; !got.Edited || !reflect.DeepEqual(got.Regions, want) {
		t.Errorf("got %+v; want an edit naming the top-level region %v", got, want)
	}
}
