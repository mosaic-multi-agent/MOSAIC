package manifest_test

// owned_content_nodes_wire_test.go specifies the wire form of the per-region nodes of the
// Deploy-owned content record: nodes are saved under owned_content.nodes and load back equal
// and in order, and a record in the older shape (top-level regions only) still loads, with no
// nodes.

import (
	"reflect"
	"strings"
	"testing"

	"mosaic-deploy/internal/domain"
	"mosaic-deploy/internal/manifest"
)

func nodesOwned() *domain.OwnedContent {
	return &domain.OwnedContent{
		Hash:    "sha256:owned",
		Regions: []domain.RegionHash{{Name: "Identity", Hash: "sha256:r1"}},
		Nodes: []domain.RegionNode{
			{Key: domain.OutsideRegionsName, Name: domain.OutsideRegionsName, Hash: "sha256:n0"},
			{Key: "Identity", Name: "Identity", Hash: "sha256:n1"},
			{Key: "Identity/AvailableWorkflows/Workflow:demo-flow", Name: "Workflow:demo-flow", Hash: "sha256:n2"},
			{Key: "Identity/Rule#2", Name: "Rule", Hash: "sha256:n3"},
		},
	}
}

func TestSave_OwnedContentNodes_WrittenUnderNodesKey(t *testing.T) {
	_, raw := saveAndRead(t, ownedWireManifest(nodesOwned()))

	for _, want := range []string{"nodes:", "key:", "Identity/AvailableWorkflows/Workflow:demo-flow", "Workflow:demo-flow", "sha256:n2", "Identity/Rule#2"} {
		if !strings.Contains(raw, want) {
			t.Errorf("manifest file lacks %q:\n%s", want, raw)
		}
	}
}

func TestLoad_OwnedContentNodes_RoundTripKeyNameHashInOrder(t *testing.T) {
	owned := nodesOwned()
	ws, _ := saveAndRead(t, ownedWireManifest(owned))

	snap, err := manifest.NewStore().Load(ws)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}

	got := snap.Manifest.Entries[0].Owned
	if got == nil || !reflect.DeepEqual(got.Nodes, owned.Nodes) {
		t.Errorf("loaded Nodes = %+v; want %+v", got, owned.Nodes)
	}
	if got != nil && !reflect.DeepEqual(got.Regions, owned.Regions) {
		t.Errorf("loaded Regions = %+v; want %+v", got.Regions, owned.Regions)
	}
}

func TestSaveLoad_OwnedContentWithoutNodes_HasNoNodesKeyAndLoadsWithNilNodes(t *testing.T) {
	owned := &domain.OwnedContent{Hash: "sha256:owned", Regions: []domain.RegionHash{{Name: "Identity", Hash: "sha256:r1"}}}
	ws, raw := saveAndRead(t, ownedWireManifest(owned))

	if strings.Contains(raw, "nodes:") {
		t.Errorf("a record without nodes must not write the nodes key:\n%s", raw)
	}
	snap, err := manifest.NewStore().Load(ws)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	got := snap.Manifest.Entries[0].Owned
	if got == nil || got.Nodes != nil || got.Hash != owned.Hash || !reflect.DeepEqual(got.Regions, owned.Regions) {
		t.Errorf("loaded Owned = %+v; want the top-level record %+v with nil Nodes", got, owned)
	}
}
