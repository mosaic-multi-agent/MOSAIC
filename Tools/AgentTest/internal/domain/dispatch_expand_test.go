package domain_test

// Tests for run ID expansion of artifact spellings used to find a dispatch.

import (
	"reflect"
	"testing"

	"mosaic-agent-test/internal/domain"
)

const templatedPlan = "Orchestration-{run_id}/Plan.md"

func templatedSelector() domain.DispatchSelector {
	return domain.DispatchSelector{
		Identity: domain.CollaboratorIdentity{ToolName: "dispatch", AgentIdentity: "planner"},
		Artifact: domain.ArtifactRef{
			Direction: domain.ArtifactOutput,
			Spellings: []string{templatedPlan, "Plan.md"},
		},
		Match: 2,
	}
}

func expandedSelector() domain.DispatchSelector {
	sel := templatedSelector()
	sel.Artifact.Spellings = []string{"Orchestration-run-1/Plan.md", "Plan.md"}
	return sel
}

func TestArtifactRef_IsZero(t *testing.T) {
	if !(domain.ArtifactRef{}).IsZero() {
		t.Error("IsZero() of the zero value = false, want true")
	}
	if templatedSelector().Artifact.IsZero() {
		t.Error("IsZero() of a named artifact = true, want false")
	}
}

func TestDispatchSelector_ExpandRunID_ReturnsAnExpandedCopy(t *testing.T) {
	sel := templatedSelector()

	got := sel.ExpandRunID("run-1")

	if !reflect.DeepEqual(got, expandedSelector()) {
		t.Errorf("ExpandRunID = %+v, want %+v", got, expandedSelector())
	}
	if !reflect.DeepEqual(sel, templatedSelector()) {
		t.Errorf("receiver changed to %+v", sel)
	}
}

func TestDispatchSelector_ExpandRunID_EmptyRunIDChangesNothing(t *testing.T) {
	got := templatedSelector().ExpandRunID("")

	if !reflect.DeepEqual(got, templatedSelector()) {
		t.Errorf("ExpandRunID(\"\") = %+v, want it unchanged", got)
	}
}

func TestAssertions_ExpandRunID_CoversSelectorSpellings(t *testing.T) {
	sel := templatedSelector()
	original := domain.Assertions{
		TaskMessages: []domain.TaskMessageAssertion{{Dispatch: &sel}, {At: 1}},
	}

	got := original.ExpandRunID("run-1")

	if got.TaskMessages[0].Dispatch == nil {
		t.Fatal("Dispatch = nil after expansion")
	}
	if !reflect.DeepEqual(*got.TaskMessages[0].Dispatch, expandedSelector()) {
		t.Errorf("Dispatch = %+v, want %+v", *got.TaskMessages[0].Dispatch, expandedSelector())
	}
	if !reflect.DeepEqual(sel, templatedSelector()) {
		t.Errorf("original selector changed to %+v", sel)
	}
	if got.TaskMessages[1].Dispatch != nil {
		t.Errorf("Dispatch of a position entry = %+v, want nil", got.TaskMessages[1].Dispatch)
	}
}
