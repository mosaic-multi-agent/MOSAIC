package runner

// The registry written for the interceptor carries release conditions, with the
// run ID filled into the awaited artifact.

import (
	"path/filepath"
	"slices"
	"testing"

	"mosaic-agent-test/internal/domain"
	"mosaic-agent-test/internal/interceptor"
)

func TestControlDocument_RegistryKeepsReleaseConditionsWithTheRunID(t *testing.T) {
	identity := domain.CollaboratorIdentity{ToolName: "Task", AgentIdentity: "w"}
	condition := domain.ReleaseCondition{
		Event: domain.ReleaseOnFinished,
		Dispatch: domain.DispatchSelector{
			Identity: identity,
			Artifact: domain.ArtifactRef{
				Direction: domain.ArtifactInput,
				Spellings: []string{"Orchestration-{run_id}/Plan.md"},
			},
			Match: 2,
		},
	}
	reg := domain.StubRegistry{
		SchemaVersion: 1,
		TestID:        "example",
		OnUnmatched:   domain.UnmatchedHalt,
		Stubs: []domain.Stub{{
			Match:       domain.StubMatch{Identity: identity, Invocation: 1},
			Response:    []byte(`{"status_code":"SUCCESS"}`),
			ReleaseWhen: &condition,
		}},
	}
	dir := t.TempDir()

	err := writeControlDocument(filepath.Join(dir, domain.ActiveRegistryFileName), expandStubArtifacts(reg, "r1"))
	if err != nil {
		t.Fatalf("writeControlDocument: %v", err)
	}
	loaded, err := interceptor.LoadRegistry(dir)
	if err != nil {
		t.Fatalf("LoadRegistry: %v", err)
	}

	got := loaded.Stubs[0].ReleaseWhen
	if got == nil {
		t.Fatal("ReleaseWhen = nil, want the condition")
	}
	if got.Event != domain.ReleaseOnFinished || got.Dispatch.Identity != identity || got.Dispatch.Match != 2 ||
		got.Dispatch.Artifact.Direction != domain.ArtifactInput ||
		!slices.Equal(got.Dispatch.Artifact.Spellings, []string{"Orchestration-r1/Plan.md"}) {
		t.Errorf("ReleaseWhen = %+v, want the condition with the run ID filled in", got)
	}
	if condition.Dispatch.Artifact.Spellings[0] != "Orchestration-{run_id}/Plan.md" {
		t.Errorf("the authored registry was changed: %v", condition.Dispatch.Artifact.Spellings)
	}
}
