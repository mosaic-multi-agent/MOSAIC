package session

import "mosaic-run/internal/domain"

// hitlReviewTask is the task description of a gate re-dispatch, worded as the
// communication protocol's example prescribes.
const hitlReviewTask = "Complete the Human-in-the-Loop procedure. Send the user a review request containing every artifact and project-file path, its created/updated/deleted action, and a brief material-change summary. Apply requested changes and send a new review request with the updated inventory. Set human_approved: true only after the user approves the latest request with no further changes."

// newHITLReviewRequest returns the request that re-dispatches an agent to
// complete only the missing review of the failed artifacts. original is the
// request whose gate failed, without standing guidance.
func newHITLReviewRequest(original domain.ProtocolRequest, failed []domain.ArtifactApproval, instanceID string) domain.ProtocolRequest {
	req := original
	req.AgentInstanceID = instanceID
	req.TaskDescription = hitlReviewTask
	req.InputArtifacts = approvalPaths(failed)
	req.OutputArtifacts = approvalPaths(failed)
	req.HumanInTheLoop = true
	return req
}

// approvalPaths returns the artifact paths of approvals, in order.
func approvalPaths(approvals []domain.ArtifactApproval) []string {
	paths := make([]string, 0, len(approvals))
	for _, a := range approvals {
		paths = append(paths, a.Path)
	}
	return paths
}
