package app_test

// module_failure_content_test.go specifies that a failure while producing the content of a late
// agent stops the run before anything is written or backed up.

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

type lateContentCase struct {
	flow failureFlow
	// agent is the one whose content fails; backedUp is due a backup and is processed before it.
	agent, backedUp string
}

// strayAgentWorkspace holds a file of unknown origin where a new deployment puts an agent.
func strayAgentWorkspace(t *testing.T, _ *textEnv) string {
	t.Helper()
	ws := t.TempDir()
	stray := textAgentPath(ws, "parity-checker")
	if err := os.MkdirAll(filepath.Dir(stray), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	writeTempFile(t, filepath.Dir(stray), filepath.Base(stray), []byte("written by hand\n"))
	return ws
}

func lateContentCases() []lateContentCase {
	deploy := failureDeployFlow()
	deploy.prepare = strayAgentWorkspace
	return []lateContentCase{
		{deploy, "parity-runner", "parity-checker"},
		{failureDeployAgentsFlow(), "parity-runner", "parity-checker"},
		{failureUpdateFlow(), "parity-runner", "parity-checker"},
		{failureWorkflowUpdateFlow(), "orchestrator-script", "orchestrator"},
	}
}

// assertBackupDueBeforeLateContent runs the case with a working module and requires that the
// earlier agent is backed up and has its content produced before the late one.
func assertBackupDueBeforeLateContent(t *testing.T, tc lateContentCase) {
	t.Helper()
	env := newTestFailureEnv(t)
	ws := tc.flow.prepare(t, env)
	env.module.clearDetail(t)
	if err := tc.flow.run(context.Background(), env, ws, false, true); err != nil {
		t.Fatalf("clean run: %v", err)
	}
	pattern := filepath.Join(ws, ".mosaic", "backups", ".text", "agents", tc.backedUp+".md.*")
	backups, err := filepath.Glob(pattern)
	if err != nil || len(backups) == 0 {
		t.Fatalf("the clean run made no backup of %s (%v)", tc.backedUp, err)
	}
	requests := readDetail(env.module.dir)
	earlier := slices.Index(requests, "frontmatter "+tc.backedUp)
	late := slices.Index(requests, "frontmatter "+tc.agent)
	if earlier < 0 || late < 0 || earlier > late {
		t.Fatalf("content of %s is not produced before that of %s: %v", tc.backedUp, tc.agent, requests)
	}
}

func TestModuleFailure_ContentOfALateAgent_WritesAndBacksUpNothing(t *testing.T) {
	for _, tc := range lateContentCases() {
		t.Run(tc.flow.name+" precondition", func(t *testing.T) {
			assertBackupDueBeforeLateContent(t, tc)
		})
		for _, mode := range []string{textError, textCrash} {
			t.Run(tc.flow.name+" "+mode, func(t *testing.T) {
				fault := moduleFault{Method: "frontmatter", Key: tc.agent, Mode: mode}
				runFailing(t, newTestFailureEnv(t), tc.flow, fault, false)
			})
		}
	}
}
