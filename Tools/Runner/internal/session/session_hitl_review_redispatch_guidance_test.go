package session_test

// Tests of standing guidance on the HITL gate re-dispatch: the engine-routed
// one carries the guidance in effect exactly once in each field, the
// consultant-routed one carries none.

import (
	"context"
	"testing"

	"mosaic-run/internal/domain"
)

// newReviewGuidanceRig is a guidance rig on the hitl-multi workflow with the
// saved guidance preloaded and the given approval reader.
func newReviewGuidanceRig(t *testing.T, approvals domain.ApprovalReader) *guidanceRig {
	t.Helper()
	g := newGuidanceRig(t, "hitl-multi-orch.md", "agent-a", "agent-b")
	g.approvals = approvals
	g.rebuild()
	g.files.preload(g.runFolder, savedGuidanceValue)
	g.consult.queueStop("stop here")
	return g
}

// requireGuidedReview asserts that req is the review request with want
// appended once to each field.
func requireGuidedReview(t *testing.T, req domain.ProtocolRequest, want domain.Guidance) {
	t.Helper()
	if wantTask := reviewOnlyTask + "\n\n" + want.TaskDescription; req.TaskDescription != wantTask {
		t.Errorf("want task description %q, got %q", wantTask, req.TaskDescription)
	}
	if req.Constraints != want.Constraints {
		t.Errorf("want constraints %q, got %q", want.Constraints, req.Constraints)
	}
}

func TestSession_HITLReviewRedispatch_EngineRouted_CarriesStandingGuidanceOnce(t *testing.T) {
	g := newReviewGuidanceRig(t, twoUnapproved())
	g.queueOKTimes("agent-a", 2)

	_, _ = g.ses.Start(context.Background(), g.autoConfig("linear"))

	reqs := g.requestsFor("agent-a")
	if len(reqs) != 2 {
		t.Fatalf("want the dispatch and one re-dispatch of agent-a, got %d", len(reqs))
	}
	requireGuidedReview(t, reqs[1], savedGuidanceValue)
}

func TestSession_HITLReviewRedispatch_EngineRouted_UsesGuidanceEditedDuringTheOriginalDispatch(t *testing.T) {
	g := newReviewGuidanceRig(t, twoUnapproved())
	var updateErr error
	g.onFirstDispatch(func() { updateErr = updateFrom(g.live, editedInRun) })
	g.queueOKTimes("agent-a", 2)

	_, _ = g.ses.Start(context.Background(), g.autoConfig("linear"))

	if updateErr != nil {
		t.Fatalf("want the update during the run to succeed, got %v", updateErr)
	}
	reqs := g.requestsFor("agent-a")
	if len(reqs) != 2 {
		t.Fatalf("want the dispatch and one re-dispatch of agent-a, got %d", len(reqs))
	}
	requireGuidedReview(t, reqs[1], editedInRun)
}

func TestSession_HITLReviewRedispatch_ConsultantRouted_CarriesNoStandingGuidance(t *testing.T) {
	// The first attempt passes the gate but is BLOCKED, so the consultant
	// dispatches agent-a again in the run that holds standing guidance.
	approvals := &approvedThenUnapproved{approvedReads: 3}
	g := newReviewGuidanceRig(t, approvals)
	g.consult.instructions, g.consult.errors = nil, nil
	g.consult.queueDispatch("agent-a", consultTask, 0)
	g.consult.queueStop("stop here")
	g.adapter.Queue("agent-a",
		statusEntry(domain.StatusBLOCKED, domain.ErrorCode("E100"), "cannot proceed"),
		successEntry("plan"), successEntry("reviewed"))

	_, _ = g.ses.Start(context.Background(), g.autoConfig("linear"))

	reqs := g.requestsFor("agent-a")
	if len(reqs) != 3 {
		t.Fatalf("want engine dispatch, consultant dispatch and re-dispatch of agent-a, got %d", len(reqs))
	}
	if reqs[2].TaskDescription != reviewOnlyTask {
		t.Errorf("want the review-only task without guidance, got %q", reqs[2].TaskDescription)
	}
	if reqs[2].Constraints != "" {
		t.Errorf("want no constraints, got %q", reqs[2].Constraints)
	}
}

// approvedThenUnapproved approves the first approvedReads reads and nothing
// after them.
type approvedThenUnapproved struct {
	approvedReads int
	reads         int
}

func (a *approvedThenUnapproved) ReadApproval(context.Context, string) domain.HumanApproval {
	a.reads++
	if a.reads <= a.approvedReads {
		return domain.ApprovalTrue
	}
	return domain.ApprovalFalse
}
