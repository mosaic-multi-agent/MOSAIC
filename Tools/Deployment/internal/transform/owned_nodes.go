package transform

// owned_nodes.go computes the per-region node list of an agent's Deploy-owned content record:
// one entry for the body and one for every Deploy-owned region at any depth, each hashing only
// the region's own content, so an edit changes the entry of the innermost region it lies in.

import (
	"bytes"
	"fmt"
	"strconv"

	"mosaic-common/docformat"
	"mosaic-deploy/internal/domain"
)

// childMarkerPrefix starts the line that stands for a non-custom child region inside its
// parent's own content. It begins with a NUL byte so it cannot equal a line of text.
const childMarkerPrefix = "\x00region "

// ownedNodeList builds the node list in document order, parent before children.
type ownedNodeList struct {
	nodes []domain.RegionNode
	seen  map[string]int
}

// agentOwnedNodes returns the node list for the body pieces of an agent. Every region in
// pieces must be closed.
func agentOwnedNodes(pieces []piece) ([]domain.RegionNode, error) {
	list := &ownedNodeList{seen: make(map[string]int)}
	body, err := ownedOwnBytes(pieces, nil, nil)
	if err != nil {
		return nil, err
	}
	list.add(domain.OutsideRegionsName, domain.OutsideRegionsName, body)
	if err := list.addRegions(pieces, ""); err != nil {
		return nil, err
	}
	return list.nodes, nil
}

// add appends an entry, giving a repeated key the suffix "#k" for its k-th occurrence. It
// returns the key used.
func (l *ownedNodeList) add(key, name string, own []byte) string {
	l.seen[key]++
	if k := l.seen[key]; k >= 2 {
		key += "#" + strconv.Itoa(k)
	}
	l.nodes = append(l.nodes, domain.RegionNode{Key: key, Name: name, Hash: ownedHash(own)})
	return key
}

// addRegions appends the entries of the non-custom regions among pieces, depth-first.
func (l *ownedNodeList) addRegions(pieces []piece, parentKey string) error {
	for _, p := range pieces {
		if p.node == nil || p.node.Kind() == docformat.NodeCustom {
			continue
		}
		name := p.node.Name()
		key := name
		if parentKey != "" {
			key = parentKey + "/" + name
		}
		whole := p.node.Bytes()
		content := p.node.Content()
		open := whole[:bytes.IndexByte(whole, '\n')+1]
		closeTag := whole[len(open)+len(content):]

		if contentExcluded(p.node) {
			l.add(key, name, tagsOnly(open, closeTag))
			continue
		}
		children, err := splitPieces(content, p.node.Children())
		if err != nil {
			return err
		}
		own, err := ownedOwnBytes(children, open, closeTag)
		if err != nil {
			return err
		}
		usedKey := l.add(key, name, own)
		if err := l.addRegions(children, usedKey); err != nil {
			return err
		}
	}
	return nil
}

// tagsOnly is the own content of a region whose content is not Deploy-owned.
func tagsOnly(open, closeTag []byte) []byte {
	var out bytes.Buffer
	appendLine(&out, open)
	appendLine(&out, closeTag)
	return out.Bytes()
}

// ownedOwnBytes encodes the own content of a body or region: its tag lines (when given), its
// direct text, and a marker for each direct non-custom child region in place. Custom regions
// contribute nothing, as in the whole-file hash.
func ownedOwnBytes(pieces []piece, open, closeTag []byte) ([]byte, error) {
	var out bytes.Buffer
	appendLine(&out, open)
	for _, p := range pieces {
		switch {
		case p.node == nil:
			appendLine(&out, p.text)
		case p.node.Kind() != docformat.NodeCustom:
			if !p.node.Closed() {
				return nil, fmt.Errorf("region %q has no closing tag", p.node.Name())
			}
			appendLine(&out, []byte(childMarkerPrefix+p.node.Name()))
		}
	}
	appendLine(&out, closeTag)
	return out.Bytes(), nil
}
