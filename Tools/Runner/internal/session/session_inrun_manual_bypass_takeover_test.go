package session_test

// Tests that a pending in-run manual-dispatch request takes over the raw-text
// bypass, the immediate one-shot re-run of a dispatch whose answer was
// unparseable or empty: the bypass does not run before the dialogue opens, the
// dialogue may pick the same agent, and Esc at its first step lets the bypass
// run once as it would have without the request. Covers the engine-routed
// dispatch in the auto modes and the dispatches chosen by a routing consultant
// or by the dialogue itself in every mode.

import (
	"context"
	"slices"
	"testing"

	commonharness "mosaic-common/harness"
	"mosaic-run/internal/domain"
	"mosaic-run/internal/harness"
)

const rawTextBypassRetry = "raw-text-bypass"

// bypassCase scripts a first reply that is an unparseable or an empty answer,
// the two answers for which the raw-text bypass runs.
type bypassCase struct {
	name  string
	first harness.ScriptedEntry
}

func bypassCases() []bypassCase {
	return []bypassCase{
		{"unparseable", harness.ScriptedEntry{Err: wrapSentinel(commonharness.ErrProtocolNotExtractable)}},
		{"empty", harness.ScriptedEntry{Err: wrapSentinel(commonharness.ErrEmptyResponse)}},
	}
}

// engineBypassRig is the linear workflow in an auto mode whose agent-a replies
// with entries in turn, with a routing consultant that has nothing queued so a
// consultation fails the run. With request set, the in-run request is made
// just before the first dispatch of agent-a.
func engineBypassRig(t *testing.T, user *manualUser, request bool, entries ...harness.ScriptedEntry) *inRunRig {
	t.Helper()
	rig := newInRunRig(t, user, inRunOptions{
		fixture: "linear-orch.md", agents: linearAgents, consultant: &scriptedRoutingConsultant{},
	})
	rig.f.Queue("agent-a", entries...)
	rig.queueOK("agent-b", 1)
	if request {
		rig.requestOnceBefore("agent-a")
	}
	return rig
}

// consultantBypassRig is the linear workflow in orchestrated mode: the
// consultant dispatches agent-a at row 0 and then stops. agent-a replies with
// entries in turn.
func consultantBypassRig(t *testing.T, user *manualUser, request bool, entries ...harness.ScriptedEntry) *inRunRig {
	t.Helper()
	consultant := &scriptedRoutingConsultant{}
	consultant.queueDispatch("agent-a", "start", 0)
	consultant.queueStop("done")
	rig := orchestratedRig(t, user, consultant)
	rig.f.Queue("agent-a", entries...)
	rig.queueOK("agent-b", 1)
	if request {
		rig.requestOnceBefore("agent-a")
	}
	return rig
}

func TestSession_InRunManual_RawTextBypass_EngineRouted_IsReplacedByTheDialogueWhichMayPickTheSameAgent(t *testing.T) {
	for _, c := range bypassCases() {
		for _, mode := range autoModes {
			t.Run(c.name+"/"+string(mode), func(t *testing.T) {
				rig := engineBypassRig(t, linearDialogue(t, "1", "redo it myself"), true, c.first, okEntry())

				got, err := rig.ses.Start(context.Background(), configForMode(rig.orchPath, mode))

				requireRunStatus(t, got, err, domain.RunCompleted)
				if want := []string{"agent-a", "agent-a", "agent-b"}; !slices.Equal(invokedAgents(rig.f), want) {
					t.Fatalf("want the dialogue's agent-a in place of the bypass, then agent-b: %v, got %v", want, invokedAgents(rig.f))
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
			})
		}
	}
}

func TestSession_InRunManual_RawTextBypass_EngineRouted_CancelRunsTheBypassOnceAsWithoutTheRequest(t *testing.T) {
	for _, c := range bypassCases() {
		for _, mode := range autoModes {
			t.Run(c.name+"/"+string(mode), func(t *testing.T) {
				baseline := engineBypassRig(t, newManualUser(t), false, c.first, okEntry())
				if _, err := baseline.ses.Start(context.Background(), configForMode(baseline.orchPath, mode)); err != nil {
					t.Fatalf("baseline run without a request: %v", err)
				}
				rig := engineBypassRig(t, newManualUser(t), true, c.first, okEntry()) // unscripted dialogue: Esc

				got, err := rig.ses.Start(context.Background(), configForMode(rig.orchPath, mode))

				requireRunStatus(t, got, err, domain.RunCompleted)
				if want := []string{"agent-a", "agent-a", "agent-b"}; !slices.Equal(invokedAgents(rig.f), want) {
					t.Fatalf("want the replaced bypass dispatched exactly once: %v, got %v", want, invokedAgents(rig.f))
				}
				if want := []bool{false, true, true}; !slices.Equal(rig.dialogueOpenAtInvoke, want) {
					t.Errorf("want the dialogue opened and cancelled before the bypass ran: %v, got %v", want, rig.dialogueOpenAtInvoke)
				}
				base, runInvs := baseline.f.Invocations(), rig.f.Invocations()
				if len(base) < 2 || len(runInvs) < 2 || !sameDispatch(runInvs[1], base[1]) {
					t.Errorf("want the bypass dispatched as without the request\n without: %+v\n with:    %+v", base, runInvs)
				}
				if got, want := len(workflowSteps(rig.store)), len(workflowSteps(baseline.store)); got != want {
					t.Errorf("want the bypass response to reach the apply path as without the request: %d rows, got %d", want, got)
				}
				if n := rig.user.rowQuestions(); n != 1 {
					t.Errorf("want the dialogue opened once, got %d", n)
				}
				if rig.flag.isPending() {
					t.Error("want no request pending after the cancel")
				}
				requireCancelNotice(t, rig)
			})
		}
	}
}

func TestSession_InRunManual_RawTextBypass_EngineRouted_FailedBypassAfterCancelFollowsAsWithoutTheRequest(t *testing.T) {
	for _, mode := range autoModes {
		t.Run(string(mode), func(t *testing.T) {
			first := bypassCases()[0].first
			baseline := engineBypassRig(t, newManualUser(t), false, first, first, okEntry())
			if _, err := baseline.ses.Start(context.Background(), configForMode(baseline.orchPath, mode)); err != nil {
				t.Fatalf("baseline run without a request: %v", err)
			}
			rig := engineBypassRig(t, newManualUser(t), true, first, first, okEntry()) // unscripted dialogue: Esc

			got, err := rig.ses.Start(context.Background(), configForMode(rig.orchPath, mode))

			requireRunStatus(t, got, err, domain.RunCompleted)
			if want := []string{"agent-a", "agent-a", "agent-a", "agent-b"}; !slices.Equal(invokedAgents(rig.f), want) {
				t.Fatalf("want the bypass once, then the engine's retry: %v, got %v", want, invokedAgents(rig.f))
			}
			if want := []bool{false, true, true, true}; !slices.Equal(rig.dialogueOpenAtInvoke, want) {
				t.Errorf("want the dialogue opened and cancelled before the bypass ran: %v, got %v", want, rig.dialogueOpenAtInvoke)
			}
			base, runInvs := baseline.f.Invocations(), rig.f.Invocations()
			if len(base) < 3|| len(runInvs) < 3 || !sameDispatch(runInvs[1], base[1]) || !sameDispatch(runInvs[2], base[2]) {
				t.Errorf("want the bypass and the retry dispatched as without the request\n without: %+v\n with:    %+v", base, runInvs)
			}
			if n := rig.user.rowQuestions(); n != 1 {
				t.Errorf("want the request used up by the one cancelled dialogue, got %d dialogues", n)
			}
			if rig.flag.isPending() {
				t.Error("want no request pending after the cancel")
			}
		})
	}
}

func TestSession_InRunManual_RawTextBypass_ConsultantRouted_IsReplacedByTheDialogueWhichMayPickTheSameAgent(t *testing.T) {
	for _, c := range bypassCases() {
		t.Run(c.name, func(t *testing.T) {
			rig := consultantBypassRig(t, linearDialogue(t, "1", "redo it myself"), true, c.first, okEntry())

			got, err := rig.ses.Start(context.Background(), baseOrchestratedConfig(rig.orchPath))

			requireRunStatus(t, got, err, domain.RunStoppedByConsultant)
			if want := []string{"agent-a", "agent-a"}; !slices.Equal(invokedAgents(rig.f), want) {
				t.Fatalf("want the dialogue's agent-a in place of the bypass: %v, got %v", want, invokedAgents(rig.f))
			}
			if want := []bool{false, true}; !slices.Equal(rig.dialogueOpenAtInvoke, want) {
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
		})
	}
}

func TestSession_InRunManual_RawTextBypass_ConsultantRouted_CancelRunsTheBypassOnceAsWithoutTheRequest(t *testing.T) {
	for _, c := range bypassCases() {
		t.Run(c.name, func(t *testing.T) {
			baseline := consultantBypassRig(t, newManualUser(t), false, c.first, okEntry())
			if _, err := baseline.ses.Start(context.Background(), baseOrchestratedConfig(baseline.orchPath)); err != nil {
				t.Fatalf("baseline run without a request: %v", err)
			}
			rig := consultantBypassRig(t, newManualUser(t), true, c.first, okEntry()) // unscripted dialogue: Esc

			got, err := rig.ses.Start(context.Background(), baseOrchestratedConfig(rig.orchPath))

			requireRunStatus(t, got, err, domain.RunStoppedByConsultant)
			if want := []string{"agent-a", "agent-a"}; !slices.Equal(invokedAgents(rig.f), want) {
				t.Fatalf("want the replaced bypass dispatched exactly once: %v, got %v", want, invokedAgents(rig.f))
			}
			if want := []bool{false, true}; !slices.Equal(rig.dialogueOpenAtInvoke, want) {
				t.Errorf("want the dialogue opened and cancelled before the bypass ran: %v, got %v", want, rig.dialogueOpenAtInvoke)
			}
			base, runInvs := baseline.f.Invocations(), rig.f.Invocations()
			if len(base) < 2 || len(runInvs) < 2 || !sameDispatch(runInvs[1], base[1]) {
				t.Errorf("want the bypass dispatched as without the request\n without: %+v\n with:    %+v", base, runInvs)
			}
			if got, want := len(workflowSteps(rig.store)), len(workflowSteps(baseline.store)); got != want {
				t.Errorf("want the bypass response applied as without the request: %d rows, got %d", want, got)
			}
			if n := rig.user.rowQuestions(); n != 1 {
				t.Errorf("want the dialogue opened once, got %d", n)
			}
			if rig.flag.isPending() {
				t.Error("want no request pending after the cancel")
			}
			requireCancelNotice(t, rig)
		})
	}
}

// secondRequestAtSecondAgentA makes a second in-run request just before the
// second dispatch of agent-a and records, per invocation, how many dialogues
// had been opened when the harness was called.
func secondRequestAtSecondAgentA(rig *inRunRig) *[]int {
	var dialoguesAtInvoke []int
	attempts := 0
	first := rig.beforeInvoke
	rig.beforeInvoke = func(id string) {
		if first != nil {
			first(id)
		}
		dialoguesAtInvoke = append(dialoguesAtInvoke, rig.user.rowQuestions())
		if id != "agent-a" {
			return
		}
		attempts++
		if attempts == 2 {
			rig.flag.request()
		}
	}
	return &dialoguesAtInvoke
}

// twoDialogues scripts a first dialogue that picks row 1 and a second one that
// picks row 2.
func twoDialogues(t *testing.T) *manualUser {
	t.Helper()
	return linearDialogue(t, "1", "redo it myself").pickOne(domain.QuestionManualRow, "2")
}

func TestSession_InRunManual_RawTextBypass_OfADialogueChosenDispatch_IsReplacedByTheNextDialogue(t *testing.T) {
	t.Run("engine-routed", func(t *testing.T) {
		for _, mode := range autoModes {
			t.Run(string(mode), func(t *testing.T) {
				rig := newInRunRig(t, twoDialogues(t), inRunOptions{
					fixture: "linear-orch.md", agents: linearAgents, consultant: &scriptedRoutingConsultant{},
				})
				rig.f.Queue("agent-a", okEntry(), bypassCases()[0].first)
				rig.queueOK("agent-b", 1)
				rig.requestOnceAt("agent-a")
				dialogues := secondRequestAtSecondAgentA(rig)

				got, err := rig.ses.Start(context.Background(), configForMode(rig.orchPath, mode))

				requireRunStatus(t, got, err, domain.RunCompleted)
				requireDialogueChosenBypassReplaced(t, rig, *dialogues)
			})
		}
	})
	t.Run("consultant-routed", func(t *testing.T) {
		consultant := &scriptedRoutingConsultant{}
		consultant.queueDispatch("agent-a", "start", 0)
		consultant.queueStop("done")
		rig := orchestratedRig(t, twoDialogues(t), consultant)
		rig.f.Queue("agent-a", okEntry(), bypassCases()[0].first)
		rig.queueOK("agent-b", 1)
		rig.requestOnceAt("agent-a")
		dialogues := secondRequestAtSecondAgentA(rig)

		got, err := rig.ses.Start(context.Background(), baseOrchestratedConfig(rig.orchPath))

		requireRunStatus(t, got, err, domain.RunStoppedByConsultant)
		requireDialogueChosenBypassReplaced(t, rig, *dialogues)
	})
}

// requireDialogueChosenBypassReplaced asserts that the first dialogue's agent-a
// answered unparseably, the second dialogue opened instead of the bypass, and
// its agent-b ran next.
func requireDialogueChosenBypassReplaced(t *testing.T, rig *inRunRig, dialoguesAtInvoke []int) {
	t.Helper()
	if want := []string{"agent-a", "agent-a", "agent-b"}; !slices.Equal(invokedAgents(rig.f), want) {
		t.Fatalf("want agent-a, the first dialogue's agent-a, then the second dialogue's agent-b: %v, got %v", want, invokedAgents(rig.f))
	}
	if want := []int{0, 1, 2}; !slices.Equal(dialoguesAtInvoke, want) {
		t.Errorf("want each dispatch preceded by one more dialogue and no bypass between: %v, got %v", want, dialoguesAtInvoke)
	}
	if rig.flag.isPending() {
		t.Error("want no request pending")
	}
}

func TestSession_InRunManual_RawTextBypass_ReplacedBypassIsLoggedAsAReplacedAgentRetry(t *testing.T) {
	cases := []struct {
		name  string
		build func(t *testing.T, user *manualUser, request bool) *inRunRig
		cfg   func(rig *inRunRig) domain.RunConfig
	}{
		{"engine-routed", func(t *testing.T, user *manualUser, request bool) *inRunRig {
			return engineBypassRig(t, user, request, bypassCases()[0].first, okEntry())
		}, func(rig *inRunRig) domain.RunConfig { return configForMode(rig.orchPath, domain.ExecutionModeAuto) }},
		{"consultant-routed", func(t *testing.T, user *manualUser, request bool) *inRunRig {
			return consultantBypassRig(t, user, request, bypassCases()[0].first, okEntry())
		}, func(rig *inRunRig) domain.RunConfig { return baseOrchestratedConfig(rig.orchPath) }},
	}
	want := map[string]string{
		"request": string(domain.InRunRequestManualDispatch), "decision": agentRetryDecision,
		"retry": rawTextBypassRetry, "row": "1",
	}
	for _, c := range cases {
		t.Run(c.name+"/applied", func(t *testing.T) {
			rig := c.build(t, linearDialogue(t, "1", "redo it myself"), true)
			if _, err := rig.ses.Start(context.Background(), c.cfg(rig)); err != nil {
				t.Fatalf("run: %v", err)
			}

			e := appliedEntry(t, rig)

			requireFields(t, e, want)
			if kind, _ := e.field("kind"); kind != "" {
				t.Errorf("want no deviation kind on a replaced bypass, got %q", kind)
			}
		})
		t.Run(c.name+"/cancelled", func(t *testing.T) {
			rig := c.build(t, newManualUser(t), true) // unscripted dialogue: Esc
			if _, err := rig.ses.Start(context.Background(), c.cfg(rig)); err != nil {
				t.Fatalf("run: %v", err)
			}

			requireFields(t, cancelledEntry(t, rig), want)
		})
	}
}
