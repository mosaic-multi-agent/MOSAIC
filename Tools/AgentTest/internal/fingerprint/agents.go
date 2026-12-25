package fingerprint

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"

	"mosaic-agent-test/internal/domain"
	"mosaic-agent-test/internal/preflight"
)

// Agents returns the fingerprint of every subject agent the tests use, by key.
//
// Each agent is rendered without any workflow and without a model, so that only
// what belongs to the agent itself is part of its fingerprint.
func (f *Fingerprinter) Agents(ctx context.Context, harnessID, catalogFolder string, tests []preflight.ResolvedTest) (map[string]string, error) {
	var keys []string
	for _, t := range tests {
		if key := t.Definition.Subject.CatalogAgentKey; key != "" {
			keys = append(keys, key)
		}
	}
	slices.Sort(keys)
	keys = slices.Compact(keys)

	prints := make(map[string]string, len(keys))
	if len(keys) == 0 {
		return prints, nil
	}

	deployer, err := f.options.Deployer(harnessID, catalogFolder)
	if err != nil {
		return nil, fmt.Errorf("fingerprint: preparing the deployer for harness %q: %w", harnessID, err)
	}
	for _, key := range keys {
		print, err := f.agent(ctx, deployer, harnessID, key)
		if err != nil {
			return nil, fmt.Errorf("fingerprint: subject agent %q: %w", key, err)
		}
		prints[key] = print
	}
	return prints, nil
}

// agent renders one agent into a temporary folder, hashes the rendered file and
// removes the folder.
func (f *Fingerprinter) agent(ctx context.Context, deployer domain.AgentDeployer, harnessID, key string) (string, error) {
	workspace, err := f.scratchWorkspace()
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(workspace)

	result, err := deployer.Render(ctx, domain.RenderAgentRequest{
		CatalogAgentKey: key,
		HarnessID:       harnessID,
		WorkspaceRoot:   workspace,
		Workflows:       []string{},
	})
	if err != nil {
		return "", err
	}
	rendered := result.DestinationPath
	if !filepath.IsAbs(rendered) {
		rendered = filepath.Join(workspace, rendered)
	}
	content, err := os.ReadFile(rendered)
	if err != nil {
		return "", fmt.Errorf("reading the rendered agent: %w", err)
	}

	d := newDigest()
	d.add("agent", content)
	return d.String(), nil
}

// scratchWorkspace creates a new empty folder below the scratch root.
func (f *Fingerprinter) scratchWorkspace() (string, error) {
	root := f.options.ScratchRoot
	if root != "" {
		abs, err := filepath.Abs(root)
		if err != nil {
			return "", fmt.Errorf("resolving the scratch folder %s: %w", root, err)
		}
		if err := os.MkdirAll(abs, 0o755); err != nil {
			return "", fmt.Errorf("creating the scratch folder %s: %w", abs, err)
		}
		root = abs
	}
	workspace, err := os.MkdirTemp(root, "fingerprint-*")
	if err != nil {
		return "", fmt.Errorf("creating a temporary folder: %w", err)
	}
	return workspace, nil
}
