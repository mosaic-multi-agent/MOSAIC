package app_test

// external_stamp_test.go verifies that the tool_destinations entries of the configuration play
// no part in the tool settings stamp of an external harness, whose module never receives them.

import (
	"context"
	"testing"

	"mosaic-deploy/internal/app"
	"mosaic-deploy/internal/config"
	"mosaic-deploy/internal/domain"
)

// tdExtModule is tdModule on the external tier.
type tdExtModule struct{ tdModule }

func (m tdExtModule) Ref() domain.HarnessRef {
	ref := m.tdModule.Ref()
	ref.Tier = domain.TierExternal
	return ref
}

// tdTierRegistry is tdRegistry with the harness on the given tier.
func tdTierRegistry(spec domain.ToolSpec, tier domain.ProvisionTier) *stubRegistry {
	reg := tdRegistry(spec)
	module := reg.modules[tdHarnessID].(tdModule)
	switch tier {
	case domain.TierExternal:
		reg.modules[tdHarnessID] = tdExtModule{module}
	default:
		module.ref.Tier = tier
	}
	for i := range reg.list {
		reg.list[i].Tier = tier
	}
	return reg
}

// extDeploy, extUpdate and the other ext flows run tdEnv flows over an external harness.
func (e *tdEnv) extDeploy() *tdRun {
	e.t.Helper()
	deps, run := e.deps(tdTierRegistry(tdSpecAfter(), domain.TierExternal))
	_, run.err = app.New(deps).DeployNew(context.Background(), tdDeployRequest(e.ws))
	if run.err != nil {
		e.t.Fatalf("deploy: %v", run.err)
	}
	return run
}

func (e *tdEnv) extUpdate() *tdRun {
	e.t.Helper()
	deps, run := e.deps(tdTierRegistry(tdSpecAfter(), domain.TierExternal))
	_, run.err = app.New(deps).Update(context.Background(), tdUpdateRequest(e.ws))
	if run.err != nil {
		e.t.Fatalf("update: %v", run.err)
	}
	return run
}

func tdDeployRequest(ws string) app.DeployRequest {
	return app.DeployRequest{
		HarnessID: tdHarnessID, WorkspacePath: ws, Scope: domain.ScopeProject, AutoConfirmPlan: true,
		WorkflowIDs: []string{"quick-fix"}, UtilityAgentIDs: []string{}, InfrastructureAgentIDs: []string{},
		HookIDs: []string{}, AgentModels: tdModels(), SkipAll: tdSkip, ConflictDefault: domain.DecisionOverwrite,
	}
}

func tdUpdateRequest(ws string) app.UpdateRequest {
	return app.UpdateRequest{
		HarnessID: tdHarnessID, WorkspacePath: ws, AutoConfirmPlan: true, SkipAll: tdSkip,
		AgentModels: tdModels(), ConflictDefault: domain.DecisionOverwrite,
	}
}

// entryFiles are the places a tool_destinations entry can be configured in.
var entryFiles = []struct {
	name          string
	project, user bool
}{
	{"tool-config.yaml", true, false},
	{"user-config.yaml", false, true},
	{"both files", true, true},
}

// setEntries configures one tool_destinations entry per harness id in the chosen files,
// replacing earlier ones.
func (e *tdEnv) setEntries(project, user bool, m domain.ToolMapping, ids ...string) {
	entries := config.ToolDestinationsByHarness{}
	for _, id := range ids {
		entries[id] = []domain.ToolMapping{m}
	}
	e.tool.cfg.ToolDestinations, e.user.cfg.ToolDestinations = nil, nil
	if project {
		e.tool.cfg.ToolDestinations = entries
	}
	if user {
		e.user.cfg.ToolDestinations = entries
	}
}

// externalStamp is the stamp of the harness without any tool_destinations.
func externalStamp(t *testing.T) string {
	t.Helper()
	return tcStamp(t, tdHarnessID, tdSpecAfter(), nil)
}

func TestExternalStamp_DeployWithEntries_WritesTheStampWithoutThem(t *testing.T) {
	for _, files := range entryFiles {
		t.Run(files.name, func(t *testing.T) {
			env := newTdEnv(t)
			env.setEntries(files.project, files.user, tdMain("web", "fetch"), tdHarnessID)

			env.extDeploy()

			if got, want := tdStampOf(env.written()), externalStamp(t); got != want {
				t.Errorf("stamp = %q, want %q", got, want)
			}
		})
	}
}

func TestExternalStamp_UpdateAfterEntriesAreAddedChangedOrRemoved_LeavesTheAgentUnchanged(t *testing.T) {
	for _, files := range entryFiles {
		t.Run(files.name, func(t *testing.T) {
			env := newTdEnv(t)
			env.extDeploy()
			deployed := env.written()
			steps := []struct {
				name string
				set  func()
			}{
				{"added", func() { env.setEntries(files.project, files.user, tdMain("web", "fetch"), tdHarnessID) }},
				{"changed", func() { env.setEntries(files.project, files.user, tdMain("web", "browse"), tdHarnessID) }},
				{"removed", func() { env.setEntries(false, false, domain.ToolMapping{}) }},
			}

			for _, step := range steps {
				step.set()

				run := env.extUpdate()

				it := run.requireAction(t, domain.ActionUnchanged)
				if reasonWithPrefix(it, tdReasonStamp) != "" || env.written() != deployed {
					t.Errorf("entries %s: the agent changed (%s)", step.name, reasonText(it))
				}
			}
		})
	}
}

func TestExternalStamp_EveryFlow_HandsTheStampWithoutEntriesToThePlanner(t *testing.T) {
	for _, flow := range warningFlows() {
		if !flow.plans {
			continue
		}
		t.Run(flow.name, func(t *testing.T) {
			env := newTdEnv(t)
			flow.prepare(env, domain.TierExternal)
			env.setEntries(true, true, tdMain("web", "fetch"), tdHarnessID)

			run := flow.run(env, domain.TierExternal)

			if len(run.planner.inputs) == 0 {
				t.Fatal("the flow built no plan")
			}
			for _, in := range run.planner.inputs {
				if want := externalStamp(t); in.ToolMappingsVersion != want {
					t.Errorf("plan input stamp = %q, want %q", in.ToolMappingsVersion, want)
				}
			}
		})
	}
}

func TestExternalStamp_RenderedAgent_CarriesTheStampWithoutEntries(t *testing.T) {
	env := newTdEnv(t)
	env.setEntries(true, true, tdMain("web", "fetch"), tdHarnessID)

	rendered := renderAgentFile(t, env, domain.TierExternal)

	if got, want := tdStampOf(rendered), externalStamp(t); got != want {
		t.Errorf("rendered stamp = %q, want %q", got, want)
	}
}

func TestExternalStamp_TransformToAnExternalHarness_WritesTheStampWithoutEntries(t *testing.T) {
	r := newTestExternalTransform(t, hOpen)
	entries := config.ToolDestinationsByHarness{hOpen: {tdMain("web", "fetch")}}
	r.deps.UserConfig.(*spyUserConfig).cfg.ToolDestinations = entries
	r.deps.ToolConfig.(*stubToolConfig).cfg.ToolDestinations = entries
	want := tcStamp(t, hOpen, r.module(hOpen).Descriptor().Tools, nil)

	r.mustRun(r.request())

	if got := tdStampOf(r.read(r.dest("subagent"))); got != want {
		t.Errorf("transformed stamp = %q, want %q", got, want)
	}
}

// newTestExternalTransform is a Claude Code to OpenCode transform whose harnesses of
// externalIDs are on the external tier.
func newTestExternalTransform(t *testing.T, externalIDs ...string) *trRun {
	t.Helper()
	r, _ := trFollowRun(t)
	reg := r.deps.Registry.(*stubRegistry)
	for _, id := range externalIDs {
		reg.modules[id] = &faultingModule{HarnessModule: reg.modules[id], counts: map[string]int{}}
	}
	return r
}
