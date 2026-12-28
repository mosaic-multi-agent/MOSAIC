package app_test

// module_failure_render_promote_test.go specifies that a failed request of an external module
// stops render and promote with the module's message before anything is written.

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"testing"

	"mosaic-deploy/internal/app"
	"mosaic-deploy/internal/domain"
	"mosaic-deploy/internal/harness/registry"
)

var renderMethods = []string{"target_path", "tools", "frontmatter"}

// renderFailureRequest renders agent into ws, either to the harness's own path or to an
// explicit path whose folders do not exist yet.
func renderFailureRequest(ws, agent string, explicit bool) app.RenderAgentRequest {
	req := app.RenderAgentRequest{SourceAgentKey: agent, TargetHarnessID: textHarnessID, TargetModel: parityModel}
	if explicit {
		req.DestinationPath = filepath.Join(ws, "out", "deeper", agent+".md")
	} else {
		req.WorkspaceRoot = ws
	}
	return req
}

// assertRenderRejected runs a render with the fault set and requires that nothing was written
// and no result was returned. It returns the error.
func assertRenderRejected(t *testing.T, env *textEnv, ws string, req app.RenderAgentRequest, fault moduleFault) error {
	t.Helper()
	env.module.fail(t, fault)
	before := textTree(t, ws)

	res, err := env.svc.RenderAgent(context.Background(), req)

	assertTextTreeUnchanged(t, ws, before)
	if !reflect.DeepEqual(res, app.RenderAgentResult{}) {
		t.Errorf("result = %+v, want the zero result", res)
	}
	if err == nil {
		t.Fatalf("render succeeded, want the failure of a %s request", fault.Method)
	}
	return err
}

func TestModuleFailureRender_FailedRequest_WritesNothing(t *testing.T) {
	destinations := map[string]bool{"harness path": false, "explicit path": true}
	for name, explicit := range destinations {
		for _, agent := range []string{"parity-runner", "orchestrator"} {
			for _, method := range renderMethods {
				for _, mode := range []string{textError, textCrash} {
					t.Run(fmt.Sprintf("%s of %s on %s %s", name, agent, method, mode), func(t *testing.T) {
						env, ws := newTestFailureEnv(t), t.TempDir()

						err := assertRenderRejected(t, env, ws, renderFailureRequest(ws, agent, explicit),
							moduleFault{Method: method, Mode: mode})

						assertModuleFailed(t, err, method, mode)
					})
				}
			}
		}
	}
}

func TestModuleFailureRender_DryRunAndOverwrite_FailTheSameWay(t *testing.T) {
	for _, method := range renderMethods {
		t.Run(method+" dry run", func(t *testing.T) {
			env, ws := newTestFailureEnv(t), t.TempDir()
			req := renderFailureRequest(ws, "parity-runner", false)
			req.DryRun = true

			err := assertRenderRejected(t, env, ws, req, moduleFault{Method: method, Mode: textError})

			assertModuleFailed(t, err, method, textError)
		})
		t.Run(method+" over an existing file", func(t *testing.T) {
			env, ws := newTestFailureEnv(t), t.TempDir()
			trWrite(t, ws, "out/deeper/parity-runner.md", "kept as it is\n")
			req := renderFailureRequest(ws, "parity-runner", true)
			req.Overwrite = true

			err := assertRenderRejected(t, env, ws, req, moduleFault{Method: method, Mode: textError})

			assertModuleFailed(t, err, method, textError)
		})
	}
}

// The harness is asked about the agent also when the caller names the destination.
func TestModuleFailureRender_ExplicitDestination_WritesToTheGivenPath(t *testing.T) {
	env, ws := newTestFailureEnv(t), t.TempDir()
	env.module.clearDetail(t)
	req := renderFailureRequest(ws, "parity-runner", true)

	res, err := env.svc.RenderAgent(context.Background(), req)

	if err != nil {
		t.Fatalf("RenderAgent: %v", err)
	}
	if res.DestinationPath != req.DestinationPath {
		t.Errorf("DestinationPath = %q, want %q", res.DestinationPath, req.DestinationPath)
	}
	if res.DestinationResolvedBy != "explicit" {
		t.Errorf("DestinationResolvedBy = %q, want %q", res.DestinationResolvedBy, "explicit")
	}
	if _, err := os.Stat(req.DestinationPath); err != nil {
		t.Errorf("destination not written: %v", err)
	}
	if n := countRequests(env.module.dir, "target_path", ""); n == 0 {
		t.Error("no target_path request was sent")
	}
}

func TestModuleFailureRender_UnsupportedAgent_FailsForBothDestinationForms(t *testing.T) {
	for form, explicit := range map[string]bool{"harness path": false, "explicit path": true} {
		t.Run(form, func(t *testing.T) {
			env, ws := newTestFailureEnv(t), t.TempDir()

			err := assertRenderRejected(t, env, ws, renderFailureRequest(ws, "parity-runner", explicit),
				moduleFault{Method: "target_path", Mode: textUnsupported})

			if !errors.Is(err, domain.ErrArtifactUnsupported) {
				t.Errorf("error = %v, want one wrapping %v", err, domain.ErrArtifactUnsupported)
			}
		})
	}
}

// pathlessModule is a module of another tier that cannot place any artifact.
type pathlessModule struct{ domain.HarnessModule }

func (pathlessModule) TargetPath(domain.TargetPathRequest) (string, error) {
	return "", domain.ErrArtifactUnsupported
}

// Only an external module is asked about the agent when the caller names the destination.
func TestModuleFailureRender_ExplicitDestinationOnOtherHarness_DoesNotNeedATargetPath(t *testing.T) {
	module := newTestTextModule(t, bothRegions("1.0.0", "2.0.0"))
	reg := singleModuleRegistry{module: pathlessModule{rbModule(t, hClaude)}}
	env, ws := newTestTextEnvWithCatalog(t, module, reg, failureCatalog(t)), t.TempDir()
	req := renderFailureRequest(ws, "parity-runner", true)
	req.TargetHarnessID = hClaude

	res, err := env.svc.RenderAgent(context.Background(), req)

	if err != nil {
		t.Fatalf("RenderAgent: %v", err)
	}
	if res.DestinationResolvedBy != "explicit" {
		t.Errorf("DestinationResolvedBy = %q, want %q", res.DestinationResolvedBy, "explicit")
	}
	if _, err := os.Stat(req.DestinationPath); err != nil {
		t.Errorf("destination not written: %v", err)
	}
}

// promoteFailureEnv is a promote session: the external module as source harness, one catalog
// layer and a folder of three harness agent files.
type promoteFailureEnv struct {
	module textModule
	layers *plLayerSet
	spy    *batchSpy
	asked  *questionSpy
	svc    app.Service
	dir    string
}

var promoteFailureFiles = []string{"alpha.md", "beta.md", "gamma.md"}

// newTestPromoteFailureEnv wires the session. full agent files carry every optional field, so
// that only the selection and the categories are asked.
func newTestPromoteFailureEnv(t *testing.T, full bool) *promoteFailureEnv {
	t.Helper()
	module := newTestTextModule(t, bothRegions("1.0.0", "2.0.0"))
	discovered, err := registry.Discover(registry.Options{MosaicRoot: module.root, AllowExternal: true})
	if err != nil {
		t.Fatalf("Discover: %v", err)
	}
	mod, err := discovered.Resolve(textHarnessID)
	if err != nil {
		t.Fatalf("resolve %s: %v", textHarnessID, err)
	}
	t.Cleanup(func() { _ = mod.Close() })

	var srcs []batchSrc
	for _, file := range promoteFailureFiles {
		srcs = append(srcs, batchSrc{File: file, Full: full})
	}
	ls := newBatchLayers(t, "only")
	spy := batchSpyFor(t, ls, promoteFailureFiles...)
	spy.oneByID[domain.QPromoteCategory] = chosen("Audit")
	asked := &questionSpy{Interaction: spy}
	deps := ls.deps(t, asked)
	deps.Registry = textRegistry{discovered: discovered, builtin: rbModule(t, hClaude)}
	return &promoteFailureEnv{
		module: module, layers: ls, spy: spy, asked: asked,
		svc: app.New(deps), dir: writeBatchFolder(t, srcs...),
	}
}

// arm sets the fault, watching the catalog layer for writes made before a request.
func (e *promoteFailureEnv) arm(t *testing.T, fault moduleFault) map[string]string {
	t.Helper()
	root := e.layers.roots["only"]
	fault.Watch, fault.Baseline = root, workspaceDigest(root)
	e.module.fail(t, fault)
	e.asked.hasFailed = func() bool {
		return countRequests(e.module.dir, fault.Method, fault.Key) >= max(fault.Nth, 1)
	}
	return textTree(t, root)
}

// assertCatalogUntouched requires that nothing was written to the catalog, before or after
// the failure, and that no question followed it.
func (e *promoteFailureEnv) assertCatalogUntouched(t *testing.T, before map[string]string) {
	t.Helper()
	assertTextTreeUnchanged(t, e.layers.roots["only"], before)
	if late := readLines(e.module.dir, moduleChangeLog); len(late) != 0 {
		t.Errorf("the catalog had been changed before these requests: %v", late)
	}
	if len(e.asked.askedAfterFailure) != 0 {
		t.Errorf("questions asked after the failure: %v", e.asked.askedAfterFailure)
	}
}

func (e *promoteFailureEnv) promoteOne(dryRun bool) (app.PromoteResult, error) {
	return e.svc.Promote(context.Background(), app.PromoteRequest{
		FilePath: filepath.Join(e.dir, "alpha.md"), Category: "Audit",
		HarnessID: textHarnessID, DryRun: dryRun,
	})
}

func (e *promoteFailureEnv) promoteAll() (app.PromoteBatchResult, error) {
	return e.svc.PromoteBatch(context.Background(), app.PromoteBatchRequest{HarnessID: textHarnessID, AgentsDir: e.dir})
}

func TestModuleFailurePromote_SingleAgent_WritesNothing(t *testing.T) {
	for _, mode := range []string{textError, textCrash, textMalformed} {
		for suffix, dryRun := range map[string]bool{"": false, " dry run": true} {
			t.Run(mode+suffix, func(t *testing.T) {
				env := newTestPromoteFailureEnv(t, false)
				before := env.arm(t, moduleFault{Method: "frontmatter", Mode: mode})

				res, err := env.promoteOne(dryRun)

				env.assertCatalogUntouched(t, before)
				if !reflect.DeepEqual(res, app.PromoteResult{}) {
					t.Errorf("result = %+v, want the zero result", res)
				}
				assertModuleFailed(t, err, "frontmatter", mode)
			})
		}
	}
}

// assertBatchFails runs a batch of three agents with the fault set and requires that the
// whole batch fails and no agent is promoted.
func assertBatchFails(t *testing.T, fault moduleFault) {
	t.Helper()
	env := newTestPromoteFailureEnv(t, false)
	before := env.arm(t, fault)

	res, err := env.promoteAll()

	env.assertCatalogUntouched(t, before)
	if !reflect.DeepEqual(res, app.PromoteBatchResult{}) {
		t.Errorf("result = %+v, want the zero result", res)
	}
	assertModuleFailed(t, err, fault.Method, fault.Mode)
}

// batchFrontmatterRequests counts the frontmatter requests of a batch with a working module.
func batchFrontmatterRequests(t *testing.T) int {
	t.Helper()
	env := newTestPromoteFailureEnv(t, false)
	env.module.clearDetail(t)
	res, err := env.promoteAll()
	if err != nil {
		t.Fatalf("clean batch: %v", err)
	}
	for _, file := range promoteFailureFiles {
		requirePromoted(t, res, file)
	}
	n := countRequests(env.module.dir, "frontmatter", "")
	if n == 0 {
		t.Fatal("the clean batch sent no frontmatter request")
	}
	return n
}

func TestModuleFailurePromote_AnyRequestOfABatch_PromotesNothing(t *testing.T) {
	n := batchFrontmatterRequests(t)
	for nth := 1; nth <= n; nth++ {
		t.Run(fmt.Sprintf("request %d", nth), func(t *testing.T) {
			assertBatchFails(t, moduleFault{Method: "frontmatter", Nth: nth, Mode: textError})
		})
	}
}

func TestModuleFailurePromote_LaterAgentOfABatch_PromotesNothing(t *testing.T) {
	for _, key := range []string{"beta", "gamma"} {
		for _, mode := range []string{textError, textCrash, textMalformed} {
			t.Run(key+" "+mode, func(t *testing.T) {
				assertBatchFails(t, moduleFault{Method: "frontmatter", Key: key, Mode: mode})
			})
		}
	}
}

// The per-agent questions of one agent stay between its category question and the next one.
func TestModuleFailurePromote_HealthyBatchOfIncompleteAgents_KeepsTheQuestionOrder(t *testing.T) {
	env := newTestPromoteFailureEnv(t, false)
	env.asked.delegateText = true

	res, err := env.promoteAll()

	if err != nil {
		t.Fatalf("PromoteBatch: %v", err)
	}
	for _, file := range promoteFailureFiles {
		requirePromoted(t, res, file)
	}
	var got []string
	for _, ask := range env.spy.asks {
		if ask.ID != domain.QPromoteAgents { // the selection, whose subject is the folder
			got = append(got, fmt.Sprintf("%s %s", ask.ID, ask.Subject))
		}
	}
	want := []string{
		"promote-recommended-tier alpha", "promote-recommended-tier beta", "promote-recommended-tier gamma",
		"promote-category alpha", "promote-tier-rationale alpha", "promote-required-skills alpha",
		"promote-category beta", "promote-tier-rationale beta", "promote-required-skills beta",
		"promote-category gamma", "promote-tier-rationale gamma", "promote-required-skills gamma",
	}
	if !slices.Equal(got, want) {
		t.Errorf("questions = %q, want %q", got, want)
	}
}

func TestModuleFailurePromote_HealthyBatch_AsksCategoriesInAgentOrder(t *testing.T) {
	env := newTestPromoteFailureEnv(t, true)

	res, err := env.promoteAll()

	if err != nil {
		t.Fatalf("PromoteBatch: %v", err)
	}
	for _, file := range promoteFailureFiles {
		requirePromoted(t, res, file)
	}
	var subjects []string
	for _, ask := range env.spy.asked(domain.QPromoteCategory) {
		subjects = append(subjects, ask.Subject)
	}
	if want := []string{"alpha", "beta", "gamma"}; !slices.Equal(subjects, want) {
		t.Errorf("category questions = %v, want %v", subjects, want)
	}
}
