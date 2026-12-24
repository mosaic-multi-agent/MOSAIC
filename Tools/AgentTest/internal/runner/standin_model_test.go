package runner_test

// Tests for the model name stand-in agent definitions carry: the one the
// harness adapter supplies through domain.StandInModelSource, or else the
// subject model. The deployment and the check of deployed definitions use the
// same value.

import (
	"testing"

	"mosaic-agent-test/internal/domain"
)

// standInAdapter is the adapter double extended with a stand-in model name.
type standInAdapter struct {
	*stubAdapter
	standIn string
}

var _ domain.StandInModelSource = standInAdapter{}

func (a standInAdapter) StandInModel() string { return a.standIn }

// useStandInModel makes the harness's adapter supply the given stand-in name.
func useStandInModel(h *harness, model string) {
	h.Deps.Adapter = standInAdapter{stubAdapter: h.Adapter, standIn: model}
}

// newTestStandInHarness is newHarness with an adapter supplying standIn.
func newTestStandInHarness(t *testing.T, standIn string) *harness {
	t.Helper()
	h := newHarness(t)
	useStandInModel(h, standIn)
	return h
}

func TestStandInModel_EmptyNameFallsBackToTheSubjectModel(t *testing.T) {
	h := newTestStandInHarness(t, "")
	twoAgentDeploy(h)
	overrideDefinition(h, "researcher.md", domain.DefinitionModelField{Present: true, Value: selectedSubjectModel}, nil)

	runProceeds(t, h, definitionCheckRequest("standin-empty-name"))
}

func TestStandInModel_DeployedStandInDefinitionsPassTheCheck(t *testing.T) {
	cases := map[string]func(t *testing.T, h *harness){
		"catalogue path": func(t *testing.T, h *harness) {
			twoAgentDeploy(h)
			runProceeds(t, h, definitionCheckRequest("standin-catalogue"))
		},
		"stub-agents path": func(t *testing.T, h *harness) {
			runProceeds(t, h, renderPathRequest("standin-render", domain.ModelSelection{Subject: selectedSubjectModel}))
		},
	}
	for name, run := range cases {
		t.Run(name, func(t *testing.T) {
			run(t, newTestStandInHarness(t, standInModel))
		})
	}
}
