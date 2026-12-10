package app_test

// claude_skill_update_test.go verifies that updating a Claude Code workspace deployed before the
// generic skill tool mapped to Skill rewrites the tools line of an agent whose catalog source
// declares skill, without a catalog version change, while the project region and the other
// tools stay. An agent that does not declare skill gains no Skill. The run uses the real
// built-in Claude Code module against the frozen catalog.

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"mosaic-deploy/internal/app"
	"mosaic-deploy/internal/app/interactiontest"
	"mosaic-deploy/internal/deploy"
	"mosaic-deploy/internal/domain"
	"mosaic-deploy/internal/manifest"
	"mosaic-deploy/internal/manifest/manifesttest"
	"mosaic-deploy/internal/plan"
)

const (
	csAgentPath   = ".claude/agents/" + tuAgentKey + ".md"
	csProjectText = "USER-PROJECT-NOTES-MUST-SURVIVE"
)

// csCatalogSource returns the generic source of the agent with the given catalog tools.
func csCatalogSource(tools string) string {
	return `---
id: 99
version: 1.0.0
name: plan-review
description: Reviews plans
model: {model-identifier}
tools: [` + tools + `]
recommended_tier: HIGH
tier_rationale: minimal
required_skills: []
---

<Identity type="core">
Static prose.
<IdentityExtension type="project">
</IdentityExtension>
</Identity>
`
}

// csDeployed returns an agent file deployed with the old mapping: the same catalog version as
// the source, an outdated tool-mappings stamp, the given tools scalar and user project content.
func csDeployed(toolsScalar string) string {
	return "---\nmosaic_id: 99\nversion: 1.0.0\nmosaic_tool_mappings_version: oldhash\n" +
		"name: plan-review\ndescription: Reviews plans\nmodel: claude-sonnet-4-5\ntools: " + toolsScalar +
		"\n---\n\n<Identity type=\"core\">\nStatic prose.\n<IdentityExtension type=\"project\">\n" +
		csProjectText + "\n</IdentityExtension>\n</Identity>\n"
}

// csUpdateRun is the observable outcome of runClaudeUpdate.
type csUpdateRun struct {
	written string
	plans   []domain.Plan
}

// toolNames returns the comma-separated names of the tools line, empty when there is none.
func (r csUpdateRun) toolNames() []string {
	line := strings.TrimSpace(strings.TrimPrefix(toolsLine(r.written), "tools:"))
	var names []string
	for _, part := range strings.Split(line, ",") {
		if s := strings.TrimSpace(part); s != "" {
			names = append(names, s)
		}
	}
	return names
}

// runClaudeUpdate runs DeployAgents for the agent over a workspace that holds the deployed file
// recorded in the manifest, using the real Claude Code module.
func runClaudeUpdate(t *testing.T, source, deployed string) csUpdateRun {
	t.Helper()
	review := &tuReview{Stub: interactiontest.NewBuilder().AnswerReview(true).Build()}
	deps, ws := newBaseDeps(t, review.Stub)
	deps.Interaction = review
	cat := injCatalog()
	cat.sources["src/"+tuAgentKey+".md"] = []byte(source)
	deps.Catalog = cat
	deps.Planner = plan.New()
	mod := rbModule(t, hClaude)
	deps.Registry = &stubRegistry{
		list:    []domain.HarnessRef{mod.Ref()},
		modules: map[string]domain.HarnessModule{hClaude: mod},
	}
	target := filepath.Join(ws, filepath.FromSlash(csAgentPath))
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		t.Fatalf("create agents dir: %v", err)
	}
	if err := os.WriteFile(target, []byte(deployed), 0o644); err != nil {
		t.Fatalf("seed deployed agent: %v", err)
	}
	entry := domain.ManifestEntry{
		Ref:        domain.ArtifactRef{Kind: domain.ArtifactAgent, Key: tuAgentKey},
		TargetPath: csAgentPath, Version: "1.0.0", ContentHash: manifest.Hash([]byte(deployed)),
	}
	deps.Manifest = &stubManifestStore{snap: manifest.Snapshot{State: manifest.StatePresent, Manifest: domain.Manifest{
		SchemaVersion: "1", Harnesses: []domain.HarnessSection{{HarnessID: hClaude}},
		Entries: manifesttest.WithHarness(hClaude, []domain.ManifestEntry{entry}),
	}}}
	deps.Executor = deploy.NewExecutor(deps.Manifest, deps.Logger, deps.Todo)
	req := app.DeployAgentsRequest{
		HarnessID: hClaude, WorkspacePath: ws, Scope: domain.ScopeProject, AutoConfirmPlan: true,
		SubagentIDs: []string{tuAgentKey}, UtilityAgentIDs: []string{}, StandaloneAgentIDs: []string{},
		InfrastructureAgentIDs: []string{},
		SkipAll:                map[domain.QuestionID]bool{domain.QTierModel: true, domain.QAgentModel: true},
	}
	if _, err := app.New(deps).DeployAgents(context.Background(), req); err != nil {
		t.Fatalf("DeployAgents: %v", err)
	}
	b, err := os.ReadFile(target)
	if err != nil {
		t.Fatalf("read %s: %v", csAgentPath, err)
	}
	return csUpdateRun{written: string(b), plans: review.plans}
}

func TestUpdateClaudeSkill_SkillDeclaringAgentGainsSkillWithoutCatalogVersionChange(t *testing.T) {
	run := runClaudeUpdate(t, csCatalogSource("skill, file_read"), csDeployed("Read"))

	if got := countName(run.toolNames(), "Skill"); got != 1 {
		t.Errorf("Skill must appear once in the tools line, got %d in %q", got, toolsLine(run.written))
	}
	if countName(run.toolNames(), "Read") != 1 {
		t.Errorf("Read must stay in the tools line, got %q", toolsLine(run.written))
	}
}

func TestUpdateClaudeSkill_UpdatePreservesProjectRegion(t *testing.T) {
	run := runClaudeUpdate(t, csCatalogSource("skill, file_read"), csDeployed("Read"))

	// The rewrite must have happened, and must have kept the user's own content.
	if countName(run.toolNames(), "Skill") != 1 {
		t.Fatalf("the agent was not rewritten to include Skill: %q", toolsLine(run.written))
	}
	if !strings.Contains(run.written, "<IdentityExtension type=\"project\">\n"+csProjectText+"\n</IdentityExtension>") {
		t.Errorf("project region content was not preserved:\n%s", run.written)
	}
}

func TestUpdateClaudeSkill_AgentWithoutSkillDeclarationGainsNoSkill(t *testing.T) {
	run := runClaudeUpdate(t, csCatalogSource("file_read"), csDeployed("Read"))

	if countName(run.toolNames(), "Skill") != 0 {
		t.Errorf("an agent that does not declare skill must not gain Skill: %q", toolsLine(run.written))
	}
	if !strings.Contains(run.written, csProjectText) {
		t.Errorf("project region content was not preserved:\n%s", run.written)
	}
}

func TestUpdateClaudeSkill_HandAddedSkillIsNotDuplicated(t *testing.T) {
	run := runClaudeUpdate(t, csCatalogSource("skill, file_read"), csDeployed("Read, Skill"))

	if got := countName(run.toolNames(), "Skill"); got != 1 {
		t.Errorf("Skill must appear exactly once, got %d in %q", got, toolsLine(run.written))
	}
}

func TestUpdateClaudeSkill_CustomToolSurvivesTheRewrite(t *testing.T) {
	run := runClaudeUpdate(t, csCatalogSource("skill, file_read"), csDeployed("Read, my-custom-tool"))

	names := run.toolNames()
	if countName(names, "Skill") != 1 {
		t.Fatalf("the agent was not rewritten to include Skill: %q", toolsLine(run.written))
	}
	if countName(names, "my-custom-tool") != 1 {
		t.Errorf("the user's custom tool must stay, got %q", toolsLine(run.written))
	}
}
