package session_test

// Tests that the Execution Log rows of a HITL gate re-dispatch and its bypass
// keep the original inputs, so that a resume reruns the row's normal task with
// them rather than the review-only request.

import (
	"context"
	"strings"
	"testing"

	"mosaic-run/internal/domain"
	"mosaic-run/internal/harness"
	"mosaic-run/internal/session"
)

const originalInputs = "requirements.md, context.md"

// unapprovedEnding is one way a run can end with the review unapproved.
type unapprovedEnding struct {
	name string
	// entries are the scripted replies of agent-a that reach the mock.
	entries []harness.ScriptedEntry
	// forceStopAt is the agent-a invocation that is force-stopped, or 0.
	forceStopAt int
	wantRows    int
}

func unapprovedEndings() []unapprovedEnding {
	return []unapprovedEnding{
		{name: "escalated", wantRows: 2,
			entries: []harness.ScriptedEntry{successEntry("plan"), successEntry("still unapproved")}},
		{name: "harness error", wantRows: 2,
			entries: []harness.ScriptedEntry{successEntry("plan"), failEntry("harness: subprocess timed out")}},
		{name: "rejected bypass", wantRows: 3,
			entries: []harness.ScriptedEntry{successEntry("plan"), rawTextEntry(), successEntry("still unapproved")}},
		{name: "failed bypass", wantRows: 3,
			entries: []harness.ScriptedEntry{successEntry("plan"), rawTextEntry(), rawTextEntry()}},
		{name: "force-stopped re-dispatch", wantRows: 2, forceStopAt: 2,
			entries: []harness.ScriptedEntry{successEntry("plan")}},
		{name: "force-stopped bypass", wantRows: 3, forceStopAt: 3,
			entries: []harness.ScriptedEntry{successEntry("plan"), rawTextEntry()}},
	}
}

// endUnapproved runs r until it ends the way e describes.
func endUnapproved(t *testing.T, r *reviewRun, e unapprovedEnding) {
	t.Helper()
	r.f.Queue("agent-a", e.entries...)
	deps := r.deps(twoUnapproved())
	if e.forceStopAt > 0 {
		win := &forceWindow{}
		r.harness.delegate = newBlockingHarness(r.f, win, "agent-a", e.forceStopAt)
		deps.ForceStop = win
		deps.Interact = &choiceUser{option: domain.ForceStopNextStop}
	}
	got, err := session.New(deps).Start(context.Background(), r.config())
	if err != nil {
		t.Fatalf("Start: %v", err)
	}
	want := domain.RunStoppedByConsultant
	if e.forceStopAt > 0 {
		want = domain.RunStopped
	}
	if got.Status != want {
		t.Fatalf("want the run to end %q, got %q (%q)", want, got.Status, got.Message)
	}
}

// requireOriginalInputsOnRows asserts that every agent-a row records the
// inputs of the first attempt.
func requireOriginalInputsOnRows(t *testing.T, r *reviewRun, wantRows int) {
	t.Helper()
	rows := r.logRows(t, "agent-a")
	if len(rows) != wantRows {
		t.Fatalf("want %d agent-a rows, got %d: %+v", wantRows, len(rows), rows)
	}
	for _, row := range rows {
		requirePaths(t, "Inputs of "+row.Agent, strings.Split(row.Inputs, ", "), strings.Split(originalInputs, ", ")...)
	}
}

// requireResumeRerunsTheRowTask resumes r and checks the first dispatch.
func requireResumeRerunsTheRowTask(t *testing.T, r *reviewRun) {
	t.Helper()
	f := harness.NewMockAdapter()
	queueSuccesses(f, "agent-a", 1)
	queueSuccesses(f, "agent-b", 1)
	r.harness = &recordingHarness{delegate: f}
	r.consultant = &scriptedRoutingConsultant{}
	r.consultant.queueStop("stop here")
	cfg := r.config()
	cfg.IsNewRun = false

	_, err := session.New(r.deps(&artifactApprovals{})).Start(context.Background(), cfg)

	if err != nil {
		t.Fatalf("resume: %v", err)
	}
	resumed := r.requireRequests(t, 1)[0]
	requirePaths(t, "resumed input_artifacts", resumed.InputArtifacts, "requirements.md", "context.md")
	requirePaths(t, "resumed output_artifacts", resumed.OutputArtifacts, "plan.md", "notes.md", "extra.md")
	if resumed.TaskDescription != domain.GenericTaskDescription {
		t.Errorf("want the row's normal task %q, got %q", domain.GenericTaskDescription, resumed.TaskDescription)
	}
	if !resumed.HumanInTheLoop {
		t.Error("want the resumed dispatch to carry the row's HITL")
	}
}

func TestSession_HITLReviewRedispatch_EndingUnapproved_ResumesTheNormalTaskWithOriginalInputs(t *testing.T) {
	for _, p := range reviewPaths {
		for _, e := range unapprovedEndings() {
			t.Run(p.name+"/"+e.name, func(t *testing.T) {
				r := newReviewRun(t, p.mode)

				endUnapproved(t, r, e)

				requireReviewOnly(t, r.requireRequests(t, 2)[1])
				requireOriginalInputsOnRows(t, r, e.wantRows)
				requireResumeRerunsTheRowTask(t, r)
			})
		}
	}
}

func TestSession_HITLReviewRedispatch_Accepted_RowsKeepTheOriginalInputs(t *testing.T) {
	accepted := []unapprovedEnding{
		{name: "re-dispatch", wantRows: 2,
			entries: []harness.ScriptedEntry{successEntry("plan"), successEntry("reviewed")}},
		{name: "bypass", wantRows: 3,
			entries: []harness.ScriptedEntry{successEntry("plan"), rawTextEntry(), successEntry("reviewed")}},
	}
	for _, p := range reviewPaths {
		for _, e := range accepted {
			t.Run(p.name+"/"+e.name, func(t *testing.T) {
				r := newReviewRun(t, p.mode)
				r.f.Queue("agent-a", e.entries...)
				queueSuccesses(r.f, "agent-b", 1)

				r.start(t, unapprovedOnFirstAttemptOnly())

				requireReviewOnly(t, r.requireRequests(t, 2)[1])
				requireOriginalInputsOnRows(t, r, e.wantRows)
			})
		}
	}
}
