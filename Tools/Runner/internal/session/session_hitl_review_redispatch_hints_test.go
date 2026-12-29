package session

// Tests of the shared review-only request builder. No production request
// carries project-file hints yet, so their retention is only visible here.

import (
	"reflect"
	"testing"

	"mosaic-run/internal/domain"
)

const wantReviewText = "Complete the Human-in-the-Loop procedure. Send the user a review request containing every artifact and project-file path, its created/updated/deleted action, and a brief material-change summary. Apply requested changes and send a new review request with the updated inventory. Set human_approved: true only after the user approves the latest request with no further changes."

func reviewOriginalRequest() domain.ProtocolRequest {
	return domain.ProtocolRequest{
		AgentInstanceID:      "agent-a#1",
		RunID:                "run-1",
		TaskDescription:      "write the plan",
		InputArtifacts:       []string{"run/requirements.md"},
		OutputArtifacts:      []string{"run/plan.md", "run/notes.md", "run/extra.md"},
		InputFiles:           []string{"src/a.go", "src/b.go"},
		OutputFiles:          []string{"src/c.go"},
		Constraints:          "stay in scope",
		IncludeResultSummary: true,
		HumanInTheLoop:       true,
	}
}

func reviewFailedArtifacts() []domain.ArtifactApproval {
	return []domain.ArtifactApproval{
		{Path: "run/notes.md", Approval: domain.ApprovalFalse},
		{Path: "run/extra.md", Approval: domain.ApprovalFileMissing},
	}
}

func TestNewHITLReviewRequest_AsksOnlyForTheReviewOfTheFailedArtifacts(t *testing.T) {
	got := newHITLReviewRequest(reviewOriginalRequest(), reviewFailedArtifacts(), "agent-a#2")

	failed := []string{"run/notes.md", "run/extra.md"}
	want := domain.ProtocolRequest{
		AgentInstanceID:      "agent-a#2",
		RunID:                "run-1",
		TaskDescription:      wantReviewText,
		InputArtifacts:       failed,
		OutputArtifacts:      failed,
		InputFiles:           []string{"src/a.go", "src/b.go"},
		OutputFiles:          []string{"src/c.go"},
		Constraints:          "stay in scope",
		IncludeResultSummary: true,
		HumanInTheLoop:       true,
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("review request mismatch\n got: %+v\nwant: %+v", got, want)
	}
}

func TestNewHITLReviewRequest_DoesNotModifyItsArguments(t *testing.T) {
	original, failed := reviewOriginalRequest(), reviewFailedArtifacts()

	newHITLReviewRequest(original, failed, "agent-a#2")

	if !reflect.DeepEqual(original, reviewOriginalRequest()) {
		t.Errorf("want the original request unmodified, got %+v", original)
	}
	if !reflect.DeepEqual(failed, reviewFailedArtifacts()) {
		t.Errorf("want the failed artifacts unmodified, got %+v", failed)
	}
}
