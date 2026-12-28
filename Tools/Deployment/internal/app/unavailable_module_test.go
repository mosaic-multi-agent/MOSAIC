package app_test

// A run naming an unknown harness id fails before any question or write and names every
// unavailable module; the harness questions list those modules. The registry is real and the
// module is not allowed, so no process is started.

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"mosaic-deploy/internal/app"
	"mosaic-deploy/internal/app/interactiontest"
	"mosaic-deploy/internal/domain"
	"mosaic-deploy/internal/harness/registry"
)

const gatedModuleFolder = "gated-module"

// countingInteraction counts the questions asked and keeps the choice questions.
type countingInteraction struct {
	domain.Interaction
	asked   int
	choices []domain.ChoiceQuestion
}

func (c *countingInteraction) SelectOne(_ context.Context, q domain.ChoiceQuestion) (domain.ChoiceAnswer, error) {
	c.asked++
	c.choices = append(c.choices, q)
	return domain.ChoiceAnswer{Status: domain.Cancelled}, nil
}

func (c *countingInteraction) SelectMany(ctx context.Context, q domain.ChoiceQuestion) (domain.MultiChoiceAnswer, error) {
	c.asked++
	return c.Interaction.SelectMany(ctx, q)
}

func (c *countingInteraction) AskText(ctx context.Context, q domain.TextQuestion) (domain.TextAnswer, error) {
	c.asked++
	return c.Interaction.AskText(ctx, q)
}

func (c *countingInteraction) Confirm(ctx context.Context, q domain.Question) (domain.ConfirmAnswer, error) {
	c.asked++
	return c.Interaction.Confirm(ctx, q)
}

func (c *countingInteraction) Review(ctx context.Context, p domain.Plan) (domain.ConfirmAnswer, error) {
	c.asked++
	return c.Interaction.Review(ctx, p)
}

type gatedModuleEnv struct {
	svc       app.Service
	spy       *countingInteraction
	workspace string
	source    string // an existing agent file
	builtinID string
}

func newGatedModuleEnv(t *testing.T) gatedModuleEnv {
	t.Helper()
	deps, workspace := newBaseDeps(t, interactiontest.NewBuilder().Build())
	root := t.TempDir()
	dir := filepath.Join(root, "MosaicDeploy", "harnesses", gatedModuleFolder)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	execName := "harness-exec"
	if runtime.GOOS == "windows" {
		execName += ".bat"
	}
	if err := os.WriteFile(filepath.Join(dir, execName), []byte("exit 1\n"), 0o755); err != nil {
		t.Fatalf("write executable: %v", err)
	}
	builtinID := "gated-env-" + filepath.Base(t.TempDir())
	registry.Register(builtinID, func(registry.BuiltinOptions) (domain.HarnessModule, error) {
		return &appTestModule{desc: &domain.HarnessDescriptor{ID: builtinID}}, nil
	})
	reg, err := registry.Discover(registry.Options{MosaicRoot: root})
	if err != nil {
		t.Fatalf("Discover: %v", err)
	}
	spy := &countingInteraction{Interaction: deps.Interaction}
	deps.Registry, deps.Interaction = reg, spy
	source := filepath.Join(t.TempDir(), "some-agent.md")
	if err := os.WriteFile(source, []byte("---\nname: some-agent\n---\nbody\n"), 0o644); err != nil {
		t.Fatalf("write source: %v", err)
	}
	return gatedModuleEnv{svc: app.New(deps), spy: spy, workspace: workspace, source: source, builtinID: builtinID}
}

func unknownHarnessRuns() map[string]func(context.Context, gatedModuleEnv, string) error {
	return map[string]func(context.Context, gatedModuleEnv, string) error{
		"deploy": func(ctx context.Context, e gatedModuleEnv, id string) error {
			_, err := e.svc.DeployNew(ctx, newDeployRequest(e.workspace, id, nil))
			return err
		},
		"deploy agents": func(ctx context.Context, e gatedModuleEnv, id string) error {
			_, err := e.svc.DeployAgents(ctx, app.DeployAgentsRequest{HarnessID: id, WorkspacePath: e.workspace})
			return err
		},
		"deploy hooks": func(ctx context.Context, e gatedModuleEnv, id string) error {
			_, err := e.svc.DeployHooks(ctx, app.DeployHooksRequest{HarnessID: id, WorkspacePath: e.workspace})
			return err
		},
		"update": func(ctx context.Context, e gatedModuleEnv, id string) error {
			_, err := e.svc.Update(ctx, app.UpdateRequest{HarnessID: id, WorkspacePath: e.workspace})
			return err
		},
		"update workflows": func(ctx context.Context, e gatedModuleEnv, id string) error {
			_, err := e.svc.UpdateWorkflows(ctx, app.WorkflowUpdateRequest{HarnessID: id, WorkspacePath: e.workspace})
			return err
		},
		"transform source": func(ctx context.Context, e gatedModuleEnv, id string) error {
			_, err := e.svc.TransformHarness(ctx, app.TransformHarnessRequest{
				SourceHarnessID: id, TargetHarnessID: e.builtinID, Workspace: e.workspace})
			return err
		},
		"transform target": func(ctx context.Context, e gatedModuleEnv, id string) error {
			_, err := e.svc.TransformHarness(ctx, app.TransformHarnessRequest{
				SourceHarnessID: e.builtinID, TargetHarnessID: id, Workspace: e.workspace})
			return err
		},
		"render": func(ctx context.Context, e gatedModuleEnv, id string) error {
			_, err := e.svc.RenderAgent(ctx, app.RenderAgentRequest{
				SourcePath: e.source, TargetHarnessID: id, DestinationPath: filepath.Join(e.workspace, "out.md")})
			return err
		},
		"promote": func(ctx context.Context, e gatedModuleEnv, id string) error {
			_, err := e.svc.Promote(ctx, app.PromoteRequest{FilePath: e.source, HarnessID: id})
			return err
		},
		"promote batch": func(ctx context.Context, e gatedModuleEnv, id string) error {
			_, err := e.svc.PromoteBatch(ctx, app.PromoteBatchRequest{HarnessID: id, AgentsDir: filepath.Dir(e.source)})
			return err
		},
		"injection check": func(_ context.Context, e gatedModuleEnv, id string) error {
			return e.svc.CheckHarnessInjections(id)
		},
	}
}

func TestUnknownHarnessRun_FailsNamingUnavailableModulesBeforeAnyWrite(t *testing.T) {
	for name, run := range unknownHarnessRuns() {
		t.Run(name, func(t *testing.T) {
			env := newGatedModuleEnv(t)

			err := run(context.Background(), env, "no-such-harness")

			var notFound *registry.HarnessNotFoundError
			if !errors.As(err, &notFound) {
				t.Fatalf("error = %v, want one wrapping *registry.HarnessNotFoundError", err)
			}
			for _, want := range []string{"no-such-harness", gatedModuleFolder, "--allow-external"} {
				if !strings.Contains(err.Error(), want) {
					t.Errorf("error %q does not contain %q", err, want)
				}
			}
			if env.spy.asked != 0 {
				t.Errorf("%d question(s) asked, want none", env.spy.asked)
			}
			if entries, readErr := os.ReadDir(env.workspace); readErr != nil || len(entries) != 0 {
				t.Errorf("workspace = %v (err %v), want untouched", entries, readErr)
			}
		})
	}
}

func requireDisabledModuleOption(t *testing.T, spy *countingInteraction, id domain.QuestionID) {
	t.Helper()
	for _, q := range spy.choices {
		if q.ID != id {
			continue
		}
		for _, opt := range q.Options {
			if opt.Label == gatedModuleFolder {
				if opt.ID != "" || !opt.Disabled || !strings.Contains(opt.DisabledReason, "--allow-external") {
					t.Errorf("option = %+v, want disabled, without id, with its reason", opt)
				}
				return
			}
		}
		t.Fatalf("question %q does not list the unavailable module: %+v", id, q.Options)
	}
	t.Fatalf("question %q was not asked", id)
}

func TestHarnessQuestion_ListsUnavailableModulesDisabled(t *testing.T) {
	env := newGatedModuleEnv(t)

	_, _ = env.svc.DeployNew(context.Background(), app.DeployRequest{WorkspacePath: env.workspace})

	requireDisabledModuleOption(t, env.spy, domain.QHarness)
}

func TestTargetHarnessQuestion_ListsUnavailableModulesDisabled(t *testing.T) {
	env := newGatedModuleEnv(t)

	_, _ = env.svc.TransformHarness(context.Background(), app.TransformHarnessRequest{
		SourceHarnessID: env.builtinID, Workspace: env.workspace})

	requireDisabledModuleOption(t, env.spy, domain.QTransformTargetHarness)
}
