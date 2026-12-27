package runner_test

// Replies still held when a run ends are taken from run state into the
// evidence. One that waited for nothing, in a run that ended normally, was
// never delivered by the tool and is recorded as its failure.

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	"mosaic-agent-test/internal/domain"
	"mosaic-agent-test/internal/evaluate"
	"mosaic-agent-test/internal/runner"
	"mosaic-agent-test/internal/runstate"
)

func trackedAgent(seq int, agent string, state domain.DispatchState, output string) domain.TrackedDispatch {
	return domain.TrackedDispatch{
		Seq:              seq,
		CorrelationToken: agent + "-token",
		Identity:         domain.CollaboratorIdentity{ToolName: "Task", AgentIdentity: agent},
		Message:          domain.TaskMessage{OutputArtifacts: []string{output}, Extraction: domain.ExtractionParsed},
		State:            state,
		StartedAt:        time.Date(2026, 8, 7, 12, 0, seq, 0, time.UTC),
	}
}

func waitingFor(event domain.ReleaseEvent, d domain.TrackedDispatch) domain.TrackedDispatch {
	d.ReleaseWhen = &domain.ReleaseCondition{
		Event: event,
		Dispatches: []domain.DispatchSelector{{
			Identity: domain.CollaboratorIdentity{ToolName: "Task", AgentIdentity: "planner"},
			Artifact: domain.ArtifactRef{Direction: domain.ArtifactOutput, Spellings: []string{"billing.md"}},
		}},
	}
	return d
}

// runLeaving runs one attempt whose subject leaves the given dispatches in run
// state and ends as result says.
func runLeaving(t *testing.T, result domain.SubjectResult, dispatches ...domain.TrackedDispatch) domain.RunEvidence {
	t.Helper()
	h := newHarness(t)
	h.Launcher.launchFn = func(context.Context, domain.SpawnPlan) (domain.SubjectResult, error) {
		store := runstate.NewStore(h.Adapter.lastProvisionReq.Sandbox.ControlDir, h.Clock)
		_, err := store.Update(func(s domain.RunState) (domain.RunState, error) {
			return s.Apply(domain.StateDelta{TrackDispatches: dispatches}), nil
		})
		return result, err
	}

	var evidence domain.RunEvidence
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_, err := runner.Run(ctx, h.Deps, newRequest("held"), func(ev domain.RunEvidence) domain.TestResult {
		evidence = ev
		return evaluate.Evaluate(ev)
	})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	return evidence
}

var completed = domain.SubjectResult{Disposition: domain.DispositionCompleted}

func TestRun_HeldReplies_AreOnlyTheWaitingDispatches(t *testing.T) {
	ev := runLeaving(t, completed,
		trackedAgent(1, "writer", domain.DispatchDelivered, "a.md"),
		trackedAgent(2, "editor", domain.DispatchRefused, "b.md"),
		trackedAgent(3, "checker", domain.DispatchFailed, "c.md"),
		waitingFor(domain.ReleaseOnFinished, trackedAgent(4, "reviewer", domain.DispatchWaiting, "d.md")),
	)

	held := ev.Residue.Held
	if len(held) != 1 || held[0].Seq != 4 || held[0].Identity.AgentIdentity != "reviewer" {
		t.Fatalf("Held = %+v, want only the reviewer's dispatch 4", held)
	}
	for _, want := range []string{"finished", "planner", "billing.md"} {
		if !strings.Contains(held[0].Awaiting, want) {
			t.Errorf("Awaiting %q does not contain %q", held[0].Awaiting, want)
		}
	}
	if causes := faultCausesOf(ev); len(causes) != 0 {
		t.Errorf("fault causes = %v, want none for a reply that waits for an event", causes)
	}
}

func TestRun_ReplyThatWaitedForNothingAndWasNeverCollected_IsAFault(t *testing.T) {
	cases := map[string][]domain.TrackedDispatch{
		"no condition": {trackedAgent(1, "writer", domain.DispatchWaiting, "a.md")},
		"condition already met": {
			trackedAgent(1, "planner", domain.DispatchDelivered, "billing.md"),
			waitingFor(domain.ReleaseOnFinished, trackedAgent(2, "writer", domain.DispatchWaiting, "a.md")),
		},
	}
	for name, dispatches := range cases {
		t.Run(name, func(t *testing.T) {
			ev := runLeaving(t, completed, dispatches...)

			if len(ev.Residue.Held) != 1 || ev.Residue.Held[0].Awaiting != "" {
				t.Errorf("Held = %+v, want one reply waiting for nothing", ev.Residue.Held)
			}
			if causes := faultCausesOf(ev); len(causes) != 1 || !strings.Contains(causes[0], "writer") {
				t.Errorf("fault causes = %v, want one naming the writer's reply", causes)
			}
			result := evaluate.Evaluate(ev)
			if got := evaluate.ExclusionOf(result); got != domain.ExclusionInfrastructure {
				t.Errorf("exclusion = %q, want %q", got, domain.ExclusionInfrastructure)
			}
			if !slices.Contains(result.Reasons, domain.ReasonInfrastructure) ||
				slices.Contains(result.Reasons, domain.ReasonReplyHeld) ||
				slices.Contains(result.Reasons, domain.ReasonAssertion) {
				t.Errorf("Reasons = %v, want INFRASTRUCTURE without REPLY_HELD or ASSERTION", result.Reasons)
			}
		})
	}
}

func TestRun_AwaitingNamesTheMatchNumber(t *testing.T) {
	held := waitingFor(domain.ReleaseOnStarted, trackedAgent(1, "reviewer", domain.DispatchWaiting, "d.md"))
	held.ReleaseWhen.Dispatches[0].Match = 2

	ev := runLeaving(t, completed, held)

	if len(ev.Residue.Held) != 1 || !strings.Contains(ev.Residue.Held[0].Awaiting, "2") {
		t.Errorf("Held = %+v, want Awaiting to name the second match", ev.Residue.Held)
	}
}

func TestRun_UncollectedReplyInARunThatDidNotEndNormally_IsNoFault(t *testing.T) {
	cases := map[string]domain.SubjectResult{
		"timeout":       {Disposition: domain.DispositionTimedOut},
		"early stop":    {Disposition: domain.DispositionEarlyExit},
		"non-zero exit": {Disposition: domain.DispositionCompleted, ExitCode: 1},
	}
	for name, result := range cases {
		t.Run(name, func(t *testing.T) {
			ev := runLeaving(t, result, trackedAgent(1, "writer", domain.DispatchWaiting, "a.md"))

			if len(ev.Residue.Held) != 1 {
				t.Errorf("Held = %+v, want the writer's reply", ev.Residue.Held)
			}
			if causes := faultCausesOf(ev); len(causes) != 0 {
				t.Errorf("fault causes = %v, want none", causes)
			}
		})
	}
}
