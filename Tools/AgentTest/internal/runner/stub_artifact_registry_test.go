package runner_test

// The active registry written for a run carries a stub's artifact with the run
// ID filled in.

import (
	"context"
	"slices"
	"testing"

	"mosaic-agent-test/internal/domain"
	"mosaic-agent-test/internal/interceptor"
	"mosaic-agent-test/internal/runner"
)

func TestRun_ActiveRegistryExpandsTheRunIDInStubArtifacts(t *testing.T) {
	h := newHarness(t)
	req := newRequest("stub-artifact-run-id")
	authored := []string{"Orchestration-{run_id}/Plan.md", "Plan.md"}
	req.Test.Registry = domain.StubRegistry{
		TestID: req.Test.Definition.Name,
		Stubs: []domain.Stub{{Match: domain.StubMatch{
			Identity:   domain.CollaboratorIdentity{ToolName: "Task", AgentIdentity: "planner"},
			Invocation: 1,
			Artifact:   domain.ArtifactRef{Direction: domain.ArtifactOutput, Spellings: authored},
		}}},
	}

	var spellings []string
	h.Launcher.launchFn = func(ctx context.Context, plan domain.SpawnPlan) (domain.SubjectResult, error) {
		reg, err := interceptor.LoadRegistry(h.Adapter.lastProvisionReq.Sandbox.ControlDir)
		if err != nil || len(reg.Stubs) != 1 {
			t.Errorf("LoadRegistry = %+v, %v", reg, err)
		} else {
			spellings = reg.Stubs[0].Match.Artifact.Spellings
		}
		return domain.SubjectResult{Disposition: domain.DispositionCompleted}, nil
	}

	_, err := runner.Run(context.Background(), h.Deps, req, nil)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}

	if len(spellings) != 2 || slices.Contains(spellings, authored[0]) || spellings[1] != "Plan.md" {
		t.Errorf("spellings = %v, want the run ID filled into %q", spellings, authored[0])
	}
	if authored[0] != "Orchestration-{run_id}/Plan.md" {
		t.Errorf("the authored registry was changed: %v", authored)
	}
}
