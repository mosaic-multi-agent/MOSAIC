package runner_test

// The launch of the subject receives the same definition path that
// provisioning received, however setup obtained that path: from the catalog
// deployment, from rendering the single subject, or from the authored test.

import (
	"context"
	"path/filepath"
	"testing"

	"mosaic-agent-test/internal/domain"
	"mosaic-agent-test/internal/runner"
)

// assertLaunchSharesDefinitionPath runs req and requires both provisioning and
// launch to have received want as the subject's definition path.
func assertLaunchSharesDefinitionPath(t *testing.T, h *harness, req runner.Request, want string) {
	t.Helper()

	if _, err := runner.Run(context.Background(), h.Deps, req, nil); err != nil {
		t.Fatalf("Run returned unexpected error: %v", err)
	}

	provisioned := h.Adapter.lastProvisionReq.Subject.DefinitionPath
	if provisioned != want {
		t.Fatalf("provisioning DefinitionPath = %q, want %q", provisioned, want)
	}
	if launched := h.Adapter.lastSpawnPlanSubject.DefinitionPath; launched != provisioned {
		t.Errorf("launch DefinitionPath = %q, want the provisioned %q", launched, provisioned)
	}
}

func TestRun_CatalogSubjectLaunchReceivesDeployedDefinitionPath(t *testing.T) {
	h := newHarness(t)
	req := catalogueRequest("launch-path-catalog")

	assertLaunchSharesDefinitionPath(t, h, req, filepath.Join(".claude", "agents", "orchestrator.md"))
}

// A subject declaring both a catalog key and stub agents is the one case in
// which setup renders the single subject agent instead of deploying the catalog.
func TestRun_RenderedSubjectLaunchReceivesRenderedDefinitionPath(t *testing.T) {
	h := newHarness(t)
	h.Deployer.renderFn = func(req domain.RenderAgentRequest) (domain.RenderAgentResult, error) {
		name := req.CatalogAgentKey
		if name == "" {
			name = "researcher"
		}
		return domain.RenderAgentResult{
			DestinationPath: filepath.Join(req.WorkspaceRoot, ".claude", "agents", name+".md"),
			AgentKey:        name,
		}, nil
	}

	req := renderingRequest("launch-path-rendered")
	req.Test.Definition.StubAgents = []domain.StubAgent{
		{
			Identity:   domain.CollaboratorIdentity{ToolName: "dispatch", AgentIdentity: "researcher"},
			SourcePath: "/workspace/agents/researcher.md",
		},
	}

	assertLaunchSharesDefinitionPath(t, h, req, filepath.Join(".claude", "agents", "orchestrator.md"))
}

func TestRun_AuthoredDefinitionPathReachesLaunchUnchanged(t *testing.T) {
	h := newHarness(t)
	req := newRequest("launch-path-authored")

	assertLaunchSharesDefinitionPath(t, h, req, "researcher.md")
}
