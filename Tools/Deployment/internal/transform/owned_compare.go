package transform

import (
	"strings"

	"mosaic-deploy/internal/domain"
)

// availableWorkflowsRegionName is the managed region that lists the workflows of an agent.
const availableWorkflowsRegionName = "AvailableWorkflows"

// OwnedContentEdit is the outcome of CompareOwnedContent.
type OwnedContentEdit struct {
	Edited  bool     // the Deploy-owned content differs, after leaving out kept workflows
	Regions []string // names of the changed regions (innermost when Nodes are compared); may be empty when Edited
}

// CompareOwnedContent compares the record Deploy stored when it last wrote a file (recorded)
// with the record of the file on disk (current). keptWorkflowIDs are the workflow ids the run
// keeps as deployed; their workflow regions, and every region nested in them, are left out of
// the comparison. nil or empty: nothing is left out.
func CompareOwnedContent(recorded, current domain.OwnedContent, keptWorkflowIDs []string) OwnedContentEdit {
	if recorded.Hash == current.Hash {
		return OwnedContentEdit{}
	}
	if len(recorded.Nodes) == 0 || len(current.Nodes) == 0 {
		return OwnedContentEdit{Edited: true, Regions: DiffRegions(recorded, current)}
	}
	recordedNodes := withoutKeptWorkflows(recorded.Nodes, keptWorkflowIDs)
	currentNodes := withoutKeptWorkflows(current.Nodes, keptWorkflowIDs)
	recordedHash := nodeHashIndex(recordedNodes)
	currentHash := nodeHashIndex(currentNodes)

	var names []string
	seen := make(map[string]bool)
	changed := false
	note := func(n domain.RegionNode) {
		changed = true
		if !seen[n.Name] {
			seen[n.Name] = true
			names = append(names, n.Name)
		}
	}
	for _, n := range recordedNodes {
		if h, ok := currentHash[n.Key]; !ok || h != n.Hash {
			note(n)
		}
	}
	for _, n := range currentNodes {
		if h, ok := recordedHash[n.Key]; !ok || h != n.Hash {
			note(n)
		}
	}
	return OwnedContentEdit{Edited: changed, Regions: names}
}

func nodeHashIndex(nodes []domain.RegionNode) map[string]string {
	idx := make(map[string]string, len(nodes))
	for _, n := range nodes {
		idx[n.Key] = n.Hash
	}
	return idx
}

// withoutKeptWorkflows drops the workflow nodes of the kept ids that are direct children of the
// first AvailableWorkflows entry, and every node nested in them.
func withoutKeptWorkflows(nodes []domain.RegionNode, keptWorkflowIDs []string) []domain.RegionNode {
	if len(keptWorkflowIDs) == 0 {
		return nodes
	}
	parentKey := ""
	for _, n := range nodes {
		if n.Name == availableWorkflowsRegionName {
			parentKey = n.Key
			break
		}
	}
	if parentKey == "" {
		return nodes
	}
	kept := make(map[string]bool, len(keptWorkflowIDs))
	for _, id := range keptWorkflowIDs {
		kept["Workflow:"+id] = true
	}
	var droppedKeys []string
	var out []domain.RegionNode
	for _, n := range nodes {
		if isKeptWorkflowNode(n, parentKey, kept) || nestedInAny(n.Key, droppedKeys) {
			droppedKeys = append(droppedKeys, n.Key)
			continue
		}
		out = append(out, n)
	}
	return out
}

// isKeptWorkflowNode reports whether n is a direct child of the region keyed parentKey whose
// name is one of the kept workflow names.
func isKeptWorkflowNode(n domain.RegionNode, parentKey string, kept map[string]bool) bool {
	rest, ok := strings.CutPrefix(n.Key, parentKey+"/")
	return ok && kept[n.Name] && !strings.Contains(rest, "/")
}

func nestedInAny(key string, ancestors []string) bool {
	for _, a := range ancestors {
		if strings.HasPrefix(key, a+"/") {
			return true
		}
	}
	return false
}
