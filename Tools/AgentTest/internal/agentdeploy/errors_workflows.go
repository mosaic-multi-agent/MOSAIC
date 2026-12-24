package agentdeploy

import (
	"errors"
	"fmt"

	"mosaic-agent-test/internal/domain"
)

// ErrWorkflowsUnspecified is returned when a catalogue-agent render or a
// deploy is requested without a workflow selection. The deployment tool is
// not started. An explicitly empty selection is valid and is not this error.
var ErrWorkflowsUnspecified = errors.New("agentdeploy: no workflow selection specified")

// checkRenderSelection refuses a catalogue-agent render without a workflow
// selection. A render from a source file alone carries no selection.
func checkRenderSelection(req domain.RenderAgentRequest) error {
	if req.CatalogAgentKey != "" && req.Workflows == nil {
		return fmt.Errorf("%w: render of catalogue agent %q", ErrWorkflowsUnspecified, req.CatalogAgentKey)
	}
	return nil
}

// checkDeploySelection refuses a deploy without a workflow selection.
func checkDeploySelection(req domain.DeployRequest) error {
	if req.Workflows == nil {
		return fmt.Errorf("%w: deploy for harness %q", ErrWorkflowsUnspecified, req.HarnessID)
	}
	return nil
}
