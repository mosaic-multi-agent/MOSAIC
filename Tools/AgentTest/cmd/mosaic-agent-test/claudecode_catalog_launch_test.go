package main

// A catalog subject authors no definition path: setup learns it from the
// deployment. These tests drive the runner's real setup and launch steps with
// the real Claude Code adapter and check that the launch reads the deployed
// definition.

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"mosaic-agent-test/internal/domain"
	"mosaic-agent-test/internal/harness/claudecode"
	"mosaic-agent-test/internal/runner"
)

const catalogSubjectKey = "orchestrator"

// definitionWritingDeployer is a domain.AgentDeployer double that behaves like
// the deployment tool for one catalog subject: it writes the agent's definition
// into the workspace and reports where it put it.
type definitionWritingDeployer struct {
	fakeDeployer
}

func (definitionWritingDeployer) Deploy(_ context.Context, req domain.DeployRequest) (domain.DeployResult, error) {
	dir := filepath.Join(req.WorkspaceRoot, filepath.FromSlash(claudecode.AgentsRelDir))
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return domain.DeployResult{}, err
	}
	// The tools differ from the built-in set allowed to an unrestricted agent.
	definition := "---\nname: " + catalogSubjectKey + "\ndescription: test subject\n" +
		"model: " + req.TierModels[domain.TierTestSubject] + "\ntools: Read, Glob, Task\n---\n\nBody.\n"
	path := filepath.Join(dir, catalogSubjectKey+".md")
	if err := os.WriteFile(path, []byte(definition), 0o644); err != nil {
		return domain.DeployResult{}, err
	}
	return domain.DeployResult{
		Agents: []domain.DeployedAgent{{Key: catalogSubjectKey, DestinationPath: path}},
	}, nil
}

// subjectTierCatalog writes a test catalog declaring the subject agent's tier.
func subjectTierCatalog(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	dir := filepath.Join(root, "Orchestrator")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatalf("creating catalog folder: %v", err)
	}
	content := "---\nname: " + catalogSubjectKey + "\nrecommended_tier: " + domain.TierTestSubject + "\n---\nBody.\n"
	if err := os.WriteFile(filepath.Join(dir, catalogSubjectKey+".md"), []byte(content), 0o644); err != nil {
		t.Fatalf("writing catalog file: %v", err)
	}
	return root
}

// flagValues returns the value following each occurrence of flag in args.
func flagValues(args []string, flag string) []string {
	var values []string
	for i := 0; i+1 < len(args); i++ {
		if args[i] == flag {
			values = append(values, args[i+1])
		}
	}
	return values
}

func TestRun_ClaudeCodeCatalogSubjectLaunchAllowsDeployedDefinitionTools(t *testing.T) {
	req := minimalRunnerRequest("claudecode-catalog-launch")
	req.Test.Definition.Subject.Identity = catalogSubjectKey
	req.Test.Definition.Subject.CatalogAgentKey = catalogSubjectKey
	req.Test.Definition.Subject.DefinitionPath = ""

	deps := realAdapterRunnerDeps(t, claudecode.New(claudecode.Options{}), "")
	deps.Deploy = definitionWritingDeployer{}
	deps.CatalogFolder = subjectTierCatalog(t)

	var launched []domain.SpawnPlan
	deps.Launcher = capturingLauncher{fn: func(_ context.Context, plan domain.SpawnPlan) (domain.SubjectResult, error) {
		launched = append(launched, plan)
		return domain.SubjectResult{Disposition: domain.DispositionCompleted}, nil
	}}

	if _, err := runner.Run(context.Background(), deps, req, nil); err != nil {
		t.Fatalf("runner.Run returned unexpected error: %v", err)
	}

	if len(launched) != 1 {
		t.Fatalf("subject launched %d time(s), want 1", len(launched))
	}
	got := flagValues(launched[0].Args, "--allowedTools")
	slices.Sort(got)
	want := []string{"Agent", "Glob", "Read", "Task"}
	if !slices.Equal(got, want) {
		t.Errorf("--allowedTools rules = %v, want %v from the deployed definition", got, want)
	}
}
