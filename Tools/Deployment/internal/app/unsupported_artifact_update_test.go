package app_test

// unsupported_artifact_update_test.go specifies that update and workflow update continue past
// the artifacts an external module does not support, and that no flow asks about them.

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"mosaic-common/docformat"
	"mosaic-deploy/internal/app"
	"mosaic-deploy/internal/domain"
)

const (
	// secondHookID sorts after failureHookID, so skipping the first shifts its position.
	secondHookID     = "second-hook"
	secondHookScript = "#!/bin/sh\necho second\n"
	handEdit         = "edited by hand\n"
)

// mixedUpdateWorkspace is an outdated deployment holding a skill and two hook bundles, in which
// the skill's and the bundles' files were edited by hand too.
func mixedUpdateWorkspace(t *testing.T) (*textEnv, string) {
	t.Helper()
	root := unsupportedCatalog(t)
	trWrite(t, root, "Hooks/"+secondHookID+"/hook.yaml", "schema_version: \"1\"\nid: "+secondHookID+
		"\nversion: 1.0.0\ndescription: Fixture hook.\n\nvariants:\n  "+textHarnessID+":\n    supported: true\n"+
		"    files:\n      - source: second.sh\n        target: second.sh\n    registration: []\n")
	trWrite(t, root, "Hooks/"+secondHookID+"/"+textHarnessID+"/second.sh", secondHookScript)
	env := newTestFailureEnvWithCatalog(t, root)
	ws := outdatedWorkspace(t, env)
	if _, err := env.svc.DeployHooks(context.Background(), app.DeployHooksRequest{
		HarnessID: textHarnessID, WorkspacePath: ws, Scope: domain.ScopeProject,
		HookIDs: []string{secondHookID}, AutoConfirmPlan: true,
	}); err != nil {
		t.Fatalf("deploy the second hook: %v", err)
	}
	for _, rel := range []string{
		".text/skills/" + flowSkillID + "/SKILL.md", ".text/skills/" + flowSkillID + "/sub/ref.md",
		".text/hooks/logger.sh", ".text/hooks/second.sh",
	} {
		trWrite(t, ws, rel, handEdit)
	}
	return env, ws
}

func readText(t *testing.T, ws, rel string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(ws, filepath.FromSlash(rel)))
	if err != nil {
		t.Fatalf("read %s: %v", rel, err)
	}
	return string(data)
}

func runMixedUpdate(t *testing.T, env *textEnv, ws string) domain.RunSummary {
	t.Helper()
	req := textUpdateRequest(ws)
	req.AgentModels, req.ConflictDefault = failureModels(), domain.DecisionBackupThenOverwrite
	summary, err := env.svc.Update(context.Background(), req)
	if err != nil {
		t.Fatalf("Update: %v", err)
	}
	return summary
}

func TestUnsupportedUpdate_MixedRun_UpdatesTheRestAndNamesEachSkippedArtifact(t *testing.T) {
	env, ws := mixedUpdateWorkspace(t)
	env.module.fail(t, moduleFault{Unsupported: []string{
		"parity-runner", flowSkillID + " sub/ref.md", failureHookID,
	}})
	skippedFiles := []string{
		".text/agents/parity-runner.md",
		".text/skills/" + flowSkillID + "/SKILL.md", ".text/skills/" + flowSkillID + "/sub/ref.md",
		".text/hooks/logger.sh",
	}
	before := map[string]string{}
	for _, rel := range skippedFiles {
		before[rel] = readText(t, ws, rel)
	}

	summary := runMixedUpdate(t, env, ws)

	want := []domain.UnsupportedArtifact{
		skipped(domain.ArtifactAgent, "parity-runner", moduleFailureMarker),
		skipped(domain.ArtifactSkill, flowSkillID, moduleFailureMarker),
		skipped(domain.ArtifactHook, failureHookID, moduleFailureMarker),
	}
	if !reflect.DeepEqual(summary.UnsupportedArtifacts, want) {
		t.Errorf("UnsupportedArtifacts = %+v, want %+v", summary.UnsupportedArtifacts, want)
	}
	for _, rel := range skippedFiles {
		if readText(t, ws, rel) != before[rel] {
			t.Errorf("skipped file %s was changed", rel)
		}
	}
	assertTextRegion(t, textAgentPath(ws, "orchestrator-script"), docformat.HarnessRegionName,
		bothRegions("1.1.0", "2.1.0").Regions[docformat.HarnessRegionName])
	if got := readText(t, ws, ".text/hooks/second.sh"); got != secondHookScript {
		t.Errorf("supported hook file = %q, want it written again", got)
	}
}

func TestUnsupportedWorkflowUpdate_NewArtifactNotSupported_AddsTheWorkflowAndNamesIt(t *testing.T) {
	cases := []struct {
		name, unsupported string
		want              domain.UnsupportedArtifact
		absent, written   string
	}{
		{"agent", "parity-runner", skipped(domain.ArtifactAgent, "parity-runner", moduleFailureMarker),
			".text/agents/parity-runner.md", ".text/skills/" + flowSkillID + "/SKILL.md"},
		{"skill file", flowSkillID + " sub/ref.md", skipped(domain.ArtifactSkill, flowSkillID, moduleFailureMarker),
			".text/skills/" + flowSkillID, ".text/agents/parity-runner.md"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			env, ws := newTestUnsupportedEnv(t), t.TempDir()
			deployWithoutWorkflows(t, env, ws)
			env.module.fail(t, moduleFault{Unsupported: []string{tc.unsupported}})

			summary, err := env.svc.UpdateWorkflows(context.Background(), addWorkflowRequest(ws))

			if err != nil {
				t.Fatalf("UpdateWorkflows: %v", err)
			}
			assertNamed(t, summary.UnsupportedArtifacts, tc.want)
			assertExists(t, ws, false, tc.absent)
			assertExists(t, ws, true, tc.written)
			if !strings.Contains(readText(t, ws, ".text/agents/orchestrator.md"), "parity-flow") {
				t.Error("the orchestrator was not rewritten with the added workflow")
			}
		})
	}
}

func deployWithoutWorkflows(t *testing.T, env *textEnv, ws string) {
	t.Helper()
	req := failureDeployRequest(ws)
	req.WorkflowIDs, req.HookIDs = []string{}, []string{}
	if _, err := env.svc.DeployNew(context.Background(), req); err != nil {
		t.Fatalf("deploy the workspace: %v", err)
	}
	if strings.Contains(readText(t, ws, ".text/agents/orchestrator.md"), "parity-flow") {
		t.Fatal("the orchestrator holds the workflow before it was added")
	}
}

func addWorkflowRequest(ws string) app.WorkflowUpdateRequest {
	return app.WorkflowUpdateRequest{
		HarnessID: textHarnessID, WorkspacePath: ws, WorkflowIDs: []string{"parity-flow"},
		ConflictDefault: domain.DecisionBackupThenOverwrite, AutoConfirmPlan: true,
	}
}

// modelQuestionRun is a run in which only the given agent has no preset model.
type modelQuestionRun struct {
	name, agent string
	run         func(t *testing.T, env *textEnv, spy *questionSpy) error
}

func modelsWithout(agent string) map[string]string {
	models := failureModels()
	delete(models, agent)
	return models
}

// askThrough puts spy in front of the session's interaction from here on.
func askThrough(env *textEnv, spy *questionSpy) {
	spy.Interaction = env.review.Interaction
	env.review.Interaction = spy
}

func modelQuestionRuns() []modelQuestionRun {
	return []modelQuestionRun{
		{"deploy", "parity-helper", func(t *testing.T, env *textEnv, spy *questionSpy) error {
			askThrough(env, spy)
			req := failureDeployRequest(t.TempDir())
			req.AgentModels = modelsWithout("parity-helper")
			// Deploy asks about the tiers of the agents it deploys, preset models or not. Preset
			// the other agents' tiers and drop the infrastructure agent, which shares
			// parity-helper's tier, so that only parity-helper can raise a model question.
			req.InfrastructureAgentIDs = nil
			req.TierModels = map[domain.Tier]string{"HIGH": parityModel, "MEDIUM": parityModel}
			_, err := env.svc.DeployNew(context.Background(), req)
			return err
		}},
		{"workflow update", "parity-runner", func(t *testing.T, env *textEnv, spy *questionSpy) error {
			ws := t.TempDir()
			deployWithoutWorkflows(t, env, ws)
			askThrough(env, spy)
			_, err := env.svc.UpdateWorkflows(context.Background(), addWorkflowRequest(ws))
			return err
		}},
	}
}

func askedForModel(spy *questionSpy) bool {
	return slices.Contains(spy.asked, domain.QTierModel) || slices.Contains(spy.asked, domain.QAgentModel)
}

func TestUnsupportedRuns_SkippedAgentWithoutModel_IsNotAskedAbout(t *testing.T) {
	for _, tc := range modelQuestionRuns() {
		t.Run(tc.name+" supported agent is asked about", func(t *testing.T) {
			env, spy := newTestUnsupportedEnv(t), &questionSpy{}

			// Only the questions matter here; the unanswered model may fail the run.
			_ = tc.run(t, env, spy)

			if !askedForModel(spy) {
				t.Errorf("questions asked = %v, want a model question", spy.asked)
			}
		})
		t.Run(tc.name+" unsupported agent", func(t *testing.T) {
			env, spy := newTestUnsupportedEnv(t), &questionSpy{}
			env.module.fail(t, moduleFault{Unsupported: []string{tc.agent}})

			err := tc.run(t, env, spy)

			if err != nil {
				t.Fatalf("run: %v", err)
			}
			if askedForModel(spy) {
				t.Errorf("questions asked = %v, want no model question", spy.asked)
			}
		})
	}
}
