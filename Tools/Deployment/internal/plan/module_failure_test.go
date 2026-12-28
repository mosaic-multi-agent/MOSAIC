package plan_test

// module_failure_test.go specifies that planning stops on a failed request of an external
// module, and that other modules keep their tolerance of single failed items.

import (
	"context"
	"errors"
	"testing"

	"mosaic-deploy/internal/domain"
	"mosaic-deploy/internal/plan"
)

var errModuleRequest = errors.New(`harness module request failed: MODULE_FAILURE_MARKER`)

// failingExternalModule is an external module that fails one method, for one subject when set,
// and keeps that failure for the run as the real client does.
type failingExternalModule struct {
	*fakeModule
	method, subject string
	failure         error
}

func (m *failingExternalModule) LoadHarnessText() error { return nil }
func (m *failingExternalModule) RunFailure() error      { return m.failure }

func (m *failingExternalModule) check(method, subject string) error {
	if method == m.method && (m.subject == "" || m.subject == subject) {
		m.failure = errModuleRequest
		return errModuleRequest
	}
	return nil
}

func newTestFailingExternalModule(method, subject string) *failingExternalModule {
	m := &failingExternalModule{fakeModule: newFakeModule(), method: method, subject: subject}
	m.ref.Tier = domain.TierExternal
	base := newFakeModule()
	m.TargetPathFn = func(req domain.TargetPathRequest) (string, error) {
		if err := m.check("target_path", req.Key); err != nil {
			return "", err
		}
		return base.TargetPath(req)
	}
	m.ToolsFn = func(req domain.ToolRequest) (domain.ToolResult, error) {
		if err := m.check("tools", req.AgentKey); err != nil {
			return domain.ToolResult{}, err
		}
		return base.Tools(req)
	}
	m.HookPlanFn = func(req domain.HookPlanRequest) (domain.HookPlan, error) {
		if err := m.check("hook_plan", req.Bundle.Key); err != nil {
			return domain.HookPlan{}, err
		}
		return base.HookPlan(req)
	}
	return m
}

func buildWithHook(module domain.HarnessModule) (domain.Plan, error) {
	first, last := makeAgent("test-agent", "1.0"), makeAgent("z-agent", "1.0")
	cat := &fakeCatalog{
		orchestrator: makeOrchestrator(),
		workers:      []domain.Agent{first, last},
		workflows:    []domain.Workflow{makeWorkflow("test-wf", first.Key, last.Key)},
		hooks:        []domain.HookBundle{{Key: "test-hook", Version: "1.0"}},
	}
	model := domain.ModelSelection{ModelID: "m", Origin: domain.OriginHarnessList}
	return plan.New().Build(context.Background(), plan.Input{
		Catalog:       cat,
		Module:        module,
		Mode:          domain.ModeDeployWorkspace,
		WorkspacePath: "/fake/workspace",
		Scope:         domain.ScopeProject,
		GOOS:          "linux",
		Manifest:      absentSnapshot(),
		WorkflowIDs:   []string{"test-wf"},
		HookIDs:       []string{"test-hook"},
		Models:        map[string]domain.ModelSelection{first.Key: model, last.Key: model, "orchestrator": model},
	})
}

func TestBuild_ExternalModuleRequestFails_ReturnsFailureAndNoPlan(t *testing.T) {
	cases := []struct{ name, method, subject string }{
		{"target path", "target_path", ""},
		{"target path of the last agent", "target_path", "z-agent"},
		{"tools", "tools", ""},
		{"tools of the last agent", "tools", "z-agent"},
		{"hook plan", "hook_plan", ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			p, err := buildWithHook(newTestFailingExternalModule(tc.method, tc.subject))

			if !errors.Is(err, errModuleRequest) {
				t.Errorf("Build error = %v, want one wrapping the module's failure", err)
			}
			if len(p.Items) != 0 {
				t.Errorf("Build returned a plan with %d items, want none", len(p.Items))
			}
		})
	}
}

func TestBuild_NonExternalModuleFailsSingleItems_StillPlansTheRest(t *testing.T) {
	cases := []struct{ method, subject string }{
		{"tools", "z-agent"},
		{"hook_plan", "test-hook"},
	}
	for _, tc := range cases {
		t.Run(tc.method, func(t *testing.T) {
			failing := newTestFailingExternalModule(tc.method, tc.subject)
			failing.ref.Tier = domain.TierDescriptor
			// Only the embedded stub is passed, so the module reports no run failure.
			p, err := buildWithHook(failing.fakeModule)

			if err != nil {
				t.Fatalf("Build: %v", err)
			}
			if len(p.Items) == 0 {
				t.Error("Build returned an empty plan, want the unaffected items")
			}
		})
	}
}
