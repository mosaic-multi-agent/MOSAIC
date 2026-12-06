package session_test

// Tests that the follow-up agent retry of a writer inside a block whose
// schedule is still defective is not taken over by a pending in-run
// manual-dispatch request: the retry continues the schedule-defect repair, runs
// over the block's last accepted schedule, and the request waits for the
// decision after it. (The schedule-defect and HITL repair re-dispatches
// themselves are covered with the mechanical follow-up tests.)

import (
	"context"
	"slices"
	"testing"

	"mosaic-run/internal/deviation"
	"mosaic-run/internal/domain"
	"mosaic-run/internal/harness"
	"mosaic-run/internal/session"
)

// defectiveBlockWriterRig is the produced-schedule workflow with an in-block
// writer. The planner writes a valid schedule; the worker's first dispatch
// writes a duplicate-ID schedule, so its schedule-defect re-dispatch replies
// with res, and the engine then retries the worker (third worker dispatch),
// which writes the corrected schedule. The in-run request is made just before
// the worker's first dispatch; the dialogue picks the planner row.
func defectiveBlockWriterRig(t *testing.T, res harness.ScriptedEntry) (*blockRig, *inRunRig) {
	t.Helper()
	rig := newBlockRig(t, "writer-produced-orch.md", nil, "planner", "worker", "closer")
	rig.queueProducer("planner", "planned", runFileWrite("Plan.md", okSchedule("A")))
	rig.queueProducer("worker", "worked A", runFileWrite("Plan.md", dupSchedule()))
	rig.adapter.Queue("worker", res)
	rig.queueProducer("worker", "worked A again", runFileWrite("Plan.md", okSchedule("A", "B")))
	rig.queueOKTimes("worker", 4)
	rig.queueOKTimes("planner", 3)
	rig.queueOKTimes("closer", 3)

	flag := &requestFlag{}
	probe := &inRunRig{flag: flag, user: linearDialogue(t, "1", "plan again")}
	opened := false
	before := &beforeInvokeHarness{delegate: rig.adapter, before: func(id string) {
		probe.dialogueOpenAtInvoke = append(probe.dialogueOpenAtInvoke, probe.user.rowQuestions() > 0)
		if id == "worker" && !opened {
			opened = true
			flag.request()
		}
	}}
	rig.ses = session.New(session.Deps{
		Harness: before, Store: rig.store, Clock: fixedClock{t: epoch},
		Interact: &noopInteraction{}, Routing: rig.consult,
		Manual:                    &deviation.ManualResolver{Interact: probe.user},
		TakeManualDispatchRequest: flag.take,
	})
	return rig, probe
}

func TestSession_InRunManual_InBlockWriterRetryOverTheDefectiveSchedule_RunsBeforeTheDialogueOpens(t *testing.T) {
	results := []struct {
		name  string
		entry harness.ScriptedEntry
	}{
		{"PARTIALLY_DONE", statusEntry(domain.StatusPARTIALLY_DONE, domain.ErrorNone, "half done")},
		{"E501", e501Entry()},
		{"HARNESS_ERROR", failEntry("harness: subprocess timed out")},
	}
	for _, res := range results {
		for _, mode := range sdAutoModes {
			t.Run(res.name+"/"+string(mode), func(t *testing.T) {
				rig, probe := defectiveBlockWriterRig(t, res.entry)

				_, _ = rig.ses.Start(context.Background(), rig.config("writer-produced", mode))

				want := []string{"planner", "worker", "worker", "worker", "planner"}
				order := rig.dispatchOrder()
				if len(order) < len(want) || !slices.Equal(order[:len(want)], want) {
					t.Fatalf("want the defect re-dispatch and the writer's retry, then the dialogue's planner: %v, got %v", want, order)
				}
				wantOpen := []bool{false, false, false, false, true}
				if len(probe.dialogueOpenAtInvoke) < len(wantOpen) || !slices.Equal(probe.dialogueOpenAtInvoke[:len(wantOpen)], wantOpen) {
					t.Errorf("want the dialogue to open only after the writer's retry: %v, got %v", wantOpen, probe.dialogueOpenAtInvoke)
				}
				if n := probe.user.rowQuestions(); n != 1 {
					t.Errorf("want one dialogue for one request, got %d", n)
				}
			})
		}
	}
}
