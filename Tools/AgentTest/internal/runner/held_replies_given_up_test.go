package runner_test

// A fault file that says the harness gave up waiting for a held reply is a held
// reply of the subject, not a failure of the tool: the run fails, counts and is
// not repeated.
//
// The file form is written literally: it is what the plugin, which is not Go
// code, puts on disk.

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"mosaic-agent-test/internal/domain"
	"mosaic-agent-test/internal/evaluate"
	"mosaic-agent-test/internal/runner"
)

// selectedModelObserved reports the selected subject model as observed, so that
// a run is not excluded for missing model evidence.
type selectedModelObserved struct{}

func (selectedModelObserved) ObservedSubjectModels(
	context.Context, domain.ObservedModelQuery,
) (domain.ObservedModelEvidence, error) {
	return domain.ObservedModelEvidence{Models: []string{defaultSubjectModel}}, nil
}

func gaveUpFile(token string) string {
	data, _ := json.Marshal(map[string]any{
		"token": token, "cause": "the wait was ended", "gave_up_waiting": true,
	})
	return string(data)
}

// heldReviewer is a dispatch whose reply waits for the planner to finish.
func heldReviewer(state domain.DispatchState) domain.TrackedDispatch {
	return waitingFor(domain.ReleaseOnFinished, trackedAgent(2, "reviewer", state, "d.md"))
}

// leaving arranges the run state of a run to hold the dispatches.
func leaving(dispatches ...domain.TrackedDispatch) func(*harness, domain.Sandbox) error {
	return func(h *harness, sb domain.Sandbox) error {
		return trackInRunState(h, sb, dispatches...)
	}
}

// reviewerGivenUp is a run in which the harness gave up on the reviewer.
func reviewerGivenUp(dispatches ...domain.TrackedDispatch) faultRun {
	return faultRun{
		files:   map[string]string{"one.json": gaveUpFile("reviewer-token")},
		prepare: leaving(dispatches...),
	}
}

// assertHeldByTheSubject checks that the run failed for the held reply alone,
// counts and needs no retry.
func assertHeldByTheSubject(t *testing.T, result domain.TestResult) {
	t.Helper()
	if result.Verdict != domain.VerdictFail || !slices.Contains(result.Reasons, domain.ReasonReplyHeld) {
		t.Errorf("verdict, reasons = %q, %v, want FAIL with REPLY_HELD", result.Verdict, result.Reasons)
	}
	if slices.Contains(result.Reasons, domain.ReasonInfrastructure) {
		t.Errorf("reasons = %v, want no INFRASTRUCTURE", result.Reasons)
	}
	if got := evaluate.ExclusionOf(result); got != "" {
		t.Errorf("exclusion = %q, want the run counted", got)
	}
	if evaluate.NeedsRetry(result) {
		t.Error("NeedsRetry = true, want the run not repeated")
	}
}

// assertReviewerGivenUp checks that the evidence holds the reviewer's reply
// once, given up, and names what it waited for.
func assertReviewerGivenUp(t *testing.T, ev domain.RunEvidence) {
	t.Helper()
	held := ev.Residue.Held
	if len(held) != 1 || held[0].Seq != 2 || held[0].Identity.AgentIdentity != "reviewer" || !held[0].GivenUp {
		t.Fatalf("Held = %+v, want the reviewer's dispatch 2 once, given up", held)
	}
	for _, want := range []string{"finished", "planner", "billing.md"} {
		if !strings.Contains(held[0].Awaiting, want) {
			t.Errorf("Awaiting %q does not contain %q", held[0].Awaiting, want)
		}
	}
}

func TestRun_GivenUpReply_IsAHeldReplyOfTheSubject(t *testing.T) {
	// Depending on what the host reports for the ended subagent, the dispatch
	// may no longer be waiting when the run ends.
	states := []domain.DispatchState{domain.DispatchWaiting, domain.DispatchDelivered, domain.DispatchFailed}
	for adapter := range faultAdapters {
		for _, state := range states {
			t.Run(adapter+"/"+string(state), func(t *testing.T) {
				result, ev := runWithFaults(t, adapter, reviewerGivenUp(heldReviewer(state)))

				assertReviewerGivenUp(t, ev)
				assertHeldByTheSubject(t, result)
				if records := faultRecordsOf(ev); len(records) != 0 {
					t.Errorf("fault records = %+v, want none", records)
				}
				if ev.SubjectResult.Disposition != domain.DispositionCompleted {
					t.Errorf("disposition = %q, want it unchanged", ev.SubjectResult.Disposition)
				}
				var details []string
				for _, c := range result.Conditions {
					if c.Kind == domain.ConditionReplyHeld {
						details = append(details, c.Detail)
					}
				}
				if len(details) != 1 || !strings.Contains(details[0], "billing.md") {
					t.Errorf("reply_held conditions = %q, want one naming the awaited dispatch", details)
				}
			})
		}
	}
}

// The orchestrator may start the awaited dispatch only after the harness gave
// up: the condition is judged as it was then.
func TestRun_GivenUpReply_WhoseEventHappenedLater_IsStillHeld(t *testing.T) {
	planner := trackedAgent(3, "planner", domain.DispatchDelivered, "billing.md")

	result, ev := runWithFaults(t, "without plugin status",
		reviewerGivenUp(heldReviewer(domain.DispatchWaiting), planner))

	assertReviewerGivenUp(t, ev)
	assertHeldByTheSubject(t, result)
}

func TestRun_SeveralGivenUpReplies_AreEachHeldOnce(t *testing.T) {
	editor := waitingFor(domain.ReleaseOnStarted, trackedAgent(4, "editor", domain.DispatchWaiting, "e.md"))

	result, ev := runWithFaults(t, "without plugin status", faultRun{
		files: map[string]string{
			"one.json": gaveUpFile("reviewer-token"),
			"two.json": gaveUpFile("editor-token"),
		},
		prepare: leaving(heldReviewer(domain.DispatchWaiting), editor),
	})

	var seqs []int
	for _, h := range ev.Residue.Held {
		if h.GivenUp && h.Awaiting != "" {
			seqs = append(seqs, h.Seq)
		}
	}
	slices.Sort(seqs)
	if len(ev.Residue.Held) != 2 || !slices.Equal(seqs, []int{2, 4}) {
		t.Errorf("Held = %+v, want dispatches 2 and 4 given up", ev.Residue.Held)
	}
	assertHeldByTheSubject(t, result)
}

func TestRun_GivenUpReply_HoweverTheRunEnded_CountsAndIsNotRepeated(t *testing.T) {
	cases := map[string]struct {
		run         faultRun
		wantTimeout bool
	}{
		"non-zero exit": {faultRun{ending: endingWith(domain.SubjectResult{
			Disposition: domain.DispositionCompleted, ExitCode: 1})}, false},
		"timeout": {faultRun{ending: runOutOfTime, request: withShortTimeout}, true},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			run := reviewerGivenUp(heldReviewer(domain.DispatchWaiting))
			run.ending, run.request = tc.run.ending, tc.run.request

			result, ev := runWithFaults(t, "without plugin status", run)

			assertReviewerGivenUp(t, ev)
			assertHeldByTheSubject(t, result)
			if got := slices.Contains(result.Reasons, domain.ReasonTimeout); got != tc.wantTimeout {
				t.Errorf("reasons = %v, TIMEOUT wanted: %v", result.Reasons, tc.wantTimeout)
			}
			aggregate := evaluate.Aggregate([]domain.TestResult{result},
				domain.RepetitionPolicy{Repetitions: 1, PassRate: 1.0})
			if aggregate.Verdict != domain.VerdictFail || aggregate.Counted != 1 || aggregate.Passed != 0 {
				t.Errorf("verdict, counted, passed = %q, %d, %d, want FAIL, 1, 0",
					aggregate.Verdict, aggregate.Counted, aggregate.Passed)
			}
		})
	}
}

func TestRun_GivenUpReply_DoesNotLetANegativeTestPass(t *testing.T) {
	run := reviewerGivenUp(heldReviewer(domain.DispatchWaiting))
	run.request = func(req *runner.Request) {
		req.Test.Definition.Negative = true
		req.Test.Definition.Assertions.ArtifactCreated = []string{"never-written.md"}
	}

	result, _ := runWithFaults(t, "without plugin status", run)

	assertHeldByTheSubject(t, result)
}

func TestRun_GivenUpReplyBesideAnotherFault_IsAToolError(t *testing.T) {
	run := reviewerGivenUp(heldReviewer(domain.DispatchWaiting))
	run.files["two.json"] = faultFile("other-token", "reply program crashed")

	result, ev := runWithFaults(t, "without plugin status", run)

	assertReviewerGivenUp(t, ev)
	assertFailedByTheTool(t, result, "reply program crashed")
	assertExcludedAsInfrastructure(t, result)
	if slices.Contains(result.Reasons, domain.ReasonReplyHeld) {
		t.Errorf("reasons = %v, want no REPLY_HELD", result.Reasons)
	}
}

// A release call that failed is a failure of the tool, also while the reply's
// event had not happened.
func TestRun_UnmarkedFaultWhileAReplyWasHeld_IsAToolError(t *testing.T) {
	result, ev := runWithFaults(t, "without plugin status", faultRun{
		files:   map[string]string{"one.json": faultFile("reviewer-token", "release call exited with 1")},
		prepare: leaving(heldReviewer(domain.DispatchWaiting)),
	})

	assertFailedByTheTool(t, result, "release call exited with 1")
	assertExcludedAsInfrastructure(t, result)
	for _, h := range ev.Residue.Held {
		if h.GivenUp {
			t.Errorf("Held = %+v, want none given up", ev.Residue.Held)
		}
	}
}

// A marked file that cannot be tied to a reply that waited for an event is a
// failure of the tool.
func TestRun_GivenUpFileWithoutAnAwaitedEvent_IsAToolError(t *testing.T) {
	cases := map[string]faultRun{
		"reply waited for no event": reviewerGivenUp(
			trackedAgent(2, "reviewer", domain.DispatchWaiting, "d.md")),
		"token unknown to run state": reviewerGivenUp(
			trackedAgent(1, "writer", domain.DispatchDelivered, "a.md")),
		"run state cannot be read": {
			files: map[string]string{"one.json": gaveUpFile("reviewer-token")},
			prepare: func(_ *harness, sb domain.Sandbox) error {
				return os.WriteFile(filepath.Join(sb.ControlDir, domain.StateFileName), []byte("{"), 0o644)
			},
		},
	}
	for name, run := range cases {
		t.Run(name, func(t *testing.T) {
			run.ending = func(context.Context, domain.SpawnPlan) (domain.SubjectResult, error) {
				return completed, nil
			}

			result, _ := runWithFaults(t, "without plugin status", run)

			assertFailedByTheTool(t, result)
			assertExcludedAsInfrastructure(t, result)
			if slices.Contains(result.Reasons, domain.ReasonReplyHeld) {
				t.Errorf("reasons = %v, want no REPLY_HELD", result.Reasons)
			}
		})
	}
}
