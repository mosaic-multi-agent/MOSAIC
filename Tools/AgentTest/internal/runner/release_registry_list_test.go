package runner

// The run ID is filled into every dispatch a release condition awaits.

import (
	"path/filepath"
	"slices"
	"testing"

	"mosaic-agent-test/internal/domain"
	"mosaic-agent-test/internal/interceptor"
)

func TestControlDocument_RegistryFillsTheRunIDIntoEveryAwaitedDispatch(t *testing.T) {
	identity := domain.CollaboratorIdentity{ToolName: "Task", AgentIdentity: "w"}
	writing := func(path string) domain.DispatchSelector {
		return domain.DispatchSelector{
			Identity: identity,
			Artifact: domain.ArtifactRef{Direction: domain.ArtifactOutput, Spellings: []string{path}},
		}
	}
	authored := []string{"Orchestration-{run_id}/A.md", "Orchestration-{run_id}/B.md", "Orchestration-{run_id}/C.md"}
	condition := domain.ReleaseCondition{Event: domain.ReleaseOnStarted}
	for _, path := range authored {
		condition.Dispatches = append(condition.Dispatches, writing(path))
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
	if got == nil || len(got.Dispatches) != len(authored) {
		t.Fatalf("ReleaseWhen = %+v, want all three dispatches", got)
	}
	want := []string{"Orchestration-r1/A.md", "Orchestration-r1/B.md", "Orchestration-r1/C.md"}
	for i, sel := range got.Dispatches {
		if !slices.Equal(sel.Artifact.Spellings, []string{want[i]}) {
			t.Errorf("Dispatches[%d] spellings = %v, want %s", i, sel.Artifact.Spellings, want[i])
		}
		if kept := condition.Dispatches[i].Artifact.Spellings[0]; kept != authored[i] {
			t.Errorf("the authored registry was changed: %s", kept)
		}
	}
}
