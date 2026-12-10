package app_test

// skip_reason_cli_test.go drives the real update command over the real service wired with the
// CLI's non-interactive interaction (as the binary wires it: one TODO collector shared by the
// interaction, the service and the executor) and checks what the JSON document says about a
// skipped conflict file.
//
// Verified behaviours:
//   - update without --conflict never prompts, still skips the conflict file (file unchanged,
//     exit code 2), and its reason says the run could not ask and points to --conflict.
//   - A non-interactive update or workflows run without --conflict yields exactly one
//     "Skipped files" entry for the file and no "had no pre-answer in non-interactive mode"
//     entry for the conflict question.
//   - update --dry-run without --conflict names the dry run; update --conflict skip names the
//     option. The two reasons differ from the one of update without --conflict.

import (
	"bytes"
	"context"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"mosaic-deploy/internal/app"
	"mosaic-deploy/internal/catalog"
	"mosaic-deploy/internal/cli"
	"mosaic-deploy/internal/deploy"
	"mosaic-deploy/internal/domain"
	"mosaic-deploy/internal/todo"
)

// srCLIDoc is the part of the JSON document of a run the tests look at.
type srCLIDoc struct {
	Actions []domain.ActionRecord
	Todos   []domain.TodoItem
}

// srCLIService builds the real service over the account catalog with the CLI's non-interactive
// interaction, sharing one TODO collector between interaction, service and executor.
func srCLIService(t *testing.T) app.Service {
	t.Helper()
	root, err := filepath.Abs(filepath.Join("testdata", "workflowaccount", "catalog"))
	if err != nil {
		t.Fatalf("resolve catalog root: %v", err)
	}
	cat, err := catalog.Load(t.TempDir(), root)
	if err != nil {
		t.Fatalf("load account catalog: %v", err)
	}
	col := todo.NewCollector()
	return parityServiceWith(t, func(d *app.Deps) {
		d.Catalog = cat
		d.Todo = col
		d.Executor = deploy.NewExecutor(d.Manifest, d.Logger, col)
		d.Interaction = cli.NewInteraction(cli.PreAnswers{}, col, &bytes.Buffer{})
	})
}

// srCLIUpdate runs the update command with extra arguments and returns the parsed JSON document
// and the exit code.
func srCLIUpdate(t *testing.T, ws string, extra ...string) (srCLIDoc, int) {
	t.Helper()
	return srCLIRun(t, ws, "update", extra...)
}

// srCLIRun runs command over ws with --auto-confirm, JSON output and extra arguments, and
// returns the parsed JSON document and the exit code.
func srCLIRun(t *testing.T, ws, command string, extra ...string) (srCLIDoc, int) {
	t.Helper()
	var out, errOut bytes.Buffer
	args := append([]string{command, "--harness", hClaude, "--workspace", ws, "--auto-confirm", "--output", "json"}, extra...)

	code := cli.Run(context.Background(), args, srCLIService(t), &out, &errOut)

	var doc srCLIDoc
	if err := json.Unmarshal(out.Bytes(), &doc); err != nil {
		t.Fatalf("output is not one JSON document (exit %d): %v\nstdout:\n%s\nstderr:\n%s", code, err, out.String(), errOut.String())
	}
	return doc, code
}

// srCLIReason returns the Reason of the subagent's skipped record.
func srCLIReason(t *testing.T, doc srCLIDoc) string {
	t.Helper()
	for _, ar := range doc.Actions {
		if ar.Ref.Key == waAgent {
			if ar.Taken != domain.TakenSkipped {
				t.Fatalf("record of %s = %q, want %q", waAgent, ar.Taken, domain.TakenSkipped)
			}
			return ar.Reason
		}
	}
	t.Fatalf("JSON actions have no record for %s: %+v", waAgent, doc.Actions)
	return ""
}

func TestUpdateCommand_WithoutConflict_SkipsWithoutPromptingAndNamesTheRunThatCouldNotAsk(t *testing.T) {
	ws := srForeignWorkspace(t)
	target := filepath.Join(ws, filepath.FromSlash(waAgentRel(t, hClaude)))
	before := mustReadFlowFile(t, target)

	doc, code := srCLIUpdate(t, ws)

	if code != cli.ExitWithSkips {
		t.Errorf("exit code = %d, want %d (completed with skips)", code, cli.ExitWithSkips)
	}
	if after := mustReadFlowFile(t, target); after != before {
		t.Errorf("update without --conflict changed the conflict file:\nbefore %q\nafter  %q", before, after)
	}
	srAssertText(t, "record Reason", srCLIReason(t, doc), []string{srCauseCouldNotAsk, srCausePointer},
		[]string{srChoiceClaim, srCauseOption, srCauseDryRun, srOldText})
}

func TestCommands_NonInteractiveSkip_YieldOneSkippedFilesEntryAndNoUnansweredQuestionEntry(t *testing.T) {
	commands := map[string][]string{
		"update":    nil,
		"workflows": {"--workflows=" + waFlow},
	}
	for command, extra := range commands {
		t.Run(command, func(t *testing.T) {
			ws := srForeignWorkspace(t)

			doc, _ := srCLIRun(t, ws, command, extra...)

			srAssertOneSkippedFilesEntry(t, doc)
		})
	}
}

// srAssertOneSkippedFilesEntry checks that the document lists exactly one "Skipped files" entry
// for the subagent and none for the unanswered conflict question.
func srAssertOneSkippedFilesEntry(t *testing.T, doc srCLIDoc) {
	t.Helper()
	var forAgent []domain.TodoItem
	for _, it := range doc.Todos {
		if it.Category != domain.TodoSkippedFiles {
			continue
		}
		if it.Subject == waAgent {
			forAgent = append(forAgent, it)
		}
		// Other unanswered questions (e.g. a model question) keep their own entries.
		if it.Subject == string(domain.QLocalModification) ||
			(strings.Contains(it.Detail, "had no pre-answer") && strings.Contains(it.Detail, string(domain.QLocalModification))) {
			t.Errorf("Skipped files entry for the unanswered conflict question: %+v; the skipped file has its own entry", it)
		}
	}
	if len(forAgent) != 1 {
		t.Errorf("Skipped files entries for %s = %+v, want exactly one", waAgent, forAgent)
	}
}

func TestUpdateCommand_DryRunWithoutConflict_NamesTheDryRun(t *testing.T) {
	ws := srForeignWorkspace(t)

	doc, _ := srCLIUpdate(t, ws, "--dry-run")

	srAssertText(t, "record Reason", srCLIReason(t, doc), []string{srCauseDryRun, srCauseUndecided},
		[]string{srChoiceClaim, srCauseCouldNotAsk, srOldText})
}

func TestUpdateCommand_ConflictSkip_NamesTheOptionNotARunThatCouldNotAsk(t *testing.T) {
	ws := srForeignWorkspace(t)

	doc, _ := srCLIUpdate(t, ws, "--conflict", "skip")

	srAssertText(t, "record Reason", srCLIReason(t, doc), []string{srCauseOption},
		[]string{srChoiceClaim, srCauseCouldNotAsk, srOldText})
}
