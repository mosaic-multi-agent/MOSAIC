package session_test

// Tests of the request a HITL gate re-dispatch sends, on both paths.

import (
	"reflect"
	"testing"

	"mosaic-run/internal/domain"
)

func TestSession_HITLReviewRedispatch_AsksOnlyForTheReviewOfTheFailedOutputs(t *testing.T) {
	for _, p := range reviewPaths {
		t.Run(p.name, func(t *testing.T) {
			r := newReviewRun(t, p.mode)
			queueSuccesses(r.f, "agent-a", 2)
			queueSuccesses(r.f, "agent-b", 1)

			r.start(t, unapprovedOnFirstAttemptOnly())

			reqs := r.requireRequests(t, 2)
			original, review := reqs[0], reqs[1]
			requireReviewOnly(t, review)
			if review.AgentInstanceID != "agent-a#2" {
				t.Errorf("want the re-dispatch numbered agent-a#2, got %q", review.AgentInstanceID)
			}
			if review.RunID != original.RunID || review.IncludeResultSummary != original.IncludeResultSummary {
				t.Errorf("want run_id and include_result_summary kept, got %+v", review)
			}
		})
	}
}

func TestSession_HITLReviewRedispatch_ListsOnlyTheOneUnapprovedOutput(t *testing.T) {
	for _, p := range reviewPaths {
		t.Run(p.name, func(t *testing.T) {
			r := newReviewRun(t, p.mode)
			queueSuccesses(r.f, "agent-a", 2)
			queueSuccesses(r.f, "agent-b", 1)
			approvals := &artifactApprovals{
				unapproved: map[string]domain.HumanApproval{"plan.md": domain.ApprovalAbsent},
				limit:      3,
			}

			r.start(t, approvals)

			review := r.requireRequests(t, 2)[1]
			requirePaths(t, "input_artifacts", review.InputArtifacts, "plan.md")
			requirePaths(t, "output_artifacts", review.OutputArtifacts, "plan.md")
		})
	}
}

func TestSession_HITLReviewRedispatch_KeepsTheOriginalConstraints(t *testing.T) {
	r := newReviewRun(t, domain.ExecutionModeOrchestrated)
	queueSuccesses(r.f, "agent-a", 2)

	r.start(t, unapprovedOnFirstAttemptOnly())

	reqs := r.requireRequests(t, 2)
	if reqs[0].Constraints != consultConstraints {
		t.Fatalf("want the original dispatch to carry the constraints, got %q", reqs[0].Constraints)
	}
	requireReviewOnly(t, reqs[1])
	if reqs[1].Constraints != consultConstraints {
		t.Errorf("want the constraints unchanged, got %q", reqs[1].Constraints)
	}
}

func TestSession_HITLReviewRedispatch_BypassSendsTheReviewRequestAgain(t *testing.T) {
	for _, p := range reviewPaths {
		t.Run(p.name, func(t *testing.T) {
			r := newReviewRun(t, p.mode)
			r.f.Queue("agent-a", successEntry("plan"), rawTextEntry(), successEntry("reviewed"))
			queueSuccesses(r.f, "agent-b", 1)

			r.start(t, unapprovedOnFirstAttemptOnly())

			reqs := r.requireRequests(t, 3)
			requireReviewOnly(t, reqs[1])
			want := reqs[1]
			want.AgentInstanceID = reqs[2].AgentInstanceID
			if reqs[2].AgentInstanceID == reqs[1].AgentInstanceID || !reflect.DeepEqual(reqs[2], want) {
				t.Errorf("want the bypass to re-send the request under a new instance\n got: %+v\nsent: %+v", reqs[2], reqs[1])
			}
		})
	}
}
