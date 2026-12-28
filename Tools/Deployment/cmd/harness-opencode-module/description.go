package main

// The handshake description: the built-in OpenCode harness without the parts the protocol
// answers by method, under the module's own identity.

import (
	"encoding/json"
	"errors"
	"fmt"

	"github.com/goccy/go-yaml"

	"mosaic-common/harness/builtindesc"
)

const (
	moduleID          = "opencode-external"
	moduleDisplayName = "OpenCode (external)"
)

func harnessDescription() (json.RawMessage, error) {
	src, ok := builtindesc.Raw("opencode")
	if !ok {
		return nil, errors.New("the built-in opencode description is missing")
	}
	var doc map[string]any
	if err := yaml.Unmarshal(src, &doc); err != nil {
		return nil, fmt.Errorf("read the opencode description: %w", err)
	}
	for _, key := range []string{"cli", "hooks", "injections"} {
		delete(doc, key)
	}
	if frontmatter, ok := doc["frontmatter"].(map[string]any); ok {
		for _, key := range []string{"add", "drop", "key_order"} {
			delete(frontmatter, key)
		}
	}
	doc["id"] = moduleID
	doc["display_name"] = moduleDisplayName
	return json.Marshal(doc)
}
