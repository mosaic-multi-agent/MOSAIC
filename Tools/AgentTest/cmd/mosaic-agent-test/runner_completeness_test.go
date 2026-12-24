package main

// Integration coverage for the runner's provision-request completeness
// obligation (the request runner.setup builds must carry the interceptor
// subcommand and the resolved interpreter), driven end to end through this
// binary's own wiring seam (Deps.RunnerDeps, already proven field-faithful
// by wiring_test.go) and a real harness adapter — never the runner package's
// own stub.
//
// internal/runner's own tests (setup_test.go) prove the runner *populates*
// ProvisionRequest.InterceptorArgs and InterpreterCmd from Deps. These tests
// prove what a real harness adapter *does* with what the runner hands it:
// the registered hook argv a harness would actually invoke begins with the
// interceptor subcommand rather than falling through to the CLI frontend,
// and the resolved interpreter displaces the logger bundle's published
// placeholder in the generated configuration document. This is composition
// root territory rather than internal/runner's, because internal/runner may
// name no harness (AC13.9) — proving the fields reach a real adapter's
// generated output requires importing one, and this package is the one
// place a concrete adapter may be imported outside internal/harness itself.
//
// Every assertion below runs from inside the launcher callback: teardown
// (which removes everything Provision installed, via Deprovision) runs
// after Launch returns and before runner.Run itself returns, so a generated
// document can only be inspected from inside that callback — the same
// constraint internal/runner's own setup_test.go documents and follows.

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"mosaic-agent-test/internal/domain"
	"mosaic-agent-test/internal/fixtures"
	"mosaic-agent-test/internal/harness/claudecode"
	"mosaic-agent-test/internal/harness/opencodev2"
	"mosaic-agent-test/internal/preflight"
	"mosaic-agent-test/internal/runner"
	"mosaic-agent-test/internal/sideeffects"
	"mosaic-agent-test/internal/workspace"
)

// capturingLauncher is a domain.SubjectLauncher double whose Launch delegates
// to fn, letting a test inspect the sandbox setup has already populated
// before teardown removes it — the same pattern internal/runner's own tests
// use, reimplemented here since that package's unexported test helpers are
// not reachable from this one.
type capturingLauncher struct {
	fn func(ctx context.Context, plan domain.SpawnPlan) (domain.SubjectResult, error)
}

func (l capturingLauncher) Launch(ctx context.Context, plan domain.SpawnPlan) (domain.SubjectResult, error) {
	return l.fn(ctx, plan)
}

// realAdapterRunnerDeps wires a runner.Deps against a real harness adapter
// through this binary's own Deps.RunnerDeps seam, so these tests exercise
// exactly the projection production uses rather than a hand-assembled
// runner.Deps that happens to resemble it.
func realAdapterRunnerDeps(t *testing.T, adapter domain.HarnessAdapter, interpreterCmd string) runner.Deps {
	t.Helper()

	fixtureRoot := t.TempDir()
	resolver, err := fixtures.NewResolver(fixtureRoot)
	if err != nil {
		t.Fatalf("fixtures.NewResolver(%q): %v", fixtureRoot, err)
	}

	bundle := HarnessBundle{
		Adapter:        adapter,
		Decoder:        fakeDecoder,
		Launcher:       fakeLauncher{},
		Environment:    domain.EnvironmentReport{},
		InterpreterCmd: interpreterCmd,
	}

	d := Deps{
		HarnessFactory: fakeHarnessFactory{},
		Fixtures:       resolver,
		Effects:        sideeffects.NewApplier(resolver),
		Cost:           fakeCostProvider{},
		Clock:          fakeClock{},
		SelfPath:       "/abs/path/to/mosaic-agent-test",
	}

	ws := workspace.NewManager(t.TempDir(), d.Clock)
	return d.RunnerDeps(ws, fakeProgressSink{}, bundle)
}

// minimalRunnerRequest builds the smallest runner.Request a real adapter can
// provision and spawn a plan for.
func minimalRunnerRequest(testID string) runner.Request {
	return runner.Request{
		Key: domain.RunKey{RunID: "run-" + testID, TestName: testID, RunNumber: 1},
		Test: preflight.ResolvedTest{
			Definition: domain.TestDefinition{
				Name:  testID,
				Layer: domain.LayerSubagent,
				Subject: domain.SubjectUnderTest{
					Identity:       "researcher",
					DefinitionPath: "researcher.md",
					OpeningMessage: "start",
				},
			},
			// A real adapter refuses a subject with no selected model.
			Models:   domain.ModelSelection{Subject: "anthropic/claude-sonnet-4-5"},
			Registry: domain.StubRegistry{TestID: testID},
		},
	}
}

// definedSubjectAdapter is the real claudecode adapter with the subject's
// definition deployed into the sandbox during provisioning, as the launch
// reads it from there. Embedding keeps every other method of the adapter.
type definedSubjectAdapter struct {
	*claudecode.Adapter
	definitionPath string
}

// newTestDefinedSubjectAdapter builds the adapter for the subject of req.
func newTestDefinedSubjectAdapter(req runner.Request) definedSubjectAdapter {
	return definedSubjectAdapter{
		Adapter:        claudecode.New(claudecode.Options{}),
		definitionPath: req.Test.Definition.Subject.DefinitionPath,
	}
}

func (a definedSubjectAdapter) Provision(ctx context.Context, req domain.ProvisionRequest) (domain.Provisioning, error) {
	prov, err := a.Adapter.Provision(ctx, req)
	if err != nil {
		return prov, err
	}
	definition := "---\nname: researcher\ndescription: test subject\ntools: Read\n---\n\nBody.\n"
	path := filepath.Join(req.Sandbox.SubjectDir, filepath.FromSlash(a.definitionPath))
	return prov, os.WriteFile(path, []byte(definition), 0o644)
}

// claudecodeFixtureBundleDir resolves the claudecode adapter package's own
// test fixture bundle, whose "claude-code" variant registers a PreToolUse
// entry invoking the published interpreter placeholder ("python3") — the
// exact document the interpreter-substitution test needs to observe
// displacement against.
func claudecodeFixtureBundleDir(t *testing.T) string {
	t.Helper()
	abs, err := filepath.Abs(filepath.Join("..", "..", "testdata", "claudecode", "fixture-bundle"))
	if err != nil {
		t.Fatalf("resolving claudecode fixture bundle dir: %v", err)
	}
	return abs
}

// TestRun_ClaudeCodeRegisteredHookArgvBeginsWithInterceptorSubcommand
// asserts that, once the runner's provision request is complete, the
// claudecode adapter's generated settings.json registers the interceptor
// with an argv beginning with domain.InterceptorSubcommand — the harness
// invokes that command and, per selectFrontend's own routing rule, must
// reach the interceptor rather than falling through to the CLI frontend.
func TestRun_ClaudeCodeRegisteredHookArgvBeginsWithInterceptorSubcommand(t *testing.T) {
	req := minimalRunnerRequest("claudecode-argv-routing")
	deps := realAdapterRunnerDeps(t, newTestDefinedSubjectAdapter(req), "")

	deps.Launcher = capturingLauncher{fn: func(ctx context.Context, plan domain.SpawnPlan) (domain.SubjectResult, error) {
		raw, err := os.ReadFile(filepath.Join(plan.WorkingDir, claudecode.SettingsRelPath))
		if err != nil {
			t.Errorf("reading generated settings.json: %v", err)
			return domain.SubjectResult{Disposition: domain.DispositionCompleted}, nil
		}
		settings, err := claudecode.ParseFragment(string(raw))
		if err != nil {
			t.Errorf("parsing generated settings.json: %v", err)
			return domain.SubjectResult{Disposition: domain.DispositionCompleted}, nil
		}

		entries := settings.Hooks["PreToolUse"]
		if len(entries) == 0 || len(entries[0].Hooks) == 0 {
			t.Errorf("generated settings.json has no PreToolUse entry; want the interceptor's own registration, got hooks=%+v", settings.Hooks)
			return domain.SubjectResult{Disposition: domain.DispositionCompleted}, nil
		}
		args := entries[0].Hooks[0].Args
		if len(args) == 0 || args[0] != domain.InterceptorSubcommand {
			t.Errorf("registered interceptor hook Args = %v, want it to begin with %q so the harness routes to the interceptor rather than falling through to the CLI frontend", args, domain.InterceptorSubcommand)
		}
		return domain.SubjectResult{Disposition: domain.DispositionCompleted}, nil
	}}

	if _, err := runner.Run(context.Background(), deps, req, nil); err != nil {
		t.Fatalf("runner.Run returned unexpected error: %v", err)
	}
}

// TestRun_OpenCodeV2RegisteredHookArgvBeginsWithInterceptorSubcommand is
// claudecode's sibling test above, driven against the opencode-v2 adapter's
// generated plugin instead of a settings document.
func TestRun_OpenCodeV2RegisteredHookArgvBeginsWithInterceptorSubcommand(t *testing.T) {
	deps := realAdapterRunnerDeps(t, opencodev2.New(opencodev2.Options{}), "")
	req := minimalRunnerRequest("opencode-v2-argv-routing")

	deps.Launcher = capturingLauncher{fn: func(ctx context.Context, plan domain.SpawnPlan) (domain.SubjectResult, error) {
		done := domain.SubjectResult{Disposition: domain.DispositionCompleted}
		path := filepath.Join(plan.WorkingDir, filepath.FromSlash(opencodev2.PluginsRelDir), opencodev2.PluginFileName)
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Errorf("reading generated interceptor plugin: %v", err)
			return done, nil
		}

		subcommand, err := json.Marshal(domain.InterceptorSubcommand)
		if err != nil {
			t.Errorf("encoding the subcommand: %v", err)
			return done, nil
		}
		first := strings.Index(string(raw), string(subcommand))
		added := strings.Index(string(raw), `"--control-dir"`)
		if first < 0 || added < 0 || first > added {
			t.Errorf("generated plugin must pass %s ahead of the added flags so the harness routes to the interceptor; got:\n%s", subcommand, raw)
		}
		return done, nil
	}}

	if _, err := runner.Run(context.Background(), deps, req, nil); err != nil {
		t.Fatalf("runner.Run returned unexpected error: %v", err)
	}
}

// TestRun_ClaudeCodeProvisionedSettingsUseTheResolvedInterpreterNotThePublishedPlaceholder
// asserts that once the runner's provision request carries the resolved
// interpreter, the claudecode adapter's generated settings.json names it in
// place of the logger bundle's published placeholder ("python3") — the
// document the logger hooks actually run under.
func TestRun_ClaudeCodeProvisionedSettingsUseTheResolvedInterpreterNotThePublishedPlaceholder(t *testing.T) {
	const resolvedInterpreter = "py"
	req := minimalRunnerRequest("claudecode-interpreter-substitution")
	deps := realAdapterRunnerDeps(t, newTestDefinedSubjectAdapter(req), resolvedInterpreter)
	deps.LoggerBundleDir = claudecodeFixtureBundleDir(t)

	deps.Launcher = capturingLauncher{fn: func(ctx context.Context, plan domain.SpawnPlan) (domain.SubjectResult, error) {
		raw, err := os.ReadFile(filepath.Join(plan.WorkingDir, claudecode.SettingsRelPath))
		if err != nil {
			t.Errorf("reading generated settings.json: %v", err)
			return domain.SubjectResult{Disposition: domain.DispositionCompleted}, nil
		}

		if strings.Contains(string(raw), claudecode.PublishedInterpreter) {
			t.Errorf("generated settings.json still references the bundle's published interpreter placeholder %q; want it displaced by the resolved interpreter %q:\n%s", claudecode.PublishedInterpreter, resolvedInterpreter, raw)
		}

		settings, err := claudecode.ParseFragment(string(raw))
		if err != nil {
			t.Errorf("parsing generated settings.json: %v", err)
			return domain.SubjectResult{Disposition: domain.DispositionCompleted}, nil
		}
		// Compose orders rewriting contributions (the interceptor) before
		// observational ones (the bundle) within an event key, so the
		// bundle's own PreToolUse entry is the second block.
		entries := settings.Hooks["PreToolUse"]
		if len(entries) < 2 || len(entries[1].Hooks) == 0 {
			t.Errorf("generated settings.json does not have the bundle's PreToolUse entry after the interceptor's own; got hooks=%+v", settings.Hooks)
			return domain.SubjectResult{Disposition: domain.DispositionCompleted}, nil
		}
		if got := entries[1].Hooks[0].Command; got != resolvedInterpreter {
			t.Errorf("bundle's registered hook command = %q, want the resolved interpreter %q", got, resolvedInterpreter)
		}
		return domain.SubjectResult{Disposition: domain.DispositionCompleted}, nil
	}}

	if _, err := runner.Run(context.Background(), deps, req, nil); err != nil {
		t.Fatalf("runner.Run returned unexpected error: %v", err)
	}
}
