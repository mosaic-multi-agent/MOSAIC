package app_test

// module_failure_run_test.go specifies that a failed request of an external module stops a
// deploy or update run with the module's message and leaves the workspace byte-identical.

import (
	"context"
	"slices"
	"testing"

	"mosaic-deploy/internal/domain"
)

// runFailing prepares the workspace with a working module, sets the fault, runs the flow and
// checks the failure and the untouched workspace.
func runFailing(t *testing.T, env *textEnv, flow failureFlow, fault moduleFault, dryRun bool) {
	t.Helper()
	ws := flow.prepare(t, env)
	runFailingIn(t, env, flow, ws, fault, dryRun)
}

func runFailingIn(t *testing.T, env *textEnv, flow failureFlow, ws string, fault moduleFault, dryRun bool) {
	t.Helper()
	env.review.reviews = 0

	assertRunFails(t, env, flow, ws, fault, dryRun)

	// Content is only requested once the plan has been confirmed.
	if fault.Method != "frontmatter" && env.review.reviews != 0 {
		t.Errorf("%d plan review(s) shown after the failure, want none", env.review.reviews)
	}
}

// assertRunFails sets the fault, runs the flow and requires the failure, an unchanged workspace
// and that no request was made after a change to it, which a later restore would hide.
func assertRunFails(t *testing.T, env *textEnv, flow failureFlow, ws string, fault moduleFault, dryRun bool) {
	t.Helper()
	fault.Watch, fault.Baseline = ws, workspaceDigest(ws)
	env.module.fail(t, fault)
	before := textTree(t, ws)

	err := flow.run(context.Background(), env, ws, dryRun, true)

	// The workspace checks come first: assertModuleFailed stops the test on a wrong error.
	assertTextTreeUnchanged(t, ws, before)
	if late := readLines(env.module.dir, moduleChangeLog); len(late) != 0 {
		t.Errorf("the workspace had been changed before these requests: %v", late)
	}
	assertModuleFailed(t, err, fault.Method, fault.Mode)
}

func TestModuleFailure_ErrorAnswer_FailsTheRunAndWritesNothing(t *testing.T) {
	for _, flow := range allFailureFlows() {
		for _, method := range flow.methods {
			for suffix, dryRun := range map[string]bool{"": false, " dry run": true} {
				t.Run(flow.name+" on "+method+suffix, func(t *testing.T) {
					runFailing(t, newTestFailureEnv(t), flow, moduleFault{Method: method, Mode: textError}, dryRun)
				})
			}
		}
	}
}

func TestModuleFailure_BrokenModule_FailsTheRunAndWritesNothing(t *testing.T) {
	for _, mode := range []string{textMalformed, textCrash} {
		for _, flow := range allFailureFlows() {
			for _, method := range flow.methods {
				t.Run(mode+" in "+flow.name+" on "+method, func(t *testing.T) {
					runFailing(t, newTestFailureEnv(t), flow, moduleFault{Method: method, Mode: mode}, false)
				})
			}
		}
	}
}

func TestModuleFailure_Timeout_FailsTheRunAndWritesNothing(t *testing.T) {
	cases := []struct {
		flow   failureFlow
		method string
	}{
		{failureDeployFlow(), "tools"},
		{failureDeployAgentsFlow(), "frontmatter"},
		{failureDeployHooksFlow(), "hook_plan"},
		{failureUpdateFlow(), "target_path"},
		{failureWorkflowUpdateFlow(), "frontmatter"},
	}
	for _, tc := range cases {
		t.Run(tc.flow.name+" on "+tc.method, func(t *testing.T) {
			runFailing(t, newTestShortTimeoutEnv(t), tc.flow, moduleFault{Method: tc.method, Mode: textHang}, false)
		})
	}
}

func TestModuleFailure_NextRunOfTheSessionSucceeds(t *testing.T) {
	env := newTestFailureEnv(t)
	flow := failureDeployFlow()
	ws := t.TempDir()
	runFailingIn(t, env, flow, ws, moduleFault{Method: "frontmatter", Mode: textCrash}, false)
	env.module.fail(t, moduleFault{})

	err := flow.run(context.Background(), env, ws, false, true)

	if err != nil {
		t.Fatalf("run after the failure: %v", err)
	}
}

// customToolFlows are the flows that ask about a generic tool the module cannot map.
func customToolFlows() []failureFlow {
	return []failureFlow{failureDeployFlow(), failureDeployAgentsFlow()}
}

func TestModuleFailure_UnmappedToolWithHealthyModule_IsAskedAbout(t *testing.T) {
	for _, flow := range customToolFlows() {
		t.Run(flow.name, func(t *testing.T) {
			env := newTestFailureEnv(t)
			ws := t.TempDir()
			env.module.fail(t, moduleFault{Unmapped: "terminal"})
			spy := &questionSpy{Interaction: env.review.Interaction}
			env.review.Interaction = spy

			err := flow.run(context.Background(), env, ws, false, true)

			if err != nil {
				t.Fatalf("run: %v", err)
			}
			if !slices.Contains(spy.asked, domain.QCustomTool) {
				t.Errorf("questions asked = %v, want the custom tool question", spy.asked)
			}
		})
	}
}

func TestModuleFailure_DuringToolDiscovery_AsksNoFurtherQuestion(t *testing.T) {
	for _, flow := range customToolFlows() {
		t.Run(flow.name, func(t *testing.T) {
			env := newTestFailureEnv(t)
			ws := t.TempDir()
			spy := &questionSpy{Interaction: env.review.Interaction}
			env.review.Interaction = spy
			fault := moduleFault{Method: "tools", Key: "parity-runner", Mode: textError, Unmapped: "terminal"}
			// Questions about models come before the first tools request and are expected.
			spy.hasFailed = func() bool { return countRequests(env.module.dir, fault.Method, fault.Key) > 0 }

			runFailingIn(t, env, flow, ws, fault, false)

			if len(spy.askedAfterFailure) != 0 {
				t.Errorf("questions asked after the failure: %v", spy.askedAfterFailure)
			}
		})
	}
}
