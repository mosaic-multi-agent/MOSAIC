package app_test

// harness_text_env_test.go wires a service over the tool-local parity catalog with the real
// planner, executor and manifest store, a registry that discovers the scripted external module
// and one built-in harness, and the helpers that observe a run.

import (
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"

	"mosaic-common/docformat"
	"mosaic-deploy/internal/app"
	"mosaic-deploy/internal/app/interactiontest"
	"mosaic-deploy/internal/catalog"
	"mosaic-deploy/internal/deploy"
	"mosaic-deploy/internal/domain"
	"mosaic-deploy/internal/harness/registry"
	"mosaic-deploy/internal/manifest"
	"mosaic-deploy/internal/plan"
	"mosaic-deploy/internal/todo"
)

// textAgents are the deployed agents whose sources carry the harness regions.
var textAgents = []string{"orchestrator", "orchestrator-script", "parity-runner"}

var textOrchestrators = []string{"orchestrator", "orchestrator-script"}

// textRegistry serves the built-in Claude Code module next to the discovered modules.
type textRegistry struct {
	discovered registry.Registry
	builtin    domain.HarnessModule
}

func (r textRegistry) List() []domain.HarnessRef {
	return append([]domain.HarnessRef{r.builtin.Ref()}, r.discovered.List()...)
}

func (r textRegistry) Resolve(id string) (domain.HarnessModule, error) {
	if id == r.builtin.Ref().ID {
		return r.builtin, nil
	}
	return r.discovered.Resolve(id)
}

// textPlannerSpy records how many injections requests the module had received when planning began.
type textPlannerSpy struct {
	t         *testing.T
	module    textModule
	inner     plan.Planner
	atPlanner []int
}

func (p *textPlannerSpy) Build(ctx context.Context, in plan.Input) (domain.Plan, error) {
	p.atPlanner = append(p.atPlanner, p.module.injectionRequests(p.t))
	return p.inner.Build(ctx, in)
}

// textReviewSpy counts the plan reviews shown.
type textReviewSpy struct {
	domain.Interaction
	reviews int
}

func (s *textReviewSpy) Review(context.Context, domain.Plan) (domain.ConfirmAnswer, error) {
	s.reviews++
	return domain.ConfirmAnswer{Status: domain.Cancelled}, nil
}

// textEnv is one session: a service and the module it talks to.
type textEnv struct {
	module  textModule
	svc     app.Service
	planner *textPlannerSpy
	review  *textReviewSpy
}

// newTestTextEnv wires a session over a registry that discovered the module.
func newTestTextEnv(t *testing.T, reply textReply) *textEnv {
	t.Helper()
	module := newTestTextModule(t, reply)
	discovered, err := registry.Discover(registry.Options{MosaicRoot: module.root, AllowExternal: true})
	if err != nil {
		t.Fatalf("Discover: %v", err)
	}
	mod, err := discovered.Resolve(textHarnessID)
	if err != nil {
		t.Fatalf("resolve %s: %v (%+v)", textHarnessID, err, discovered.List())
	}
	t.Cleanup(func() { _ = mod.Close() })
	return newTestTextEnvOver(t, module, textRegistry{discovered: discovered, builtin: rbModule(t, hClaude)})
}

// newTestTextEnvOver is newTestTextEnv over the given registry.
func newTestTextEnvOver(t *testing.T, module textModule, reg registry.Registry) *textEnv {
	t.Helper()
	root, err := filepath.Abs(filepath.Join("testdata", "parity", "catalog"))
	if err != nil {
		t.Fatalf("resolve catalog root: %v", err)
	}
	return newTestTextEnvWithCatalog(t, module, reg, root)
}

// newTestTextEnvWithCatalog is newTestTextEnvOver over the catalog at root.
func newTestTextEnvWithCatalog(t *testing.T, module textModule, reg registry.Registry, root string) *textEnv {
	t.Helper()
	cat, err := catalog.Load(t.TempDir(), root)
	if err != nil {
		t.Fatalf("load catalog: %v", err)
	}
	review := &textReviewSpy{Interaction: interactiontest.NewBuilder().Build()}
	deps, _ := newBaseDeps(t, interactiontest.NewBuilder().Build())
	planner := &textPlannerSpy{t: t, module: module, inner: plan.New()}
	deps.Interaction = review
	deps.Catalog = cat
	deps.Registry = reg
	deps.Planner = planner
	deps.Manifest = manifest.NewStore()
	deps.Todo = todo.NewCollector()
	deps.Executor = deploy.NewExecutor(deps.Manifest, deps.Logger, deps.Todo)
	deps.ProtocolLoader = catalog.FileProtocolLoader{}
	deps.BundleLoader = catalog.FileBundleLoader{}
	return &textEnv{module: module, svc: app.New(deps), planner: planner, review: review}
}

func textModels() map[string]string {
	models := map[string]string{}
	for _, key := range textAgents {
		models[key] = parityModel
	}
	return models
}

func textDeployRequest(ws, harnessID string) app.DeployRequest {
	return app.DeployRequest{
		HarnessID:              harnessID,
		WorkspacePath:          ws,
		Scope:                  domain.ScopeProject,
		WorkflowIDs:            []string{"parity-flow"},
		UtilityAgentIDs:        []string{},
		InfrastructureAgentIDs: []string{},
		HookIDs:                []string{},
		AgentModels:            textModels(),
		AutoConfirmPlan:        true,
	}
}

// deploy deploys to a fresh workspace and returns it.
func (e *textEnv) deploy(t *testing.T) string {
	t.Helper()
	ws := t.TempDir()
	if _, err := e.svc.DeployNew(context.Background(), textDeployRequest(ws, textHarnessID)); err != nil {
		t.Fatalf("DeployNew: %v", err)
	}
	return ws
}

func textUpdateRequest(ws string) app.UpdateRequest {
	return app.UpdateRequest{
		HarnessID:       textHarnessID,
		WorkspacePath:   ws,
		AgentModels:     textModels(),
		SkipAll:         map[domain.QuestionID]bool{domain.QTierModel: true, domain.QAgentModel: true},
		AutoConfirmPlan: true,
	}
}

// update updates ws and returns the sorted keys of the agents the run reports as changed.
func (e *textEnv) update(t *testing.T, ws string) []string {
	t.Helper()
	summary, err := e.svc.Update(context.Background(), textUpdateRequest(ws))
	if err != nil {
		t.Fatalf("Update: %v", err)
	}
	changed := []string{}
	for _, action := range summary.Actions {
		if action.Ref.Kind != domain.ArtifactAgent {
			continue
		}
		if action.Taken != domain.TakenUnchanged && action.Taken != domain.TakenSkipped {
			changed = append(changed, action.Ref.Key)
		}
	}
	sort.Strings(changed)
	return changed
}

func textAgentPath(ws, key string) string {
	return filepath.Join(ws, ".text", "agents", key+".md")
}

// assertTextRegion checks text and version tag of one region of a deployed file. A zero region
// means that the region must be empty and untagged.
func assertTextRegion(t *testing.T, path, name string, want textRegion) {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read deployed file: %v", err)
	}
	doc, err := docformat.Parse(data)
	if err != nil {
		t.Fatalf("parse %s: %v", path, err)
	}
	region, ok := doc.Body().Deployed(name)
	if !ok {
		t.Fatalf("%s: region %s absent", filepath.Base(path), name)
	}
	if got := strings.TrimSpace(string(region.Content())); got != want.Content {
		t.Errorf("%s: %s text = %q, want %q", filepath.Base(path), name, got, want.Content)
	}
	if got := region.Version(); got != want.Version {
		t.Errorf("%s: %s version = %q, want %q", filepath.Base(path), name, got, want.Version)
	}
}

// assertDeployedText checks every deployed agent of ws against the regions of reply.
func assertDeployedText(t *testing.T, ws string, reply textReply) {
	t.Helper()
	for _, key := range textAgents {
		assertTextRegion(t, textAgentPath(ws, key), docformat.HarnessRegionName,
			reply.Regions[docformat.HarnessRegionName])
	}
	for _, key := range textOrchestrators {
		assertTextRegion(t, textAgentPath(ws, key), docformat.OrchestratorHarnessRegionName,
			reply.Regions[docformat.OrchestratorHarnessRegionName])
	}
}

func assertChangedAgents(t *testing.T, got []string, want ...string) {
	t.Helper()
	want = append([]string{}, want...)
	sort.Strings(want)
	if !reflect.DeepEqual(got, want) {
		t.Errorf("agents reported as changed = %v, want %v", got, want)
	}
}

// textTree maps every file and folder under root to its content.
func textTree(t *testing.T, root string) map[string]string {
	t.Helper()
	out := map[string]string{}
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil || path == root {
			return err
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		if d.IsDir() {
			out[rel] = "<dir>"
			return nil
		}
		data, err := os.ReadFile(path)
		out[rel] = string(data)
		return err
	})
	if err != nil {
		t.Fatalf("snapshot %s: %v", root, err)
	}
	return out
}

func assertTextTreeUnchanged(t *testing.T, root string, before map[string]string) {
	t.Helper()
	after := textTree(t, root)
	for path, content := range after {
		if old, ok := before[path]; !ok {
			t.Errorf("%s was created", path)
		} else if old != content {
			t.Errorf("%s was changed", path)
		}
	}
	for path := range before {
		if _, ok := after[path]; !ok {
			t.Errorf("%s was removed", path)
		}
	}
}
