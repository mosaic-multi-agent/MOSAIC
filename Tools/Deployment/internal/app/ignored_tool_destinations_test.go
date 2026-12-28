package app_test

// ignored_tool_destinations_test.go verifies the one warning per run that tool_destinations
// entries for an external harness are ignored, in the flows that work on a single harness.

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"mosaic-deploy/internal/app"
	"mosaic-deploy/internal/domain"
)

// warningFlow is one flow of a tdEnv; prepare brings the workspace to the state it needs.
type warningFlow struct {
	name string
	// plans reports whether the flow builds a plan.
	plans   bool
	prepare func(e *tdEnv, tier domain.ProvisionTier)
	run     func(e *tdEnv, tier domain.ProvisionTier) *tdRun
}

func noPreparation(*tdEnv, domain.ProvisionTier) {}

func deployedBefore(e *tdEnv, tier domain.ProvisionTier) {
	e.runFlow(tier, func(s app.Service) error {
		_, err := s.DeployNew(context.Background(), tdDeployRequest(e.ws))
		return err
	})
}

// runFlow runs call against a service over the harness of the given tier.
func (e *tdEnv) runFlow(tier domain.ProvisionTier, call func(app.Service) error) *tdRun {
	e.t.Helper()
	deps, run := e.deps(tdTierRegistry(tdSpecAfter(), tier))
	if run.err = call(app.New(deps)); run.err != nil {
		e.t.Fatalf("run: %v", run.err)
	}
	return run
}

func flowOf(name string, plans bool, prepare func(*tdEnv, domain.ProvisionTier),
	call func(e *tdEnv, s app.Service) error) warningFlow {
	return warningFlow{name: name, plans: plans, prepare: prepare,
		run: func(e *tdEnv, tier domain.ProvisionTier) *tdRun {
			return e.runFlow(tier, func(s app.Service) error { return call(e, s) })
		}}
}

func warningFlows() []warningFlow {
	ctx := context.Background()
	return []warningFlow{
		flowOf("deploy", true, noPreparation, func(e *tdEnv, s app.Service) error {
			_, err := s.DeployNew(ctx, tdDeployRequest(e.ws))
			return err
		}),
		flowOf("deploy dry run", true, noPreparation, func(e *tdEnv, s app.Service) error {
			req := tdDeployRequest(e.ws)
			req.DryRun = true
			_, err := s.DeployNew(ctx, req)
			return err
		}),
		flowOf("deploy agents", true, noPreparation, func(e *tdEnv, s app.Service) error {
			_, err := s.DeployAgents(ctx, app.DeployAgentsRequest{
				HarnessID: tdHarnessID, WorkspacePath: e.ws, Scope: domain.ScopeProject, AutoConfirmPlan: true,
				SubagentIDs: []string{tdAgentKey}, UtilityAgentIDs: []string{}, StandaloneAgentIDs: []string{},
				InfrastructureAgentIDs: []string{}, AgentModels: tdModels(), SkipAll: tdSkip,
			})
			return err
		}),
		flowOf("deploy hooks", true, noPreparation, func(e *tdEnv, s app.Service) error {
			_, err := s.DeployHooks(ctx, app.DeployHooksRequest{
				HarnessID: tdHarnessID, WorkspacePath: e.ws, Scope: domain.ScopeProject,
				HookIDs: []string{minimalHookBundle.Key}, AutoConfirmPlan: true, SkipAll: tdSkip,
				ConflictDefault: domain.DecisionOverwrite,
			})
			return err
		}),
		flowOf("update with nothing to change", true, deployedBefore, func(e *tdEnv, s app.Service) error {
			_, err := s.Update(ctx, tdUpdateRequest(e.ws))
			return err
		}),
		flowOf("workflow update", true, deployedBefore, func(e *tdEnv, s app.Service) error {
			_, err := s.UpdateWorkflows(ctx, app.WorkflowUpdateRequest{
				HarnessID: tdHarnessID, WorkspacePath: e.ws, WorkflowIDs: []string{"quick-fix"},
				AutoConfirmPlan: true, SkipAll: tdSkip, ConflictDefault: domain.DecisionOverwrite,
			})
			return err
		}),
		flowOf("render", false, noPreparation, func(e *tdEnv, s app.Service) error {
			dir := e.t.TempDir()
			_, err := s.RenderAgent(ctx, app.RenderAgentRequest{
				SourcePath:      writeRenderSourceFile(e.t, dir, "render-test-subagent.md", minimalGenericSubagentBytes()),
				DestinationPath: filepath.Join(dir, "out.md"), TargetHarnessID: tdHarnessID, TargetModel: "model-a",
			})
			return err
		}),
	}
}

// renderAgentFile renders the minimal generic subagent and returns the written file.
func renderAgentFile(t *testing.T, env *tdEnv, tier domain.ProvisionTier) string {
	t.Helper()
	dir := t.TempDir()
	src := writeRenderSourceFile(t, dir, "render-test-subagent.md", minimalGenericSubagentBytes())
	dest := filepath.Join(dir, "out.md")
	env.runFlow(tier, func(s app.Service) error {
		_, err := s.RenderAgent(context.Background(), app.RenderAgentRequest{
			SourcePath: src, TargetHarnessID: tdHarnessID, DestinationPath: dest, TargetModel: "model-a",
		})
		return err
	})
	b, err := os.ReadFile(dest)
	if err != nil {
		t.Fatalf("read rendered agent: %v", err)
	}
	return string(b)
}

// destinationWarnings returns the notices that speak of tool_destinations.
func destinationWarnings(notices []domain.Notice) []domain.Notice {
	var out []domain.Notice
	for _, n := range notices {
		if strings.Contains(n.Title+" "+n.Message, "tool_destinations") {
			out = append(out, n)
		}
	}
	return out
}

// requireOneIgnoredWarning requires exactly one warning about ignored entries that names every word of
// named and none of unnamed.
func requireOneIgnoredWarning(t *testing.T, notices []domain.Notice, named []string, unnamed ...string) {
	t.Helper()
	got := destinationWarnings(notices)
	if len(got) != 1 {
		t.Fatalf("tool_destinations warnings = %+v, want exactly one", got)
	}
	if got[0].Level != domain.NoticeWarning {
		t.Errorf("Level = %v, want a warning", got[0].Level)
	}
	for _, word := range append([]string{"ignored", "module"}, named...) {
		if !strings.Contains(got[0].Message, word) {
			t.Errorf("message %q does not mention %q", got[0].Message, word)
		}
	}
	for _, word := range unnamed {
		if strings.Contains(got[0].Message, word) {
			t.Errorf("message %q mentions %q", got[0].Message, word)
		}
	}
}

func TestIgnoredDestinations_EveryFlowWithEntries_WarnsExactlyOnce(t *testing.T) {
	for _, flow := range warningFlows() {
		t.Run(flow.name, func(t *testing.T) {
			env := newTdEnv(t)
			flow.prepare(env, domain.TierExternal)
			env.setEntries(true, true, tdMain("web", "fetch"), tdHarnessID)

			run := flow.run(env, domain.TierExternal)

			requireOneIgnoredWarning(t, run.review.Stub.Notices(),
				[]string{"tool-config.yaml", "user-config.yaml", tdHarnessID})
		})
	}
}

func TestIgnoredDestinations_EntriesInOneFile_NamesOnlyThatFile(t *testing.T) {
	for _, tc := range []struct {
		name          string
		project, user bool
		named, absent string
	}{
		{"project config", true, false, "tool-config.yaml", "user-config.yaml"},
		{"user config", false, true, "user-config.yaml", "tool-config.yaml"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			env := newTdEnv(t)
			env.setEntries(tc.project, tc.user, tdMain("web", "fetch"), tdHarnessID)

			run := env.extDeploy()

			requireOneIgnoredWarning(t, run.review.Stub.Notices(), []string{tc.named, tdHarnessID}, tc.absent)
		})
	}
}

func TestIgnoredDestinations_EachRunOfASession_WarnsAgain(t *testing.T) {
	env := newTdEnv(t)
	env.setEntries(false, true, tdMain("web", "fetch"), tdHarnessID)
	deps, run := env.deps(tdTierRegistry(tdSpecAfter(), domain.TierExternal))
	svc := app.New(deps)

	for i := range 2 {
		if _, err := svc.DeployNew(context.Background(), tdDeployRequest(env.ws)); err != nil {
			t.Fatalf("run %d: %v", i+1, err)
		}
	}

	if got := destinationWarnings(run.review.Stub.Notices()); len(got) != 2 {
		t.Errorf("warnings over two runs = %+v, want one each", got)
	}
}

// reviewOrder records how many warnings had been shown when the plan review began.
type reviewOrder struct {
	*tuReview
	atReview []int
}

func (r *reviewOrder) Review(ctx context.Context, p domain.Plan) (domain.ConfirmAnswer, error) {
	r.atReview = append(r.atReview, len(destinationWarnings(r.Stub.Notices())))
	return r.tuReview.Review(ctx, p)
}

func TestIgnoredDestinations_RunWithPlanReview_WarnsBeforeTheReview(t *testing.T) {
	env := newTdEnv(t)
	env.setEntries(true, false, tdMain("web", "fetch"), tdHarnessID)
	deps, run := env.deps(tdTierRegistry(tdSpecAfter(), domain.TierExternal))
	order := &reviewOrder{tuReview: run.review}
	deps.Interaction = order
	req := tdDeployRequest(env.ws)
	req.AutoConfirmPlan = false

	if _, err := app.New(deps).DeployNew(context.Background(), req); err != nil {
		t.Fatalf("DeployNew: %v", err)
	}

	if len(order.atReview) == 0 || order.atReview[0] != 1 {
		t.Errorf("warnings shown when the review began = %v, want 1", order.atReview)
	}
}

func TestIgnoredDestinations_NoEntriesForAnExternalHarnessOfTheRun_DoesNotWarn(t *testing.T) {
	for _, tc := range []struct {
		name string
		tier domain.ProvisionTier
		ids  []string
	}{
		{"no entries", domain.TierExternal, nil},
		{"entries for other harnesses only", domain.TierExternal, []string{"claude-code", "opencode"}},
		{"built-in harness", domain.TierBuiltin, []string{tdHarnessID}},
		{"descriptor-only harness", domain.TierDescriptor, []string{tdHarnessID}},
	} {
		for _, flow := range warningFlows() {
			t.Run(tc.name+"/"+flow.name, func(t *testing.T) {
				env := newTdEnv(t)
				flow.prepare(env, tc.tier)
				env.setEntries(true, true, tdMain("web", "fetch"), tc.ids...)

				run := flow.run(env, tc.tier)

				if got := destinationWarnings(run.review.Stub.Notices()); len(got) != 0 {
					t.Errorf("warnings = %+v, want none", got)
				}
			})
		}
	}
}
