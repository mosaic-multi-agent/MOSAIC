package app_test

// declared_folder_flow_test.go specifies that a path outside the folder an external harness
// declares stops every flow before anything is written.

import (
	"context"
	"errors"
	"strings"
	"testing"

	"mosaic-deploy/internal/harness/external"
)

// The outside places do not contain a declared folder, so that naming one does not name the other.
const (
	outsidePath    = ".text/elsewhere/outside.md"
	outsideHookDir = ".text/elsewhere"
)

func outsideAgent(key string) moduleFault {
	return moduleFault{Paths: map[string]string{key: outsidePath}}
}

func assertOutsideRefused(t *testing.T, err error, texts ...string) {
	t.Helper()
	if !errors.Is(err, external.ErrOutsideDeclaredFolder) {
		t.Fatalf("err = %v, want ErrOutsideDeclaredFolder", err)
	}
	for _, want := range texts {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q does not name %q", err, want)
		}
	}
}

func assertFlowRefused(t *testing.T, flow failureFlow, fault moduleFault, dryRun bool, texts ...string) {
	t.Helper()
	env := newTestFailureEnv(t)
	ws := flow.prepare(t, env)
	env.module.fail(t, fault)
	before := textTree(t, ws)

	err := flow.run(context.Background(), env, ws, dryRun, true)

	assertTextTreeUnchanged(t, ws, before)
	assertOutsideRefused(t, err, texts...)
}

func TestDeclaredFolderFlows_AgentOutside_StopsBeforeAnyWrite(t *testing.T) {
	cases := []struct {
		flow failureFlow
		key  string
	}{
		{failureDeployFlow(), "parity-helper"},
		{failureDeployAgentsFlow(), "parity-runner"},
		{failureUpdateFlow(), "parity-runner"},
		{failureWorkflowUpdateFlow(), "orchestrator"},
	}
	for _, tc := range cases {
		for name, dryRun := range map[string]bool{"run": false, "dry run": true} {
			t.Run(tc.flow.name+" "+name, func(t *testing.T) {
				assertFlowRefused(t, tc.flow, outsideAgent(tc.key), dryRun, tc.key, outsidePath, ".text/agents")
			})
		}
	}
}

func TestDeclaredFolderFlows_HookFileOutside_StopsBeforeAnyWrite(t *testing.T) {
	faults := map[string]struct {
		fault   moduleFault
		refused string
	}{
		"target folder": {moduleFault{HookDir: outsideHookDir}, outsideHookDir},
		"file name":     {moduleFault{HookName: "../outside.sh"}, "../outside.sh"},
	}
	for _, flow := range []failureFlow{failureDeployFlow(), failureDeployHooksFlow(), failureUpdateFlow()} {
		for name, tc := range faults {
			for mode, dryRun := range map[string]bool{"run": false, "dry run": true} {
				t.Run(flow.name+" "+name+" "+mode, func(t *testing.T) {
					assertFlowRefused(t, flow, tc.fault, dryRun, failureHookID, tc.refused, ".text/hooks")
				})
			}
		}
	}
}

func TestDeclaredFolderFlows_SkillOutside_StopsDeploy(t *testing.T) {
	env, ws := newTestUnsupportedEnv(t), t.TempDir()
	env.module.fail(t, moduleFault{Paths: map[string]string{flowSkillID: outsideHookDir + "/{file}"}})
	before := textTree(t, ws)

	_, err := env.svc.DeployNew(context.Background(), unsupportedDeployRequest(ws))

	assertTextTreeUnchanged(t, ws, before)
	assertOutsideRefused(t, err, flowSkillID, outsideHookDir+"/", ".text/skills")
}

func TestDeclaredFolderRender_AgentOutside_WritesNothing(t *testing.T) {
	for name, explicit := range map[string]bool{"harness path": false, "explicit path": true} {
		t.Run(name, func(t *testing.T) {
			env, ws := newTestFailureEnv(t), t.TempDir()

			err := assertRenderRejected(t, env, ws, renderFailureRequest(ws, "parity-runner", explicit),
				outsideAgent("parity-runner"))

			assertOutsideRefused(t, err, "parity-runner", outsidePath, ".text/agents")
		})
	}
}

func TestDeclaredFolderTransform_PathOutside_StopsBeforeAnyWrite(t *testing.T) {
	tc := transformFailureCases()[1]
	cases := map[string]moduleFault{
		"agent":     outsideAgent("parity-runner"),
		"hook file": {HookDir: outsideHookDir},
	}
	for name, fault := range cases {
		t.Run(name, func(t *testing.T) {
			env, ws := prepareTransform(t, tc)
			env.module.fail(t, fault)
			before := textTree(t, ws)

			_, err := runTransform(env, tc, ws, false, true)

			assertTextTreeUnchanged(t, ws, before)
			assertOutsideRefused(t, err)
		})
	}
}
