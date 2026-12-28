package app_test

// unsupported_artifact_flow_test.go specifies that runs on an external harness continue
// without the artifacts its module does not support, and name them.

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"mosaic-deploy/internal/app"
	"mosaic-deploy/internal/domain"
)

const (
	flowSkillID = "flow-skill"
	// bareHookID has no variant for the module's harness, so the module does not carry it.
	bareHookID     = "bare-hook"
	bareHookReason = "no hooks"
)

// unsupportedCatalog is failureCatalog plus a skill required by parity-runner and a second
// hook bundle the module does not carry.
func unsupportedCatalog(t *testing.T) string {
	t.Helper()
	root := failureCatalog(t)
	runner := filepath.Join(root, "Subagents", "Execution", "parity-runner.md")
	data, err := os.ReadFile(runner)
	if err != nil {
		t.Fatalf("read runner: %v", err)
	}
	edited := strings.Replace(string(data), "required_skills: []", "required_skills: ["+flowSkillID+"]", 1)
	if err := os.WriteFile(runner, []byte(edited), 0o644); err != nil {
		t.Fatalf("write runner: %v", err)
	}
	trWrite(t, root, "Skills/"+flowSkillID+"/SKILL.md",
		"---\nname: "+flowSkillID+"\ndescription: Fixture skill.\nversion: 1.0.0\n---\nBody.\n")
	trWrite(t, root, "Skills/"+flowSkillID+"/sub/ref.md", "Reference.\n")
	trWrite(t, root, "Hooks/"+bareHookID+"/hook.yaml", "schema_version: \"1\"\nid: "+bareHookID+
		"\nversion: 1.0.0\ndescription: Fixture hook.\n\nvariants:\n  "+hClaude+":\n    supported: true\n"+
		"    files:\n      - source: bare.sh\n        target: bare.sh\n    registration: []\n")
	trWrite(t, root, "Hooks/"+bareHookID+"/"+hClaude+"/bare.sh", "#!/bin/sh\n")
	return root
}

func newTestUnsupportedEnv(t *testing.T) *textEnv {
	t.Helper()
	return newTestFailureEnvWithCatalog(t, unsupportedCatalog(t))
}

func unsupportedDeployRequest(ws string) app.DeployRequest {
	req := failureDeployRequest(ws)
	req.HookIDs = []string{failureHookID, bareHookID}
	return req
}

func skipped(kind domain.ArtifactKind, key, reason string) domain.UnsupportedArtifact {
	return domain.UnsupportedArtifact{Ref: domain.ArtifactRef{Kind: kind, Key: key}, Reason: reason}
}

func assertExists(t *testing.T, ws string, want bool, rel string) {
	t.Helper()
	_, err := os.Stat(filepath.Join(ws, filepath.FromSlash(rel)))
	if got := err == nil; got != want {
		t.Errorf("%s exists = %v, want %v", rel, got, want)
	}
}

func assertNamed(t *testing.T, got []domain.UnsupportedArtifact, want ...domain.UnsupportedArtifact) {
	t.Helper()
	for _, w := range want {
		if !slices.Contains(got, w) {
			t.Errorf("UnsupportedArtifacts = %+v, want it to contain %+v", got, w)
		}
	}
}

func TestUnsupportedDeploy_MixedRun_SucceedsAndNamesEachSkippedArtifact(t *testing.T) {
	env, ws := newTestUnsupportedEnv(t), t.TempDir()
	env.module.fail(t, moduleFault{Unsupported: []string{"parity-helper", flowSkillID}})

	summary, err := env.svc.DeployNew(context.Background(), unsupportedDeployRequest(ws))

	if err != nil {
		t.Fatalf("DeployNew: %v", err)
	}
	want := []domain.UnsupportedArtifact{
		skipped(domain.ArtifactAgent, "parity-helper", moduleFailureMarker),
		skipped(domain.ArtifactSkill, flowSkillID, moduleFailureMarker),
		skipped(domain.ArtifactHook, bareHookID, bareHookReason),
	}
	if !reflect.DeepEqual(summary.UnsupportedArtifacts, want) {
		t.Errorf("UnsupportedArtifacts = %+v, want %+v", summary.UnsupportedArtifacts, want)
	}
	assertExists(t, ws, false, ".text/agents/parity-helper.md")
	assertExists(t, ws, false, ".text/skills/"+flowSkillID+"/SKILL.md")
	assertExists(t, ws, false, ".text/hooks/bare.sh")
	assertExists(t, ws, true, ".text/agents/parity-runner.md")
	assertExists(t, ws, true, ".text/agents/parity-checker.md")
	assertExists(t, ws, true, ".text/hooks/logger.sh")
	for _, line := range readDetail(env.module.dir) {
		if line == "tools parity-helper" || line == "frontmatter parity-helper" {
			t.Errorf("unsupported agent was asked about: %q", line)
		}
	}
}

func TestUnsupportedDeploy_EverythingSupported_PlacesSkillSubfoldersAndNamesNothing(t *testing.T) {
	env, ws := newTestUnsupportedEnv(t), t.TempDir()
	req := unsupportedDeployRequest(ws)
	req.HookIDs = []string{failureHookID}

	summary, err := env.svc.DeployNew(context.Background(), req)

	if err != nil {
		t.Fatalf("DeployNew: %v", err)
	}
	if summary.UnsupportedArtifacts != nil {
		t.Errorf("UnsupportedArtifacts = %+v, want nil", summary.UnsupportedArtifacts)
	}
	assertExists(t, ws, true, ".text/skills/"+flowSkillID+"/sub/ref.md")
}

func TestUnsupportedDeploy_DoesNotChangeTheOutcome(t *testing.T) {
	clean := unsupportedDeployRequest(t.TempDir())
	clean.UtilityAgentIDs, clean.HookIDs = []string{}, []string{failureHookID}
	cleanSummary, err := newTestUnsupportedEnv(t).svc.DeployNew(context.Background(), clean)
	if err != nil {
		t.Fatalf("clean deploy: %v", err)
	}
	env := newTestUnsupportedEnv(t)
	env.module.fail(t, moduleFault{Unsupported: []string{"parity-helper"}})

	summary, err := env.svc.DeployNew(context.Background(), unsupportedDeployRequest(t.TempDir()))

	if err != nil {
		t.Fatalf("DeployNew: %v", err)
	}
	if summary.Outcome != cleanSummary.Outcome {
		t.Errorf("outcome = %s, want %s", summary.Outcome, cleanSummary.Outcome)
	}
}

func TestUnsupportedDeploy_DryRun_PlanNamesSkippedArtifacts(t *testing.T) {
	env, ws := newTestUnsupportedEnv(t), t.TempDir()
	env.module.fail(t, moduleFault{Unsupported: []string{flowSkillID}})
	req := unsupportedDeployRequest(ws)
	req.DryRun = true

	summary, err := env.svc.DeployNew(context.Background(), req)

	if err != nil {
		t.Fatalf("DeployNew: %v", err)
	}
	if summary.DryRunPlan == nil {
		t.Fatal("no dry-run plan")
	}
	want := []domain.UnsupportedArtifact{
		skipped(domain.ArtifactSkill, flowSkillID, moduleFailureMarker),
		skipped(domain.ArtifactHook, bareHookID, bareHookReason),
	}
	for _, got := range [][]domain.UnsupportedArtifact{summary.DryRunPlan.UnsupportedArtifacts, summary.UnsupportedArtifacts} {
		if !reflect.DeepEqual(got, want) {
			t.Errorf("UnsupportedArtifacts = %+v, want %+v", got, want)
		}
	}
}

func TestUnsupportedDeployAgents_ContinuesAndNamesSkippedArtifacts(t *testing.T) {
	env, ws := newTestUnsupportedEnv(t), t.TempDir()
	env.module.fail(t, moduleFault{Unsupported: []string{"parity-helper", flowSkillID}})

	summary, err := env.svc.DeployAgents(context.Background(), app.DeployAgentsRequest{
		HarnessID: textHarnessID, WorkspacePath: ws, Scope: domain.ScopeProject,
		SubagentIDs: []string{"parity-runner"}, UtilityAgentIDs: []string{"parity-helper"},
		InfrastructureAgentIDs: []string{}, StandaloneAgentIDs: []string{},
		AgentModels: failureModels(), AutoConfirmPlan: true,
	})

	if err != nil {
		t.Fatalf("DeployAgents: %v", err)
	}
	assertNamed(t, summary.UnsupportedArtifacts,
		skipped(domain.ArtifactAgent, "parity-helper", moduleFailureMarker),
		skipped(domain.ArtifactSkill, flowSkillID, moduleFailureMarker))
	assertExists(t, ws, true, ".text/agents/parity-runner.md")
	assertExists(t, ws, false, ".text/agents/parity-helper.md")
}

func TestUnsupportedDeployHooks_ContinuesAndNamesSkippedBundles(t *testing.T) {
	env, ws := newTestUnsupportedEnv(t), t.TempDir()

	summary, err := env.svc.DeployHooks(context.Background(), app.DeployHooksRequest{
		HarnessID: textHarnessID, WorkspacePath: ws, Scope: domain.ScopeProject,
		HookIDs: []string{failureHookID, bareHookID}, AutoConfirmPlan: true,
	})

	if err != nil {
		t.Fatalf("DeployHooks: %v", err)
	}
	want := []domain.UnsupportedArtifact{skipped(domain.ArtifactHook, bareHookID, bareHookReason)}
	if !reflect.DeepEqual(summary.UnsupportedArtifacts, want) {
		t.Errorf("UnsupportedArtifacts = %+v, want %+v", summary.UnsupportedArtifacts, want)
	}
	assertExists(t, ws, true, ".text/hooks/logger.sh")
}

func TestUnsupportedRender_AgentNotSupported_FailsAndWritesNothing(t *testing.T) {
	for name, explicit := range map[string]bool{"harness path": false, "explicit path": true} {
		t.Run(name, func(t *testing.T) {
			env, ws := newTestUnsupportedEnv(t), t.TempDir()
			env.module.fail(t, moduleFault{Unsupported: []string{"parity-runner"}})
			before := textTree(t, ws)

			_, err := env.svc.RenderAgent(context.Background(), renderFailureRequest(ws, "parity-runner", explicit))

			if !errors.Is(err, domain.ErrArtifactUnsupported) {
				t.Errorf("err = %v, want one wrapping ErrArtifactUnsupported", err)
			}
			assertTextTreeUnchanged(t, ws, before)
		})
	}
}

// claudeWorkspace is a deployment for Claude Code that holds the fixture skill.
func claudeWorkspace(t *testing.T, env *textEnv) string {
	t.Helper()
	ws := t.TempDir()
	req := failureDeployRequest(ws)
	req.HarnessID, req.HookIDs = hClaude, []string{}
	if _, err := env.svc.DeployNew(context.Background(), req); err != nil {
		t.Fatalf("deploy the workspace: %v", err)
	}
	return ws
}

func transformToModule(t *testing.T, env *textEnv, ws string) app.TransformHarnessResult {
	t.Helper()
	res, err := runTransform(env, transformFailureCase{src: hClaude, tgt: textHarnessID}, ws, false, true)
	if err != nil {
		t.Fatalf("TransformHarness: %v", err)
	}
	return res
}

func skillOutcome(t *testing.T, res app.TransformHarnessResult) app.TransformFileOutcome {
	t.Helper()
	for _, f := range res.Files {
		if f.Kind == domain.ArtifactSkill && f.Key == flowSkillID {
			return f
		}
	}
	t.Fatalf("no outcome for skill %s: %+v", flowSkillID, res.Files)
	return app.TransformFileOutcome{}
}

func TestUnsupportedTransform_SkillWithOneUnsupportedFile_IsSkippedAsAWhole(t *testing.T) {
	env := newTestUnsupportedEnv(t)
	ws := claudeWorkspace(t, env)
	env.module.fail(t, moduleFault{Unsupported: []string{flowSkillID + " sub/ref.md"}})

	res := transformToModule(t, env, ws)

	if got := skillOutcome(t, res); got.Status != app.StatusSkipped || got.Skip != app.SkipUnsupported {
		t.Errorf("skill = %+v, want it skipped as unsupported", got)
	}
	assertExists(t, ws, false, ".text/skills/"+flowSkillID)
	assertExists(t, ws, true, ".text/agents/parity-runner.md")
}

// nestedSkillPaths makes the module place the skill's files under another folder than
// <skills folder>/<key>.
func nestedSkillPaths() moduleFault {
	return moduleFault{Paths: map[string]string{flowSkillID: ".text/skills/nested/" + flowSkillID + "/{file}"}}
}

func TestUnsupportedTransform_Skill_IsWrittenWhereTheModuleSays(t *testing.T) {
	env := newTestUnsupportedEnv(t)
	ws := claudeWorkspace(t, env)
	env.module.fail(t, nestedSkillPaths())

	res := transformToModule(t, env, ws)

	assertExists(t, ws, true, ".text/skills/nested/"+flowSkillID+"/SKILL.md")
	assertExists(t, ws, true, ".text/skills/nested/"+flowSkillID+"/sub/ref.md")
	assertExists(t, ws, false, ".text/skills/"+flowSkillID)
	if got := skillOutcome(t, res).DestinationPath; got != ".text/skills/nested/"+flowSkillID {
		t.Errorf("DestinationPath = %q, want the folder containing all files", got)
	}
}

func TestUnsupportedTransform_Skill_ExistingModulePathIsKept(t *testing.T) {
	env := newTestUnsupportedEnv(t)
	ws := claudeWorkspace(t, env)
	existing := ".text/skills/nested/" + flowSkillID + "/SKILL.md"
	trWrite(t, ws, existing, "kept as it is\n")
	env.module.fail(t, nestedSkillPaths())

	res := transformToModule(t, env, ws)

	if got := skillOutcome(t, res); got.Skip != app.SkipDestinationExists {
		t.Errorf("skill = %+v, want it skipped because it exists", got)
	}
}
