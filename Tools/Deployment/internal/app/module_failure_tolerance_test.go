package app_test

// module_failure_tolerance_test.go specifies that a module which is not external keeps its
// partial results when single items fail.

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

	"mosaic-deploy/internal/app"
	"mosaic-deploy/internal/domain"
)

var errSingleItem = errors.New("single item failed")

// oneItemFailingModule is a built-in module that fails one method for one agent.
type oneItemFailingModule struct {
	domain.HarnessModule
	method, agent string
}

func (m oneItemFailingModule) Tools(req domain.ToolRequest) (domain.ToolResult, error) {
	if m.method == "tools" && req.AgentKey == m.agent {
		return domain.ToolResult{}, errSingleItem
	}
	return m.HarnessModule.Tools(req)
}

func (m oneItemFailingModule) Frontmatter(req domain.FrontmatterRequest) (domain.FrontmatterPlan, error) {
	if m.method == "frontmatter" && req.AgentKey == m.agent {
		return domain.FrontmatterPlan{}, errSingleItem
	}
	return m.HarnessModule.Frontmatter(req)
}

func (m oneItemFailingModule) TargetPath(req domain.TargetPathRequest) (string, error) {
	if m.method == "target_path" && req.Key == m.agent {
		return "", errSingleItem
	}
	return m.HarnessModule.TargetPath(req)
}

func (m oneItemFailingModule) HookPlan(req domain.HookPlanRequest) (domain.HookPlan, error) {
	if m.method == "hook_plan" {
		return domain.HookPlan{}, errSingleItem
	}
	return m.HarnessModule.HookPlan(req)
}

func TestModuleFailureTolerance_BuiltinHarnessFailsHooksOrOrchestratorPath_HookRunsStillSucceed(t *testing.T) {
	cases := map[string]oneItemFailingModule{
		"deploy hooks on hook_plan":   {method: "hook_plan"},
		"deploy hooks on target_path": {method: "target_path", agent: "orchestrator"},
	}
	for name, failing := range cases {
		t.Run(name, func(t *testing.T) {
			module := newTestTextModule(t, bothRegions("1.0.0", "2.0.0"))
			writeTempFile(t, module.dir, textRequestLog, nil)
			failing.HarnessModule = rbModule(t, hClaude)
			env := newTestTextEnvWithCatalog(t, module, singleModuleRegistry{module: failing}, failureCatalog(t))

			_, err := env.svc.DeployHooks(context.Background(), app.DeployHooksRequest{
				HarnessID: hClaude, WorkspacePath: t.TempDir(), Scope: domain.ScopeProject,
				HookIDs: []string{failureHookID}, AutoConfirmPlan: true,
			})

			if err != nil {
				t.Fatalf("DeployHooks: %v", err)
			}
		})
	}
}

func TestModuleFailureTolerance_BuiltinHarnessSingleItemFails_DeploysTheRest(t *testing.T) {
	for _, method := range []string{"tools", "frontmatter"} {
		t.Run(method, func(t *testing.T) {
			module := newTestTextModule(t, bothRegions("1.0.0", "2.0.0"))
			// The planner spy of the session reads the module log, which stays empty here.
			writeTempFile(t, module.dir, textRequestLog, nil)
			builtin := oneItemFailingModule{HarnessModule: rbModule(t, hClaude), method: method, agent: "parity-checker"}
			env := newTestTextEnvOver(t, module, singleModuleRegistry{module: builtin})
			req := textDeployRequest(t.TempDir(), hClaude)
			req.InfrastructureAgentIDs = []string{"parity-checker"}
			req.AgentModels = failureModels()

			summary, err := env.svc.DeployNew(context.Background(), req)

			if err != nil {
				t.Fatalf("DeployNew: %v", err)
			}
			deployed := filepath.Join(req.WorkspacePath, ".claude", "agents", "parity-runner.md")
			if _, ok := textTree(t, req.WorkspacePath)[filepath.Join(".claude", "agents", "parity-runner.md")]; !ok {
				t.Errorf("%s was not deployed", deployed)
			}
			failed := false
			for _, action := range summary.Actions {
				failed = failed || (action.Ref.Key == "parity-checker" && action.Taken == domain.TakenFailed)
			}
			if !failed {
				t.Errorf("no failed action for parity-checker: %+v", summary.Actions)
			}
		})
	}
}
