package domain_test

// Run-ID expansion of the dispatch order assertion.

import (
	"reflect"
	"testing"

	"mosaic-agent-test/internal/domain"
)

func orderOf(dispatch, after string) []domain.DispatchOrderAssertion {
	selector := func(path string) domain.DispatchSelector {
		return domain.DispatchSelector{
			Identity: domain.CollaboratorIdentity{ToolName: "dispatch", AgentIdentity: "planner"},
			Artifact: domain.ArtifactRef{Direction: domain.ArtifactInput, Spellings: []string{path}},
			Match:    2,
		}
	}
	return []domain.DispatchOrderAssertion{{Dispatch: selector(dispatch), After: selector(after)}}
}

func TestAssertionsExpandRunID_DispatchOrder_ExpandsBothSelectorsAndKeepsTheReceiver(t *testing.T) {
	a := domain.Assertions{DispatchOrder: orderOf("Orchestration-{run_id}/A.md", "Orchestration-{run_id}/B.md")}

	got := a.ExpandRunID("r1")

	if want := orderOf("Orchestration-r1/A.md", "Orchestration-r1/B.md"); !reflect.DeepEqual(got.DispatchOrder, want) {
		t.Errorf("DispatchOrder = %+v, want %+v", got.DispatchOrder, want)
	}
	if want := orderOf("Orchestration-{run_id}/A.md", "Orchestration-{run_id}/B.md"); !reflect.DeepEqual(a.DispatchOrder, want) {
		t.Errorf("receiver changed: %+v", a.DispatchOrder)
	}
}

func TestAssertionsExpandRunID_DispatchOrder_KeepsNilAndEmptyApart(t *testing.T) {
	if got := (domain.Assertions{}).ExpandRunID("r1"); got.DispatchOrder != nil {
		t.Errorf("nil expanded to %#v", got.DispatchOrder)
	}

	got := domain.Assertions{DispatchOrder: []domain.DispatchOrderAssertion{}}.ExpandRunID("r1")

	if got.DispatchOrder == nil || len(got.DispatchOrder) != 0 {
		t.Errorf("empty expanded to %#v", got.DispatchOrder)
	}
}
