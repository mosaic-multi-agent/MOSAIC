package plan_test

// unsupported_artifact_test.go specifies which artifacts an external module does not support,
// and that planning leaves them out and names them.

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"testing"

	"mosaic-deploy/internal/domain"
	"mosaic-deploy/internal/plan"
)

// unsupportedModule is an external module that does not support chosen artifacts. It answers as
// the real client does.
type unsupportedModule struct {
	*fakeModule
	// paths maps "kind key file" or "kind key" to the TargetPath error.
	paths map[string]error
	// hooks maps a bundle key to the reason of its unsupported plan.
	hooks map[string]string
}

func (m *unsupportedModule) LoadHarnessText() error { return nil }
func (m *unsupportedModule) RunFailure() error      { return nil }

func (m *unsupportedModule) TargetPath(req domain.TargetPathRequest) (string, error) {
	for _, k := range []string{
		fmt.Sprintf("%s %s %s", req.Kind, req.Key, req.FileName),
		fmt.Sprintf("%s %s", req.Kind, req.Key),
	} {
		if err, ok := m.paths[k]; ok {
			return "", err
		}
	}
	if req.Kind == domain.ArtifactSkill {
		return "skills/" + req.Key + "/" + req.FileName, nil
	}
	return m.fakeModule.TargetPath(req)
}

func (m *unsupportedModule) HookPlan(req domain.HookPlanRequest) (domain.HookPlan, error) {
	if reason, ok := m.hooks[req.Bundle.Key]; ok {
		return domain.HookPlan{Supported: false, Reason: reason}, nil
	}
	return m.fakeModule.HookPlan(req)
}

func unsupportedErr(reason string) error { return &domain.ArtifactUnsupportedError{Reason: reason} }

func newTestUnsupportedModule(paths map[string]error, hooks map[string]string) *unsupportedModule {
	return &unsupportedModule{fakeModule: newFakeModule(), paths: paths, hooks: hooks}
}

func twoFileSkill(key string) domain.Skill {
	s := makeSkill(key, "1.0")
	s.Files = []string{"SKILL.md", "sub/ref.md"}
	return s
}

func mixedSet() plan.ArtifactSet {
	return plan.ArtifactSet{
		Agents: []domain.Agent{makeAgent("a-one", "1.0"), makeAgent("a-two", "1.0"), makeAgent("a-three", "1.0")},
		Skills: []domain.Skill{twoFileSkill("s-one"), twoFileSkill("s-two")},
		Hooks:  []domain.HookBundle{makeHookBundle("h-one", "1.0"), makeHookBundle("h-two", "1.0")},
	}
}

// mixedModule does not support the middle agent, one file of the first skill and the first hook.
func mixedModule() *unsupportedModule {
	return newTestUnsupportedModule(map[string]error{
		"agent a-two":            unsupportedErr("no such agents"),
		"skill s-one sub/ref.md": unsupportedErr("no nested files"),
	}, map[string]string{"h-one": "no hooks"})
}

func ref(kind domain.ArtifactKind, key string) domain.ArtifactRef {
	return domain.ArtifactRef{Kind: kind, Key: key}
}

func setKeys(set plan.ArtifactSet) []string {
	var keys []string
	for _, a := range set.Agents {
		keys = append(keys, a.Key)
	}
	for _, s := range set.Skills {
		keys = append(keys, s.Key)
	}
	for _, h := range set.Hooks {
		keys = append(keys, h.Key)
	}
	return keys
}

func TestSupportedArtifacts_ExternalModule_SplitsOffUnsupportedArtifactsInOrder(t *testing.T) {
	got, skipped, err := plan.SupportedArtifacts(mixedSet(), mixedModule(), domain.ScopeProject, "linux")

	if err != nil {
		t.Fatalf("SupportedArtifacts: %v", err)
	}
	if want := []string{"a-one", "a-three", "s-two", "h-two"}; !reflect.DeepEqual(setKeys(got), want) {
		t.Errorf("supported = %v, want %v", setKeys(got), want)
	}
	want := []domain.UnsupportedArtifact{
		{Ref: ref(domain.ArtifactAgent, "a-two"), Reason: "no such agents"},
		{Ref: ref(domain.ArtifactSkill, "s-one"), Reason: "no nested files"},
		{Ref: ref(domain.ArtifactHook, "h-one"), Reason: "no hooks"},
	}
	if !reflect.DeepEqual(skipped, want) {
		t.Errorf("unsupported = %+v, want %+v", skipped, want)
	}
}

func TestSupportedArtifacts_Reason(t *testing.T) {
	cases := []struct {
		name, want string
		err        error
	}{
		{"wrapped error carries the reason", "why", fmt.Errorf("request: %w", unsupportedErr("why"))},
		{"plain sentinel gives no reason", "", fmt.Errorf("%w: agent", domain.ErrArtifactUnsupported)},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			module := newTestUnsupportedModule(map[string]error{"agent a-one": tc.err}, nil)
			set := plan.ArtifactSet{Agents: []domain.Agent{makeAgent("a-one", "1.0")}}

			_, skipped, err := plan.SupportedArtifacts(set, module, domain.ScopeProject, "linux")

			if err != nil {
				t.Fatalf("SupportedArtifacts: %v", err)
			}
			if len(skipped) != 1 || skipped[0].Reason != tc.want {
				t.Errorf("unsupported = %+v, want one entry with reason %q", skipped, tc.want)
			}
		})
	}
}

func TestSupportedArtifacts_SkillWithSeveralUnsupportedFiles_TakesTheFirstReason(t *testing.T) {
	module := newTestUnsupportedModule(map[string]error{
		"skill s-one SKILL.md":   unsupportedErr("first"),
		"skill s-one sub/ref.md": unsupportedErr("second"),
	}, nil)
	set := plan.ArtifactSet{Skills: []domain.Skill{twoFileSkill("s-one")}}

	_, skipped, err := plan.SupportedArtifacts(set, module, domain.ScopeProject, "linux")

	if err != nil {
		t.Fatalf("SupportedArtifacts: %v", err)
	}
	want := []domain.UnsupportedArtifact{{Ref: ref(domain.ArtifactSkill, "s-one"), Reason: "first"}}
	if !reflect.DeepEqual(skipped, want) {
		t.Errorf("unsupported = %+v, want %+v", skipped, want)
	}
}

func TestSupportedArtifacts_EverythingSupported_ReturnsNilList(t *testing.T) {
	set := mixedSet()

	got, skipped, err := plan.SupportedArtifacts(set, newTestUnsupportedModule(nil, nil), domain.ScopeProject, "linux")

	if err != nil {
		t.Fatalf("SupportedArtifacts: %v", err)
	}
	if !reflect.DeepEqual(setKeys(got), setKeys(set)) || skipped != nil {
		t.Errorf("supported = %v, unsupported = %+v; want the whole set and nil", setKeys(got), skipped)
	}
}

func TestSupportedArtifacts_OtherModule_ReturnsSetUnchangedWithoutAsking(t *testing.T) {
	module := newFakeModule()
	module.ref.Tier = domain.TierExternal
	module.TargetPathFn = func(domain.TargetPathRequest) (string, error) {
		t.Error("TargetPath was called")
		return "", domain.ErrArtifactUnsupported
	}
	module.HookPlanFn = func(domain.HookPlanRequest) (domain.HookPlan, error) {
		t.Error("HookPlan was called")
		return domain.HookPlan{}, nil
	}
	set := mixedSet()

	got, skipped, err := plan.SupportedArtifacts(set, module, domain.ScopeProject, "linux")

	if err != nil || skipped != nil {
		t.Fatalf("unsupported = %+v, err = %v; want nil and nil", skipped, err)
	}
	if !reflect.DeepEqual(got, set) {
		t.Errorf("set changed: %v", setKeys(got))
	}
}

func TestSupportedArtifacts_OtherFailure_IsReturned(t *testing.T) {
	failure := errors.New("request failed")
	module := newTestUnsupportedModule(map[string]error{"agent a-three": failure}, nil)

	_, _, err := plan.SupportedArtifacts(mixedSet(), module, domain.ScopeProject, "linux")

	if !errors.Is(err, failure) {
		t.Errorf("err = %v, want one wrapping %v", err, failure)
	}
}

func TestEnumerateTargetPaths_ExternalModule_OmitsUnsupportedArtifacts(t *testing.T) {
	paths, err := plan.EnumerateTargetPaths(mixedSet(), mixedModule(), domain.ScopeProject, "linux")

	if err != nil {
		t.Fatalf("EnumerateTargetPaths: %v", err)
	}
	var got []string
	for _, p := range paths {
		got = append(got, p.TargetPath)
	}
	want := []string{"agents/a-one.md", "agents/a-three.md",
		"skills/s-two/SKILL.md", "skills/s-two/sub/ref.md", "hooks/h-two"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("paths = %v, want %v", got, want)
	}
}

// buildMixed plans a workflow of the given workers, their skills and two hooks.
func buildMixed(t *testing.T, module domain.HarnessModule, workers, skills, hooks []string) domain.Plan {
	t.Helper()
	cat := &fakeCatalog{orchestrator: makeOrchestrator()}
	model := domain.ModelSelection{ModelID: "m", Origin: domain.OriginHarnessList}
	models := map[string]domain.ModelSelection{"orchestrator": model}
	for i, key := range workers {
		agent := makeAgent(key, "1.0")
		if i == 0 {
			agent.RequiredSkills = skills
		}
		cat.workers = append(cat.workers, agent)
		models[key] = model
	}
	for _, key := range skills {
		cat.skills = append(cat.skills, twoFileSkill(key))
	}
	for _, key := range hooks {
		cat.hooks = append(cat.hooks, makeHookBundle(key, "1.0"))
	}
	cat.workflows = []domain.Workflow{makeWorkflow("test-wf", workers...)}

	built, err := plan.New().Build(context.Background(), plan.Input{
		Catalog:       cat,
		Module:        module,
		Mode:          domain.ModeDeployWorkspace,
		WorkspacePath: "/fake/workspace",
		Scope:         domain.ScopeProject,
		GOOS:          "linux",
		Manifest:      absentSnapshot(),
		WorkflowIDs:   []string{"test-wf"},
		HookIDs:       hooks,
		Models:        models,
	})
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	return built
}

type plannedItem struct {
	ref  domain.ArtifactRef
	path string
}

func plannedItems(p domain.Plan) []plannedItem {
	var out []plannedItem
	for _, item := range p.Items {
		out = append(out, plannedItem{item.Ref, item.TargetPath})
	}
	return out
}

func TestBuild_UnsupportedArtifacts_AreNamedAndTheRestIsPlannedAsWithoutThem(t *testing.T) {
	without := buildMixed(t, newTestUnsupportedModule(nil, nil),
		[]string{"a-one", "a-three"}, []string{"s-two"}, []string{"h-two"})

	got := buildMixed(t, mixedModule(),
		[]string{"a-one", "a-two", "a-three"}, []string{"s-one", "s-two"}, []string{"h-one", "h-two"})

	if !reflect.DeepEqual(plannedItems(got), plannedItems(without)) {
		t.Errorf("items = %v, want %v", plannedItems(got), plannedItems(without))
	}
	want := []domain.UnsupportedArtifact{
		{Ref: ref(domain.ArtifactAgent, "a-two"), Reason: "no such agents"},
		{Ref: ref(domain.ArtifactSkill, "s-one"), Reason: "no nested files"},
		{Ref: ref(domain.ArtifactHook, "h-one"), Reason: "no hooks"},
	}
	if !reflect.DeepEqual(got.UnsupportedArtifacts, want) {
		t.Errorf("UnsupportedArtifacts = %+v, want %+v", got.UnsupportedArtifacts, want)
	}
}

func TestBuild_UnsupportedAgent_HasNoToolRequestAndNoGap(t *testing.T) {
	module := mixedModule()
	module.ToolsFn = func(req domain.ToolRequest) (domain.ToolResult, error) {
		if req.AgentKey == "a-two" {
			t.Error("tools were requested for the unsupported agent")
		}
		return domain.ToolResult{}, nil
	}

	got := buildMixed(t, module, []string{"a-one", "a-two"}, nil, nil)

	for _, gap := range got.Gaps {
		if gap.Subject == "a-two" || gap.Owner == "a-two" {
			t.Errorf("unsupported agent reported as a gap: %+v", gap)
		}
	}
}

func TestBuild_EverythingSupported_HasNilUnsupportedArtifacts(t *testing.T) {
	got := buildMixed(t, newTestUnsupportedModule(nil, nil), []string{"a-one"}, nil, nil)

	if got.UnsupportedArtifacts != nil {
		t.Errorf("UnsupportedArtifacts = %+v, want nil", got.UnsupportedArtifacts)
	}
}
