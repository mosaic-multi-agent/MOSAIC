package cli_test

// skip_reason_conflict_test.go covers the CLI's part in truthful skip reasons.
//
// Verified behaviours:
//   - The non-interactive interaction answers an unanswered conflict question (local
//     modification) with SkippedOne and adds no TODO gap of its own: the skipped file gets its
//     single "Skipped files" entry from the run, with the real reason.
//   - Other unanswered questions keep their TODO gap (regression).
//   - update --dry-run without --conflict leaves the conflict default unset, so the service
//     can name the dry run as the cause.

import (
	"bytes"
	"context"
	"testing"

	"mosaic-deploy/internal/cli"
	"mosaic-deploy/internal/domain"
)

// localModificationQuestion is the conflict question for one file.
func localModificationQuestion() domain.ChoiceQuestion {
	return domain.ChoiceQuestion{
		Question: domain.Question{ID: domain.QLocalModification, Subject: "agents/runner.md"},
		Options: []domain.Option{
			{ID: string(domain.DecisionOverwrite)},
			{ID: string(domain.DecisionSkip)},
			{ID: string(domain.DecisionBackupThenOverwrite)},
		},
	}
}

func TestNewInteraction_UnansweredConflictQuestion_SkipsWithoutAddingAGap(t *testing.T) {
	todos := &stubTodo{}
	ix := cli.NewInteraction(cli.PreAnswers{}, todos, &bytes.Buffer{})

	ans, err := ix.SelectOne(context.Background(), localModificationQuestion())

	if err != nil {
		t.Fatalf("SelectOne returned error: %v", err)
	}
	if ans.Status != domain.SkippedOne {
		t.Errorf("Status = %q, want %q", ans.Status, domain.SkippedOne)
	}
	if !todos.Empty() {
		t.Errorf("gaps = %+v, want none: the skipped file gets its own entry with the real reason", todos.gaps)
	}
}

func TestNewInteraction_ConflictQuestionWithInvalidPreAnswer_SkipsWithoutAddingAGap(t *testing.T) {
	todos := &stubTodo{}
	q := localModificationQuestion()
	answers := cli.PreAnswers{Values: map[domain.QuestionID]map[string]string{
		domain.QLocalModification: {q.Subject: "no-such-option"},
	}}
	ix := cli.NewInteraction(answers, todos, &bytes.Buffer{})

	ans, err := ix.SelectOne(context.Background(), q)

	if err != nil {
		t.Fatalf("SelectOne returned error: %v", err)
	}
	if ans.Status != domain.SkippedOne {
		t.Errorf("Status = %q, want %q", ans.Status, domain.SkippedOne)
	}
	if !todos.Empty() {
		t.Errorf("gaps = %+v, want none for the conflict question", todos.gaps)
	}
}

func TestNewInteraction_OtherUnansweredQuestion_StillAddsAGap(t *testing.T) {
	todos := &stubTodo{}
	ix := cli.NewInteraction(cli.PreAnswers{}, todos, &bytes.Buffer{})
	q := domain.ChoiceQuestion{
		Question: domain.Question{ID: domain.QAgentModel, Subject: "runner"},
		Options:  []domain.Option{{ID: "model-a"}},
	}

	_, err := ix.SelectOne(context.Background(), q)

	if err != nil {
		t.Fatalf("SelectOne returned error: %v", err)
	}
	if !todos.hasGapKind(domain.GapSkippedFile) {
		t.Error("no gap recorded for an unanswered model question; only the conflict question drops its gap")
	}
}

// TestRun_UpdateDryRunWithoutConflict_LeavesTheConflictDefaultUnset covers the dry-run
// combination: --dry-run reaches the service and does not make the CLI fill in a conflict
// default, so the service can tell a dry run apart from --conflict skip. The plain update case
// is TestRun_UpdateSubcommand_ConflictDefault_IsUnset.
func TestRun_UpdateDryRunWithoutConflict_LeavesTheConflictDefaultUnset(t *testing.T) {
	workspace := t.TempDir()
	svc := &spyService{updateResp: domain.RunSummary{Outcome: domain.OutcomeSuccess}}

	cli.Run(context.Background(),
		[]string{"update", "--harness", "stub-harness", "--workspace", workspace, "--auto-confirm", "--dry-run"},
		svc, &bytes.Buffer{}, &bytes.Buffer{})

	if svc.updateReq == nil {
		t.Fatal("Update was not called")
	}
	if !svc.updateReq.DryRun {
		t.Error("DryRun = false, want true for --dry-run")
	}
	if svc.updateReq.ConflictDefault != "" {
		t.Errorf("ConflictDefault = %q, want empty: no --conflict was given", svc.updateReq.ConflictDefault)
	}
}
