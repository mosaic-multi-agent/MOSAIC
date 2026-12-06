package session_test

// Tests of the raw-text bypass cases the in-run manual-dispatch request does
// not take over or answers differently: the bypass of a HITL repair re-dispatch
// still runs before the dialogue opens, and a harness error with no routing
// consultant in an auto mode opens the dialogue for a pending request instead
// of ending the run.

import (
	"context"
	"slices"
	"strings"
	"testing"

	"mosaic-run/internal/domain"
	"mosaic-run/internal/harness"
)

func TestSession_InRunManual_HITLRepairBypass_RunsBeforeTheDialogueOpens(t *testing.T) {
	for _, mode := range autoModes {
		t.Run(string(mode), func(t *testing.T) {
			approvals := &switchingApprovalReader{firstApproval: domain.ApprovalFalse, restApproval: domain.ApprovalTrue}
			rig := inRunHITLRig(t, linearDialogue(t, "1", "redo"), approvals, nil)
			// first reply, the repair re-dispatch (unparseable), its bypass, the dialogue's agent-a
			rig.f.Queue("agent-a", okEntry(), bypassCases()[0].first, okEntry(), okEntry())
			rig.queueOK("agent-b", 1)
			rig.requestOnceAt("agent-a")

			got, err := rig.ses.Start(context.Background(), configForMode(rig.orchPath, mode))

			requireRunStatus(t, got, err, domain.RunCompleted)
			if want := []string{"agent-a", "agent-a", "agent-a", "agent-a", "agent-b"}; !slices.Equal(invokedAgents(rig.f), want) {
				t.Fatalf("want the repair, its bypass, then the dialogue's agent-a, then agent-b: %v, got %v", want, invokedAgents(rig.f))
			}
			if want := []bool{false, false, false, true, true}; !slices.Equal(rig.dialogueOpenAtInvoke, want) {
				t.Errorf("want the dialogue to open only after the repair bypass: %v, got %v", want, rig.dialogueOpenAtInvoke)
			}
			if n := rig.user.rowQuestions(); n != 1 {
				t.Errorf("want one dialogue for one request, got %d", n)
			}
		})
	}
}

// noConsultantCase scripts a first reply of agent-a that is a harness error:
// one that is not an unparseable answer, and one that is.
type noConsultantCase struct {
	name  string
	first harness.ScriptedEntry
}

func noConsultantCases() []noConsultantCase {
	return []noConsultantCase{
		{"timeout", failEntry("harness: subprocess timed out")},
		{"unparseable", bypassCases()[0].first},
	}
}

// noConsultantRig is the linear workflow whose routing consultant is not
// configured and whose agent-a first replies with c.first, then succeeds.
func noConsultantRig(t *testing.T, user *manualUser, c noConsultantCase, request bool) *inRunRig {
	t.Helper()
	rig := newInRunRig(t, user, inRunOptions{fixture: "linear-orch.md", agents: linearAgents})
	rig.f.Queue("agent-a", c.first, okEntry())
	rig.queueOK("agent-b", 1)
	if request {
		rig.requestOnceBefore("agent-a")
	}
	return rig
}

func TestSession_InRunManual_HarnessErrorWithoutConsultant_DialogueOpensInsteadOfTheRunEnding(t *testing.T) {
	for _, c := range noConsultantCases() {
		for _, mode := range autoModes {
			t.Run(c.name+"/"+string(mode), func(t *testing.T) {
				rig := noConsultantRig(t, linearDialogue(t, "1", "redo it myself"), c, true)

				got, err := rig.ses.Start(context.Background(), configForMode(rig.orchPath, mode))

				requireRunStatus(t, got, err, domain.RunCompleted)
				if want := []string{"agent-a", "agent-a", "agent-b"}; !slices.Equal(invokedAgents(rig.f), want) {
					t.Fatalf("want the dialogue's agent-a, then agent-b, and no bypass: %v, got %v", want, invokedAgents(rig.f))
				}
				if want := []bool{false, true, true}; !slices.Equal(rig.dialogueOpenAtInvoke, want) {
					t.Errorf("want the dialogue open before the second dispatch: %v, got %v", want, rig.dialogueOpenAtInvoke)
				}
				if got := invocationTask(rig, 1); got != "redo it myself" {
					t.Errorf("want the second dispatch to carry the dialogue's task, got %q", got)
				}
				if n := rig.user.rowQuestions(); n != 1 {
					t.Errorf("want one dialogue for one request, got %d", n)
				}
				if rig.flag.isPending() {
					t.Error("want the request consumed")
				}
				requireHarnessFailureStep(t, rig.store, "failed attempt before the dialogue")
				requireFields(t, appliedEntry(t, rig), map[string]string{
					"request": string(domain.InRunRequestManualDispatch), "decision": "routing_consultation", "kind": "non-success-status",
				})
			})
		}
	}
}

func TestSession_InRunManual_HarnessErrorWithoutConsultant_CancelEndsTheRunAsWithoutTheRequest(t *testing.T) {
	for _, c := range noConsultantCases() {
		for _, mode := range autoModes {
			t.Run(c.name+"/"+string(mode), func(t *testing.T) {
				rig := noConsultantRig(t, newManualUser(t), c, true) // unscripted dialogue: Esc

				got, err := rig.ses.Start(context.Background(), configForMode(rig.orchPath, mode))

				requireRunStatus(t, got, err, domain.RunDeviationUnresolved)
				if !strings.Contains(got.Message, "no routing consultant") {
					t.Errorf("want the message of the run without a consultant, got %q", got.Message)
				}
				if want := []string{"agent-a"}; !slices.Equal(invokedAgents(rig.f), want) {
					t.Errorf("want no dispatch after the cancel, no bypass: %v, got %v", want, invokedAgents(rig.f))
				}
				if n := rig.user.rowQuestions(); n != 1 {
					t.Errorf("want the dialogue opened once, got %d", n)
				}
				if rig.flag.isPending() {
					t.Error("want no request pending after the cancel")
				}
				requireHarnessFailureStep(t, rig.store, "failed attempt of the ended run")
				requireCancelNotice(t, rig)
				requireFields(t, cancelledEntry(t, rig), map[string]string{
					"request": string(domain.InRunRequestManualDispatch), "decision": "routing_consultation", "kind": "non-success-status",
				})
			})
		}
	}
}

func TestSession_InRunManual_HarnessErrorWithoutConsultant_NoRequestEndsTheRunWithoutADialogue(t *testing.T) {
	for _, c := range noConsultantCases() {
		for _, mode := range autoModes {
			t.Run(c.name+"/"+string(mode), func(t *testing.T) {
				rig := noConsultantRig(t, linearDialogue(t, "1", "redo"), c, false)

				got, err := rig.ses.Start(context.Background(), configForMode(rig.orchPath, mode))

				requireRunStatus(t, got, err, domain.RunDeviationUnresolved)
				if want := []string{"agent-a"}; !slices.Equal(invokedAgents(rig.f), want) {
					t.Errorf("want the run to end after the failed dispatch: %v, got %v", want, invokedAgents(rig.f))
				}
				if n := rig.user.rowQuestions(); n != 0 {
					t.Errorf("want no dialogue without a request, got %d", n)
				}
				requireNoCancelTraces(t, rig)
			})
		}
	}
}
