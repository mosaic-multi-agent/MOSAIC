package app_test

// module_failure_transform_test.go specifies that a failed request of an external source or
// target module stops a transform with the module's message before anything is written.

import (
	"context"
	"errors"
	"fmt"
	"os"
	"reflect"
	"strings"
	"testing"

	"mosaic-deploy/internal/app"
	"mosaic-deploy/internal/domain"
)

// transformFailureCase is a transform with the external module on one side.
type transformFailureCase struct {
	name     string
	src, tgt string
	// methods are the module methods a run of this transform requests.
	methods []string
}

func transformFailureCases() []transformFailureCase {
	return []transformFailureCase{
		{name: "external source", src: textHarnessID, tgt: hClaude,
			methods: []string{"hook_plan", "frontmatter"}},
		{name: "external target", src: hClaude, tgt: textHarnessID,
			methods: []string{"target_path", "tools", "frontmatter", "hook_plan"}},
	}
}

// transformFailureCatalog is failureCatalog with a hook bundle that also has a Claude Code
// variant, so that a deployment of either side carries hooks.
func transformFailureCatalog(t *testing.T) string {
	t.Helper()
	root := failureCatalog(t)
	bundle := root + "/Hooks/" + failureHookID
	yaml := "schema_version: \"1\"\nid: " + failureHookID + "\nversion: 1.0.0\ndescription: Fixture hook.\n\n" +
		"variants:\n"
	for _, variant := range []string{textHarnessID, hClaude} {
		yaml += "  " + variant + ":\n    supported: true\n    files:\n" +
			"      - source: logger.sh\n        target: logger.sh\n    registration: []\n"
	}
	writeTempFile(t, bundle, "hook.yaml", []byte(yaml))
	trWrite(t, bundle, hClaude+"/logger.sh", "#!/bin/sh\necho logged\n")
	return root
}

// prepareTransform is a session and a workspace deployed for the source harness of tc.
func prepareTransform(t *testing.T, tc transformFailureCase) (*textEnv, string) {
	t.Helper()
	env := newTestFailureEnvWithCatalog(t, transformFailureCatalog(t))
	ws := t.TempDir()
	req := failureDeployRequest(ws)
	req.HarnessID = tc.src
	if _, err := env.svc.DeployNew(context.Background(), req); err != nil {
		t.Fatalf("deploy the workspace: %v", err)
	}
	if tc.src == textHarnessID {
		stampTextAgents(t, ws)
	}
	env.module.clearDetail(t)
	return env, ws
}

// stampTextAgents gives the agents deployed for the module's harness the version stamp that
// marks a MOSAIC agent; the scripted module declares none.
func stampTextAgents(t *testing.T, ws string) {
	t.Helper()
	for _, key := range failureAgents {
		path := textAgentPath(ws, key)
		data, err := os.ReadFile(path)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			t.Fatalf("read deployed agent: %v", err)
		}
		stamped := strings.Replace(string(data), "---\n", "---\nmosaic_harness_version: \"1.0.0\"\n", 1)
		if err := os.WriteFile(path, []byte(stamped), 0o644); err != nil {
			t.Fatalf("stamp deployed agent: %v", err)
		}
	}
}

func runTransform(env *textEnv, tc transformFailureCase, ws string, dryRun, confirmed bool) (app.TransformHarnessResult, error) {
	return env.svc.TransformHarness(context.Background(), app.TransformHarnessRequest{
		SourceHarnessID: tc.src, TargetHarnessID: tc.tgt, Workspace: ws,
		TargetModel: parityModel, DryRun: dryRun, AutoConfirmPlan: confirmed,
	})
}

// transformRequestCount counts the requests of method a transform with a working module sends.
func transformRequestCount(t *testing.T, tc transformFailureCase, method string) int {
	t.Helper()
	env, ws := prepareTransform(t, tc)
	if _, err := runTransform(env, tc, ws, false, true); err != nil {
		t.Fatalf("clean transform: %v", err)
	}
	n := countRequests(env.module.dir, method, "")
	if n == 0 {
		t.Fatalf("the clean transform sent no %s request", method)
	}
	return n
}

// assertTransformFails sets the fault, runs the transform and requires the failure with a zero
// result, an unchanged workspace and no question or plan review after the failure.
func assertTransformFails(t *testing.T, tc transformFailureCase, fault moduleFault, dryRun, confirmed bool) {
	t.Helper()
	env, ws := prepareTransform(t, tc)
	fault.Watch, fault.Baseline = ws, workspaceDigest(ws)
	env.module.fail(t, fault)
	spy := &questionSpy{Interaction: env.review.Interaction}
	spy.hasFailed = func() bool {
		return countRequests(env.module.dir, fault.Method, fault.Key) >= max(fault.Nth, 1)
	}
	env.review.Interaction = spy
	env.review.reviews = 0
	before := textTree(t, ws)

	res, err := runTransform(env, tc, ws, dryRun, confirmed)

	// The workspace checks come first: assertModuleFailed stops the test on a wrong error.
	assertTextTreeUnchanged(t, ws, before)
	if late := readLines(env.module.dir, moduleChangeLog); len(late) != 0 {
		t.Errorf("the workspace had been changed before these requests: %v", late)
	}
	if !reflect.DeepEqual(res, app.TransformHarnessResult{}) {
		t.Errorf("result = %+v, want the zero result", res)
	}
	if errors.Is(err, app.ErrRunReverted) {
		t.Errorf("error = %v, want the module failure, not a reverted run", err)
	}
	if env.review.reviews != 0 {
		t.Errorf("%d plan review(s) shown, want none", env.review.reviews)
	}
	if len(spy.askedAfterFailure) != 0 {
		t.Errorf("questions asked after the failure: %v", spy.askedAfterFailure)
	}
	assertModuleFailed(t, err, fault.Method, fault.Mode)
}

// Every request of a transform, from the first of planning to the last of the last rebuilt
// agent, stops the run.
func TestModuleFailureTransform_AnyRequest_FailsTheRunAndWritesNothing(t *testing.T) {
	for _, tc := range transformFailureCases() {
		for _, method := range tc.methods {
			t.Run(tc.name+" on "+method, func(t *testing.T) {
				n := transformRequestCount(t, tc, method)
				for nth := 1; nth <= n; nth++ {
					t.Run(fmt.Sprintf("request %d", nth), func(t *testing.T) {
						assertTransformFails(t, tc, moduleFault{Method: method, Nth: nth, Mode: textError}, false, true)
					})
				}
			})
		}
	}
}

func TestModuleFailureTransform_DryRun_FailsTheSameWay(t *testing.T) {
	for _, tc := range transformFailureCases() {
		for _, method := range tc.methods {
			t.Run(tc.name+" on "+method, func(t *testing.T) {
				assertTransformFails(t, tc, moduleFault{Method: method, Mode: textError}, true, true)
			})
		}
	}
}

func TestModuleFailureTransform_UnconfirmedRun_ShowsNoPlanForReview(t *testing.T) {
	for _, tc := range transformFailureCases() {
		for _, method := range tc.methods {
			t.Run(tc.name+" on "+method, func(t *testing.T) {
				assertTransformFails(t, tc, moduleFault{Method: method, Mode: textError}, false, false)
			})
		}
	}
}

func TestModuleFailureTransform_BrokenModule_ReportsTheCause(t *testing.T) {
	for _, mode := range []string{textMalformed, textCrash} {
		for _, tc := range transformFailureCases() {
			for _, method := range tc.methods {
				t.Run(mode+" with "+tc.name+" on "+method, func(t *testing.T) {
					assertTransformFails(t, tc, moduleFault{Method: method, Mode: mode}, false, true)
				})
			}
		}
	}
}

// An artifact kind the module does not carry is a skip, not a failure of the run.
func TestModuleFailureTransform_UnsupportedAgent_IsSkipped(t *testing.T) {
	tc := transformFailureCases()[1]
	env, ws := prepareTransform(t, tc)
	env.module.fail(t, moduleFault{Method: "target_path", Key: "parity-checker", Mode: textUnsupported})

	res, err := runTransform(env, tc, ws, false, true)

	if err != nil {
		t.Fatalf("TransformHarness: %v", err)
	}
	statuses := map[string]app.TransformFileOutcome{}
	for _, f := range res.Files {
		if f.Kind == domain.ArtifactAgent {
			statuses[f.Key] = f
		}
	}
	if got := statuses["parity-checker"]; got.Status != app.StatusSkipped || got.Skip != app.SkipUnsupported {
		t.Errorf("parity-checker = %+v, want it skipped as unsupported", got)
	}
	if got := statuses["parity-runner"]; got.Status != app.StatusTransformed {
		t.Errorf("parity-runner = %+v, want it transformed", got)
	}
}
