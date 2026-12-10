package session_test

// Tests that a pending in-run manual-dispatch request takes over the engine's
// agent retries in the auto modes: the PARTIALLY_DONE, E501 and HARNESS_ERROR
// re-dispatches do not run before the dialogue opens, the dialogue may pick the
// same agent, and Esc at its first step lets the replaced retry run once as the
// engine decided it.

import (
	"context"
	"slices"
	"testing"

	"mosaic-common/interaction"
	"mosaic-run/internal/domain"
	"mosaic-run/internal/harness"
)

// retryCase scripts the first reply of agent-a that makes the engine retry it,
// with the retry kind the debug log names for that retry.
type retryCase struct {
	name  string
	retry string
	first harness.ScriptedEntry
	// needsConsultant marks the retries the engine only produces when a routing
	// consultant is configured; without one the harness error ends the run.
	needsConsultant bool
}

// retryCases are the engine agent retries a request takes over. The harness
// error is not an unparseable or empty answer, so no raw-text bypass runs first.
func retryCases() []retryCase {
	return []retryCase{
		{"PARTIALLY_DONE", string(domain.RetryPartiallyDone), statusEntry(domain.StatusPARTIALLY_DONE, domain.ErrorNone, "half"), false},
		{"E501", string(domain.RetryToolUnavailable), e501Entry(), false},
		{"HARNESS_ERROR", string(domain.RetryHarnessError), failEntry("harness: subprocess timed out"), true},
	}
}

// partiallyDoneCase returns the PARTIALLY_DONE retry case by name.
func partiallyDoneCase() retryCase {
	for _, c := range retryCases() {
		if c.name == "PARTIALLY_DONE" {
			return c
		}
	}
	panic("PARTIALLY_DONE retry case missing")
}

// retryRig is the linear workflow whose agent-a first replies with c.first and
// then succeeds. With request set, the in-run request is made just before the
// first dispatch of agent-a, so it is pending at the engine's retry decision.
func retryRig(t *testing.T, user *manualUser, c retryCase, request bool) *inRunRig {
	t.Helper()
	opts := inRunOptions{fixture: "linear-orch.md", agents: linearAgents}
	if c.needsConsultant {
		opts.consultant = &scriptedRoutingConsultant{}
	}
	rig := newInRunRig(t, user, opts)
	rig.f.Queue("agent-a", c.first, okEntry())
	rig.queueOK("agent-b", 1)
	if request {
		rig.requestOnceBefore("agent-a")
	}
	return rig
}

func TestSession_InRunManual_AgentRetry_IsReplacedByTheDialogueWhichMayPickTheSameAgent(t *testing.T) {
	for _, c := range retryCases() {
		for _, mode := range autoModes {
			t.Run(c.name+"/"+string(mode), func(t *testing.T) {
				rig := retryRig(t, linearDialogue(t, "1", "redo it myself"), c, true)

				got, err := rig.ses.Start(context.Background(), configForMode(rig.orchPath, mode))

				requireRunStatus(t, got, err, domain.RunCompleted)
				if want := []string{"agent-a", "agent-a", "agent-b"}; !slices.Equal(invokedAgents(rig.f), want) {
					t.Fatalf("want the dialogue's agent-a in place of the retry, then agent-b: %v, got %v", want, invokedAgents(rig.f))
				}
				if want := []bool{false, true, true}; !slices.Equal(rig.dialogueOpenAtInvoke, want) {
					t.Errorf("want the dialogue open before the second dispatch: %v, got %v", want, rig.dialogueOpenAtInvoke)
				}
				if invs := rig.f.Invocations(); len(invs) < 2 || invs[1].Request.TaskDescription != "redo it myself" {
					t.Errorf("want the second dispatch to carry the dialogue's task, got %+v", invs)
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
}

func TestSession_InRunManual_AgentRetry_CancelInDialogue_RunsTheReplacedRetryOnceAsTheEngineDecided(t *testing.T) {
	for _, c := range retryCases() {
		for _, mode := range autoModes {
			t.Run(c.name+"/"+string(mode), func(t *testing.T) {
				baseline := retryRig(t, newManualUser(t), c, false)
				if _, err := baseline.ses.Start(context.Background(), configForMode(baseline.orchPath, mode)); err != nil {
					t.Fatalf("baseline run without a request: %v", err)
				}
				rig := retryRig(t, newManualUser(t), c, true) // unscripted dialogue: Esc

				got, err := rig.ses.Start(context.Background(), configForMode(rig.orchPath, mode))

				requireRunStatus(t, got, err, domain.RunCompleted)
				if want := []string{"agent-a", "agent-a", "agent-b"}; !slices.Equal(invokedAgents(rig.f), want) {
					t.Fatalf("want the replaced retry dispatched exactly once: %v, got %v", want, invokedAgents(rig.f))
				}
				if want := []bool{false, true, true}; !slices.Equal(rig.dialogueOpenAtInvoke, want) {
					t.Errorf("want the dialogue opened and cancelled before the retry ran: %v, got %v", want, rig.dialogueOpenAtInvoke)
				}
				base, runInvs := baseline.f.Invocations(), rig.f.Invocations()
				if len(base) < 2 || len(runInvs) < 2 || !sameDispatch(runInvs[1], base[1]) {
					t.Errorf("want the retry dispatched as without the request\n without: %+v\n with:    %+v", base, runInvs)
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

// cancelThenPick scripts a dialogue whose first row question ends with Esc and
// whose later row questions pick row 2 with the task "do b now".
func cancelThenPick(t *testing.T) *manualUser {
	t.Helper()
	u := linearDialogue(t, "2", "do b now")
	cancel := func(interaction.ChoiceQuestion) interaction.ChoiceAnswer {
		return interaction.ChoiceAnswer{Status: interaction.Cancelled}
	}
	u.one[domain.QuestionManualRow] = append([]func(interaction.ChoiceQuestion) interaction.ChoiceAnswer{cancel}, u.one[domain.QuestionManualRow]...)
	return u
}

func TestSession_InRunManual_AgentRetry_RequestMadeWhileTheReplacedRetryRuns_AppliesAtTheFollowingDecision(t *testing.T) {
	for _, c := range retryCases() {
		t.Run(c.name, func(t *testing.T) {
			rig := retryRig(t, cancelThenPick(t), c, true)
			// Count calls before they run: a failed first attempt (HARNESS_ERROR)
			// never reaches afterInvoke, so counting there would miss the retry.
			attempts := 0
			first := rig.beforeInvoke
			rig.beforeInvoke = func(id string) {
				first(id)
				if id != "agent-a" {
					return
				}
				attempts++
				if attempts == 2 {
					rig.flag.request()
				}
			}

			got, err := rig.ses.Start(context.Background(), configForMode(rig.orchPath, domain.ExecutionModeAuto))

			requireRunStatus(t, got, err, domain.RunCompleted)
			if want := []string{"agent-a", "agent-a", "agent-b"}; !slices.Equal(invokedAgents(rig.f), want) {
				t.Fatalf("want the retry after the cancel, then the dialogue's agent-b: %v, got %v", want, invokedAgents(rig.f))
			}
			if invs := rig.f.Invocations(); len(invs) < 3 || invs[2].Request.TaskDescription != "do b now" {
				t.Errorf("want the third dispatch to be the second request's dialogue choice, got %+v", invs)
			}
			if n := rig.user.rowQuestions(); n != 2 {
				t.Errorf("want one dialogue per request, got %d", n)
			}
			if rig.flag.isPending() {
				t.Error("want no request pending")
			}
		})
	}
}
