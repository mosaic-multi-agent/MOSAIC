package app_test

// workflow_update_foreign_prompt_test.go specifies what workflow update does with a file at the
// subagent's own file name that carries the subagent's id but has no deploy stamp and no
// manifest record (a same-name file of unknown origin).
//
// Verified behaviours:
//   - The user gets the normal conflict prompt for the file.
//   - --conflict / ConflictDefault answers it without a prompt, and an apply-to-all answer is
//     latched for the remaining conflicts of the run.
//   - Overwrite and backup-then-overwrite write the agent as completely as a newly required
//     agent: same bytes, the model and tool questions are asked as for a new agent, and its
//     newly required skill is created; backup keeps the old bytes.
//   - Skip leaves the file byte-identical, the agent not deployed; its newly required skill is
//     still created.

import (
	"reflect"
	"testing"

	"mosaic-deploy/internal/domain"
)

// waPrompted reports whether the conflict prompt was raised for the subagent's file.
func waPrompted(t *testing.T, r waResult, harness string) bool {
	t.Helper()
	for _, s := range waPromptSubjects(t, harness) {
		if r.stub.WasAsked(domain.QLocalModification, s) {
			return true
		}
	}
	return false
}

// waNewAgentQuestions returns the model and tool questions of the run, in order.
func waNewAgentQuestions(r waResult) []domain.QuestionID {
	var out []domain.QuestionID
	for _, id := range r.stub.QuestionOrder() {
		switch id {
		case domain.QTierModel, domain.QAgentModel, domain.QCustomTool:
			out = append(out, id)
		}
	}
	return out
}

// waForeignWorkspace is a workspace whose subagent file is of unknown origin and whose sample
// skill is missing, like a subagent that was never deployed by MOSAIC.
// It also returns the path the skill is deployed to.
func waForeignWorkspace(t *testing.T, harness string) (string, string) {
	t.Helper()
	ws := waWorkspace(t, harness)
	skillRel := waSkillRel(t, ws)
	waMakeForeign(t, ws, harness)
	waRemoveSkill(t, ws)
	return ws, skillRel
}

// waNewAgentReference runs the workflow update for a subagent that has no file at all and
// returns the result and the bytes written for it and for its skill.
func waNewAgentReference(t *testing.T, harness string) (waResult, string, string) {
	t.Helper()
	ws := waWorkspace(t, harness)
	skillRel := waSkillRel(t, ws)
	waRemoveAgent(t, ws, harness)
	waRemoveSkill(t, ws)

	r := waRun(t, ws, harness, waOpts{})

	if r.err != nil {
		t.Fatalf("reference run: %v", r.err)
	}
	return r, string(gamRead(t, ws, waAgentRel(t, harness))), string(gamRead(t, ws, skillRel))
}

func TestWorkflowUpdate_SameNameForeignFile_RaisesTheConflictPrompt(t *testing.T) {
	for _, h := range []string{hClaude, hCLI} {
		t.Run(h, func(t *testing.T) {
			ws, _ := waForeignWorkspace(t, h)

			r := waRun(t, ws, h, waOpts{answer: domain.DecisionSkip})

			if r.err != nil {
				t.Fatalf("UpdateWorkflows: %v", r.err)
			}
			if !waPrompted(t, r, h) {
				t.Errorf("no conflict prompt for %s; a file of unknown origin needs the user's consent", waAgentRel(t, h))
			}
		})
	}
}

func TestWorkflowUpdate_SameNameForeignFile_ConflictDefaultAnswersWithoutAPrompt(t *testing.T) {
	cases := []struct {
		decision domain.ConflictDecision
		taken    domain.ActionTaken
	}{
		{domain.DecisionOverwrite, domain.TakenUpdated},
		{domain.DecisionBackupThenOverwrite, domain.TakenBackedUp},
		{domain.DecisionSkip, domain.TakenSkipped},
	}
	for _, c := range cases {
		t.Run(string(c.decision), func(t *testing.T) {
			ws, _ := waForeignWorkspace(t, hClaude)

			r := waRun(t, ws, hClaude, waOpts{conflict: c.decision})

			if r.err != nil {
				t.Fatalf("UpdateWorkflows: %v", r.err)
			}
			if waPrompted(t, r, hClaude) {
				t.Error("the prompt was raised although a default decision was given")
			}
			if ar, ok := waAction(r.sum); !ok || ar.Taken != c.taken {
				t.Errorf("subagent action = %q (recorded %v), want %q", ar.Taken, ok, c.taken)
			}
		})
	}
}

func TestWorkflowUpdate_SameNameForeignFile_ApplyToAllAnswerIsLatchedForTheRemainingConflicts(t *testing.T) {
	ws := waWorkspace(t, hClaude)
	waMakeForeign(t, ws, hClaude)
	// A second conflict: the orchestrator is no longer a file the manifest describes.
	gamDropEntry(t, ws, wpsOrch, wpsRel(t, hClaude, wpsOrch))

	r := waRun(t, ws, hClaude, waOpts{answerAll: domain.DecisionOverwrite})

	if r.err != nil {
		t.Fatalf("UpdateWorkflows: %v", r.err)
	}
	asked := 0
	for _, id := range r.stub.QuestionOrder() {
		if id == domain.QLocalModification {
			asked++
		}
	}
	if asked != 1 {
		t.Errorf("conflict prompts = %d, want 1: an apply-to-all answer covers the remaining conflicts", asked)
	}
	if ar, ok := waAction(r.sum); !ok || ar.Taken != domain.TakenUpdated {
		t.Errorf("subagent action = %q (recorded %v), want %q from the latched overwrite", ar.Taken, ok, domain.TakenUpdated)
	}
	if got := string(gamRead(t, ws, waAgentRel(t, hClaude))); got == waForeignBody {
		t.Error("foreign file kept although overwrite was latched for all remaining conflicts")
	}
}

func TestWorkflowUpdate_SameNameForeignFile_OverwriteWritesTheAgentLikeANewAgent(t *testing.T) {
	for _, h := range []string{hClaude, hCLI} {
		t.Run(h, func(t *testing.T) {
			ref, wantAgent, wantSkill := waNewAgentReference(t, h)
			ws, skillRel := waForeignWorkspace(t, h)

			r := waRun(t, ws, h, waOpts{answer: domain.DecisionOverwrite})

			if r.err != nil {
				t.Fatalf("UpdateWorkflows: %v", r.err)
			}
			if got := string(gamRead(t, ws, waAgentRel(t, h))); got != wantAgent {
				t.Errorf("overwritten agent differs from a newly required agent:\nwant %q\ngot  %q", wantAgent, got)
			}
			if got := string(gamRead(t, ws, skillRel)); got != wantSkill {
				t.Errorf("newly required skill differs from the one of a new agent:\nwant %q\ngot  %q", wantSkill, got)
			}
			if got, want := waNewAgentQuestions(r), waNewAgentQuestions(ref); !reflect.DeepEqual(got, want) {
				t.Errorf("model and tool questions = %v, want %v as for a newly required agent", got, want)
			}
			waAssertOneAgentRecord(t, r)
			waAssertOutcome(t, r, domain.OutcomeSuccess)
		})
	}
}

func TestWorkflowUpdate_SameNameForeignFile_BackupKeepsOldBytesAndWritesTheAgentLikeANewAgent(t *testing.T) {
	ref, wantAgent, wantSkill := waNewAgentReference(t, hClaude)
	ws, skillRel := waForeignWorkspace(t, hClaude)

	r := waRun(t, ws, hClaude, waOpts{answer: domain.DecisionBackupThenOverwrite})

	if r.err != nil {
		t.Fatalf("UpdateWorkflows: %v", r.err)
	}
	if got := string(gamRead(t, ws, waAgentRel(t, hClaude))); got != wantAgent {
		t.Errorf("backed-up-and-overwritten agent differs from a newly required agent:\nwant %q\ngot  %q", wantAgent, got)
	}
	if got := string(gamRead(t, ws, skillRel)); got != wantSkill {
		t.Errorf("newly required skill differs from the one of a new agent:\nwant %q\ngot  %q", wantSkill, got)
	}
	if !gamHasBackup(t, ws, waAgentRel(t, hClaude), []byte(waForeignBody)) {
		t.Error("no backup holds the old bytes of the replaced file")
	}
	if got, want := waNewAgentQuestions(r), waNewAgentQuestions(ref); !reflect.DeepEqual(got, want) {
		t.Errorf("model and tool questions = %v, want %v as for a newly required agent", got, want)
	}
	waAssertOutcome(t, r, domain.OutcomeSuccess)
}

func TestWorkflowUpdate_SameNameForeignFile_SkipKeepsTheFileAndStillCreatesItsNewlyRequiredSkill(t *testing.T) {
	ws, skillRel := waForeignWorkspace(t, hClaude)

	r := waRun(t, ws, hClaude, waOpts{answer: domain.DecisionSkip})

	waAssertNotDeployed(t, r)
	if got := string(gamRead(t, ws, waAgentRel(t, hClaude))); got != waForeignBody {
		t.Errorf("foreign file changed although the user chose skip:\n%q", got)
	}
	if !gamExists(ws, skillRel) {
		t.Errorf("newly required skill %s was not created", skillRel)
	}
}
