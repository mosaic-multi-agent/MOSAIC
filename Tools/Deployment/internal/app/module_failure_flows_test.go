package app_test

// module_failure_flows_test.go defines the five deploy and update runs used to specify what a
// failed module request does, each over a workspace where it has files to write.

import (
	"context"
	"os"
	"testing"

	"mosaic-deploy/internal/app"
	"mosaic-deploy/internal/domain"
)

var failureAgents = []string{"orchestrator", "orchestrator-script", "parity-runner", "parity-checker", "parity-helper"}

type failureFlow struct {
	name string
	// methods are the module methods a run of this flow requests.
	methods []string
	prepare func(t *testing.T, e *textEnv) string
	run     func(ctx context.Context, e *textEnv, ws string, dryRun, confirmed bool) error
}

func failureModels() map[string]string {
	models := map[string]string{}
	for _, key := range failureAgents {
		models[key] = parityModel
	}
	return models
}

func failureDeployRequest(ws string) app.DeployRequest {
	req := textDeployRequest(ws, textHarnessID)
	req.UtilityAgentIDs = []string{"parity-helper"}
	req.InfrastructureAgentIDs = []string{"parity-checker"}
	req.HookIDs = []string{failureHookID}
	req.AgentModels = failureModels()
	return req
}

func emptyFailureWorkspace(t *testing.T, _ *textEnv) string { return t.TempDir() }

// handEditedAgents are edited in the outdated workspace. They include one that each flow
// processes before the agent it fails late, so that a backup is due before that failure.
var handEditedAgents = []string{"orchestrator", "parity-checker", "parity-runner"}

// outdatedWorkspace is a full deployment whose harness text is out of date and in which some
// agents were edited by hand, so that the next run has files to update and to back up.
func outdatedWorkspace(t *testing.T, e *textEnv) string {
	t.Helper()
	ws := t.TempDir()
	if _, err := e.svc.DeployNew(context.Background(), failureDeployRequest(ws)); err != nil {
		t.Fatalf("deploy the workspace: %v", err)
	}
	for _, key := range handEditedAgents {
		edited := textAgentPath(ws, key)
		data, err := os.ReadFile(edited)
		if err != nil {
			t.Fatalf("read deployed agent: %v", err)
		}
		if err := os.WriteFile(edited, append(data, []byte("\nedited by hand\n")...), 0o644); err != nil {
			t.Fatalf("edit deployed agent: %v", err)
		}
	}
	e.module.answer(t, bothRegions("1.1.0", "2.1.0"))
	return ws
}

func failureDeployFlow() failureFlow {
	return failureFlow{
		name:    "deploy",
		methods: []string{"tools", "frontmatter", "target_path", "hook_plan"},
		prepare: emptyFailureWorkspace,
		run: func(ctx context.Context, e *textEnv, ws string, dryRun, confirmed bool) error {
			req := failureDeployRequest(ws)
			req.DryRun, req.AutoConfirmPlan = dryRun, confirmed
			req.ConflictDefault = domain.DecisionBackupThenOverwrite
			_, err := e.svc.DeployNew(ctx, req)
			return err
		},
	}
}

func failureDeployAgentsFlow() failureFlow {
	return failureFlow{
		name:    "deploy agents",
		methods: []string{"tools", "frontmatter", "target_path"},
		prepare: outdatedWorkspace,
		run: func(ctx context.Context, e *textEnv, ws string, dryRun, confirmed bool) error {
			_, err := e.svc.DeployAgents(ctx, app.DeployAgentsRequest{
				HarnessID: textHarnessID, WorkspacePath: ws, Scope: domain.ScopeProject,
				SubagentIDs: []string{"parity-runner"}, UtilityAgentIDs: []string{"parity-helper"},
				InfrastructureAgentIDs: []string{"parity-checker"}, StandaloneAgentIDs: []string{},
				AgentModels: failureModels(), DryRun: dryRun, AutoConfirmPlan: confirmed,
				ConflictDefault: domain.DecisionBackupThenOverwrite,
			})
			return err
		},
	}
}

func failureDeployHooksFlow() failureFlow {
	return failureFlow{
		name:    "deploy hooks",
		methods: []string{"hook_plan", "target_path"},
		prepare: emptyFailureWorkspace,
		run: func(ctx context.Context, e *textEnv, ws string, dryRun, confirmed bool) error {
			_, err := e.svc.DeployHooks(ctx, app.DeployHooksRequest{
				HarnessID: textHarnessID, WorkspacePath: ws, Scope: domain.ScopeProject,
				HookIDs: []string{failureHookID}, DryRun: dryRun, AutoConfirmPlan: confirmed,
				ConflictDefault: domain.DecisionBackupThenOverwrite,
			})
			return err
		},
	}
}

func failureUpdateFlow() failureFlow {
	return failureFlow{
		name:    "update",
		methods: []string{"tools", "frontmatter", "target_path", "hook_plan"},
		prepare: outdatedWorkspace,
		run: func(ctx context.Context, e *textEnv, ws string, dryRun, confirmed bool) error {
			req := textUpdateRequest(ws)
			req.AgentModels = failureModels()
			req.DryRun, req.AutoConfirmPlan = dryRun, confirmed
			req.ConflictDefault = domain.DecisionBackupThenOverwrite
			_, err := e.svc.Update(ctx, req)
			return err
		},
	}
}

// failureWorkflowUpdateFlow drops every workflow, so the orchestrators are rewritten.
func failureWorkflowUpdateFlow() failureFlow {
	return failureFlow{
		name:    "workflow update",
		methods: []string{"tools", "frontmatter", "target_path"},
		prepare: outdatedWorkspace,
		run: func(ctx context.Context, e *textEnv, ws string, dryRun, confirmed bool) error {
			_, err := e.svc.UpdateWorkflows(ctx, app.WorkflowUpdateRequest{
				HarnessID: textHarnessID, WorkspacePath: ws, WorkflowIDs: []string{},
				ConflictDefault: domain.DecisionBackupThenOverwrite, DryRun: dryRun, AutoConfirmPlan: confirmed,
			})
			return err
		},
	}
}

func allFailureFlows() []failureFlow {
	return []failureFlow{
		failureDeployFlow(), failureDeployAgentsFlow(), failureDeployHooksFlow(),
		failureUpdateFlow(), failureWorkflowUpdateFlow(),
	}
}
