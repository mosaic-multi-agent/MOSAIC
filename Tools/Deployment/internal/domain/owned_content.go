package domain

// OwnedContent is the record of the Deploy-owned content of one deployed file.
type OwnedContent struct {
	Hash    string       // "sha256:<lowercase hex>" over the normalised Deploy-owned content
	Regions []RegionHash // agents only: top-level body regions in document order; nil for skills and hooks
	// Nodes lists, for agents only, the body and every Deploy-owned region at any depth in
	// document order (depth-first, parent before children), each with the hash of its own
	// content. nil for skills and hooks, and for records written by Deploy 1.14.0 or earlier.
	Nodes []RegionNode
}

// RegionNode is one entry of OwnedContent.Nodes.
type RegionNode struct {
	Key  string // unique within the record: the parent's Key, "/", the name; a repeated Key gets "#k"
	Name string // OutsideRegionsName for the body entry; otherwise the region's docformat Node.Name()
	Hash string // "sha256:<lowercase hex>" over the region's own Deploy-owned content
}

// RegionHash is the hash of the Deploy-owned content of one top-level body region.
type RegionHash struct {
	Name string // boundary tag name; OutsideRegionsName for body text outside any top-level region
	Hash string
}

// OutsideRegionsName names the body text that lies outside every top-level region.
const OutsideRegionsName = "(outside regions)"
