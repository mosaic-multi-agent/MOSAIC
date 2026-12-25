package fingerprint_test

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"mosaic-agent-test/internal/domain"
)

// MockDeployer composes agent files from the catalogue folder the way the
// deployment tool does: definition, harness content, protocol, shared sections
// and, for an orchestrator, the selected workflows. A manifest records the time
// and place of each deployment.
type MockDeployer struct {
	harnessID     string
	catalogFolder string
}

var _ domain.AgentDeployer = (*MockDeployer)(nil)

var mockHarnessFolders = map[string]string{"claude-code": "Claude Code", "opencode-v2": "OpenCode V2"}

func newMockDeployer(harnessID, catalogFolder string) (domain.AgentDeployer, error) {
	return &MockDeployer{harnessID: harnessID, catalogFolder: catalogFolder}, nil
}

func (m *MockDeployer) Render(_ context.Context, req domain.RenderAgentRequest) (domain.RenderAgentResult, error) {
	source, key := req.SourcePath, strings.TrimSuffix(filepath.Base(req.SourcePath), ".md")
	if req.CatalogAgentKey != "" {
		if req.Workflows == nil {
			return domain.RenderAgentResult{}, errors.New("mock deployer: no workflow selection")
		}
		found, err := m.findAgent(req.CatalogAgentKey)
		if err != nil {
			return domain.RenderAgentResult{}, err
		}
		source, key = found, req.CatalogAgentKey
	}
	content, err := m.compose(source, req.Workflows)
	if err != nil {
		return domain.RenderAgentResult{}, err
	}
	if req.Model != "" {
		content += "model: " + req.Model + "\n"
	}
	destination, err := m.write(req.WorkspaceRoot, key, content, req.DryRun)
	return domain.RenderAgentResult{DestinationPath: destination, AgentKey: key, SourceVersion: "1.0.0"}, err
}

func (m *MockDeployer) Deploy(ctx context.Context, req domain.DeployRequest) (domain.DeployResult, error) {
	if req.Workflows == nil {
		return domain.DeployResult{}, errors.New("mock deployer: no workflow selection")
	}
	keys := append([]string{"orchestrator"}, req.InfrastructureAgentIDs...)
	for _, id := range req.Workflows {
		body, err := m.workflow(id)
		if err != nil {
			return domain.DeployResult{}, err
		}
		for _, line := range strings.Split(body, "\n") {
			if agent, ok := strings.CutPrefix(line, "  - "); ok {
				keys = append(keys, strings.TrimSpace(agent))
			}
		}
	}
	var result domain.DeployResult
	for _, key := range keys {
		rendered, err := m.Render(ctx, domain.RenderAgentRequest{
			CatalogAgentKey: key, HarnessID: m.harnessID, WorkspaceRoot: req.WorkspaceRoot,
			Workflows: workflowsFor(key, req.Workflows), DryRun: req.DryRun,
			Model: req.TierModels[tierOf(key)],
		})
		if err != nil {
			return domain.DeployResult{}, err
		}
		result.Agents = append(result.Agents, domain.DeployedAgent{Key: key, DestinationPath: rendered.DestinationPath})
	}
	return result, nil
}

// tierOf is the recommended tier of the world's agent with the given key.
func tierOf(key string) string {
	if key == "orchestrator" {
		return domain.TierTestSubject
	}
	return domain.TierTestStub
}

func workflowsFor(key string, selected []string) []string {
	if key == "orchestrator" {
		return selected
	}
	return []string{}
}

func (m *MockDeployer) findAgent(key string) (string, error) {
	for _, pattern := range []string{"Orchestrator", filepath.Join("Subagents", "*")} {
		matches, _ := filepath.Glob(filepath.Join(m.catalogFolder, pattern, key+".md"))
		if len(matches) > 0 {
			return matches[0], nil
		}
	}
	return "", fmt.Errorf("mock deployer: agent %q is not in the catalogue", key)
}

func (m *MockDeployer) workflow(id string) (string, error) {
	matches, _ := filepath.Glob(filepath.Join(m.catalogFolder, "Workflows", "*", id+".md"))
	if len(matches) == 0 {
		return "", fmt.Errorf("mock deployer: workflow %q is not in the catalogue", id)
	}
	data, err := os.ReadFile(matches[0])
	return string(data), err
}

func (m *MockDeployer) compose(source string, workflows []string) (string, error) {
	injections := filepath.Join(m.catalogFolder, "HarnessInjections", mockHarnessFolders[m.harnessID])
	parts := []string{
		source,
		filepath.Join(injections, "HarnessInjections.md"),
		filepath.Join(m.catalogFolder, "CommunicationProtocol.md"),
		filepath.Join(m.catalogFolder, "DeployedSections.md"),
	}
	if strings.HasPrefix(filepath.Base(source), "orchestrator") {
		parts = append(parts, filepath.Join(injections, "HarnessInjectionsOrchestrator.md"))
	}
	var out strings.Builder
	for _, path := range parts {
		data, err := os.ReadFile(path)
		if err != nil {
			return "", fmt.Errorf("mock deployer: %w", err)
		}
		out.Write(data)
		out.WriteString("\n")
	}
	for _, id := range workflows {
		body, err := m.workflow(id)
		if err != nil {
			return "", err
		}
		out.WriteString(body + "\n")
	}
	return out.String(), nil
}

func (m *MockDeployer) write(workspace, key, content string, dryRun bool) (string, error) {
	destination := filepath.Join(workspace, ".claude", "agents", key+".md")
	if dryRun {
		return destination, nil
	}
	if err := os.MkdirAll(filepath.Dir(destination), 0o755); err != nil {
		return "", err
	}
	if err := os.WriteFile(destination, []byte(content), 0o644); err != nil {
		return "", err
	}
	manifest := fmt.Sprintf("deployed_at: %d\nworkspace: %s\n", time.Now().UnixNano(), workspace)
	return destination, os.WriteFile(filepath.Join(workspace, ".claude", "manifest.yaml"), []byte(manifest), 0o644)
}
