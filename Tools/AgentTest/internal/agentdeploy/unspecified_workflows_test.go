package agentdeploy_test

// Tests for the workflow selection at the deploy port. A catalogue-agent
// render and a deploy must state a selection; a nil one is refused before the
// deployment tool is started. A stub render from a source file carries no
// selection by nature. Explicitly empty and listed selections are covered by
// the argument-list tests in agentdeploy_test.go.

import (
	"context"
	"errors"
	"os"
	"reflect"
	"strings"
	"testing"

	"mosaic-agent-test/internal/agentdeploy"
	"mosaic-agent-test/internal/domain"
)

// newRecordingDeployer returns a deployer whose tool double succeeds with the
// given output and counts how often it was started.
func newRecordingDeployer(stdout []byte, calls *int, args *[]string) domain.AgentDeployer {
	return newDeployer(agentdeploy.Options{
		Invoke: func(_ context.Context, _ string, got []string) ([]byte, []byte, int, error) {
			*calls++
			*args = append([]string(nil), got...)
			return stdout, nil, exitSuccess, nil
		},
	})
}

// assertRefusedForMissingWorkflows requires err to be the missing-selection
// refusal and nothing that describes an outcome of the deployment tool.
func assertRefusedForMissingWorkflows(t *testing.T, err error) {
	t.Helper()
	if !errors.Is(err, agentdeploy.ErrWorkflowsUnspecified) {
		t.Fatalf("error = %v, want errors.Is(err, ErrWorkflowsUnspecified)", err)
	}
	if !strings.Contains(err.Error(), agentdeploy.ErrWorkflowsUnspecified.Error()) {
		t.Errorf("error text = %q, want it to identify the missing workflow selection", err.Error())
	}
	for _, other := range []error{
		agentdeploy.ErrToolUnavailable,
		agentdeploy.ErrTimedOut,
		agentdeploy.ErrRenderFailed,
		agentdeploy.ErrDeployFailed,
		agentdeploy.ErrUnparseableOutput,
	} {
		if errors.Is(err, other) {
			t.Errorf("error = %v, must not match %v; the tool did not run", err, other)
		}
	}
	var renderErr *agentdeploy.RenderError
	var deployErr *agentdeploy.DeployError
	if errors.As(err, &renderErr) || errors.As(err, &deployErr) {
		t.Errorf("error = %v, must be neither a *RenderError nor a *DeployError", err)
	}
}

func TestRender_CatalogAgentWithoutWorkflowSelection_RefusedWithoutStartingTool(t *testing.T) {
	cases := []struct {
		name     string
		agentKey string
		dryRun   bool
	}{
		{name: "orchestrator", agentKey: "orchestrator"},
		{name: "orchestrator_dry_run", agentKey: "orchestrator", dryRun: true},
		{name: "other_agent", agentKey: "codebase-research"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var calls int
			var args []string
			d := newRecordingDeployer([]byte(successJSON), &calls, &args)
			req := minimalRequest()
			req.CatalogAgentKey = tc.agentKey
			req.DryRun = tc.dryRun
			req.Workflows = nil

			result, err := d.Render(context.Background(), req)

			assertRefusedForMissingWorkflows(t, err)
			if calls != 0 {
				t.Errorf("deployment tool started %d time(s) with args %v, want not started", calls, args)
			}
			if !reflect.DeepEqual(result, domain.RenderAgentResult{}) {
				t.Errorf("result = %+v, want the zero value", result)
			}
		})
	}
}

func TestDeploy_WithoutWorkflowSelection_RefusedWithoutStartingTool(t *testing.T) {
	cases := []struct {
		name   string
		dryRun bool
	}{
		{name: "real_run"},
		{name: "dry_run", dryRun: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var calls int
			var args []string
			d := newRecordingDeployer(deploySuccessJSON(), &calls, &args)
			req := minimalDeployRequest()
			req.DryRun = tc.dryRun
			req.Workflows = nil

			result, err := d.Deploy(context.Background(), req)

			assertRefusedForMissingWorkflows(t, err)
			if calls != 0 {
				t.Errorf("deployment tool started %d time(s) with args %v, want not started", calls, args)
			}
			if !reflect.DeepEqual(result, domain.DeployResult{}) {
				t.Errorf("result = %+v, want the zero value", result)
			}
		})
	}
}

func TestDeploy_WithoutWorkflowSelection_LeavesNoTemporarySelectionsFile(t *testing.T) {
	tempDir := t.TempDir()
	for _, name := range []string{"TMPDIR", "TMP", "TEMP"} {
		t.Setenv(name, tempDir)
	}
	var calls int
	var args []string
	d := newRecordingDeployer(deploySuccessJSON(), &calls, &args)
	req := minimalDeployRequest()
	req.Workflows = nil
	req.InfrastructureAgentIDs = []string{}

	_, err := d.Deploy(context.Background(), req)

	assertRefusedForMissingWorkflows(t, err)
	entries, readErr := os.ReadDir(tempDir)
	if readErr != nil {
		t.Fatalf("ReadDir(%q): %v", tempDir, readErr)
	}
	if len(entries) != 0 {
		t.Errorf("temporary directory holds %d file(s) after a refusal, want none", len(entries))
	}
}

func TestRender_SourceFileWithoutWorkflowSelection_RunsWithoutWorkflowsFlag(t *testing.T) {
	var calls int
	var args []string
	d := newRecordingDeployer([]byte(successJSON), &calls, &args)
	req := domain.RenderAgentRequest{
		SourcePath:    "/abs/path/to/agents/codebase-research.md",
		HarnessID:     "claude-code",
		WorkspaceRoot: "/sandbox",
	}

	_, err := d.Render(context.Background(), req)

	if err != nil {
		t.Fatalf("Render returned unexpected error: %v", err)
	}
	if calls != 1 {
		t.Fatalf("deployment tool started %d time(s), want 1", calls)
	}
	if flagIndex(args, "--workflows") >= 0 {
		t.Errorf("args = %v, want no --workflows for a source-file render", args)
	}
}
