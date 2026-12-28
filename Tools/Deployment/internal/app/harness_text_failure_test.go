package app_test

// harness_text_failure_test.go specifies that a run whose injections request fails for any
// reason returns the module's failure, writes nothing and shows no plan, dry runs included.

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"mosaic-deploy/internal/domain"
	"mosaic-deploy/internal/harness/external"
)

// assertTextRequestFailed requires the failure of the injections request. message, when not
// empty, is what the module said and must reach the user.
func assertTextRequestFailed(t *testing.T, err error, message string) {
	t.Helper()
	if err == nil {
		t.Fatal("run succeeded, want the failure of the injections request")
	}
	var requestErr *external.RequestError
	if !errors.As(err, &requestErr) || requestErr.Method != "injections" {
		t.Fatalf("error = %v, want one wrapping the injections *external.RequestError", err)
	}
	if !strings.Contains(err.Error(), message) {
		t.Errorf("error %q does not contain the module's message %q", err, message)
	}
}

// runFailingTextFlow prepares the workspace with a working module, then runs the flow with
// the failing one and checks that nothing happened.
func runFailingTextFlow(t *testing.T, env *textEnv, flow textFlow, mode, message string, dryRun bool) {
	t.Helper()
	ws := flow.prepare(t, env)
	env.module.answer(t, textReply{Mode: mode})
	before := textTree(t, ws)
	env.review.reviews = 0

	err := flow.run(context.Background(), env, ws, dryRun, false)

	assertTextRequestFailed(t, err, message)
	assertTextTreeUnchanged(t, ws, before)
	if env.review.reviews != 0 {
		t.Errorf("%d plan review(s) shown after the failure, want none", env.review.reviews)
	}
}

func TestHarnessTextFailure_ErrorAnswer_EveryFlowFailsAndWritesNothing(t *testing.T) {
	for _, flow := range allTextFlows() {
		for _, dryRun := range []bool{false, true} {
			name := flow.name
			if dryRun {
				if name == "render" {
					continue // render has no dry run
				}
				name += " dry run"
			}
			t.Run(name, func(t *testing.T) {
				env := newTestTextEnv(t, bothRegions("1.0.0", "2.0.0"))
				runFailingTextFlow(t, env, flow, textError, textFailureMarker, dryRun)
			})
		}
	}
}

func TestHarnessTextFailure_BrokenModule_RunFailsAndWritesNothing(t *testing.T) {
	cases := map[string]struct{ mode, message string }{
		"malformed answer": {mode: textMalformed},
		"crash":            {mode: textCrash, message: textFailureMarker},
	}
	for name, tc := range cases {
		for _, flow := range []textFlow{textDeployFlow(), textUpdateFlow(), textDeployAgentsFlow(), textRenderFlow()} {
			t.Run(name+" on "+flow.name, func(t *testing.T) {
				env := newTestTextEnv(t, bothRegions("1.0.0", "2.0.0"))
				runFailingTextFlow(t, env, flow, tc.mode, tc.message, false)
			})
		}
	}
}

// singleModuleRegistry serves one module connected by the test, so its timeout can be short.
type singleModuleRegistry struct{ module domain.HarnessModule }

func (r singleModuleRegistry) List() []domain.HarnessRef {
	return []domain.HarnessRef{r.module.Ref()}
}

func (r singleModuleRegistry) Resolve(string) (domain.HarnessModule, error) { return r.module, nil }

func TestHarnessTextFailure_Timeout_RunFailsAndWritesNothing(t *testing.T) {
	for _, flow := range []textFlow{textDeployFlow(), textUpdateFlow(), textDeployAgentsFlow(), textRenderFlow()} {
		t.Run(flow.name, func(t *testing.T) {
			module := newTestTextModule(t, bothRegions("1.0.0", "2.0.0"))
			mod, err := external.New(module.exe, external.Options{Timeout: 5 * time.Second})
			if err != nil {
				t.Fatalf("external.New: %v", err)
			}
			t.Cleanup(func() { _ = mod.Close() })
			env := newTestTextEnvOver(t, module, singleModuleRegistry{module: mod})

			runFailingTextFlow(t, env, flow, textHang, "", false)
		})
	}
}

func TestHarnessTextFailure_NextRunOfTheSessionSucceeds(t *testing.T) {
	env := newTestTextEnv(t, textReply{Mode: textError})
	empty := t.TempDir()
	err := textDeployFlow().run(context.Background(), env, empty, false, true)
	assertTextRequestFailed(t, err, textFailureMarker)
	assertTextTreeUnchanged(t, empty, map[string]string{})
	reply := bothRegions("1.0.0", "2.0.0")
	env.module.answer(t, reply)

	ws := env.deploy(t)

	assertDeployedText(t, ws, reply)
}
