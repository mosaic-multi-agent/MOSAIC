package app_test

// workflow_update_accounting_flow_test.go specifies, through the public workflow-update flow
// with the real planner, executor, manifest store, logger and TODO collector, what happens to
// the subagent the selected workflow references. Every such agent ends in exactly one of three
// ways, and none is silently absent from the run's account:
//   - created by this run (no file existed);
//   - kept (a deployed copy exists, whatever its staleness or local modification, including a
//     renamed copy and a recorded GHCP legacy-named file): not written, not stamped, recorded
//     as unchanged in the run and the log, manifest record untouched;
//   - not deployed (its file cannot be read, or a same-name file of unknown origin was skipped):
//     a skipped record with a reason, a log line with reason=, a "Skipped files" TODO entry.
//
// The outcome is completed-with-skips exactly when some agent is not deployed, in the summary
// and the END line of the log; otherwise success. An atomic run that fails a write reverts.

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"mosaic-deploy/internal/app"
	"mosaic-deploy/internal/domain"
)

// waAssertOneAgentRecord checks the subagent has exactly one action record and one log line.
func waAssertOneAgentRecord(t *testing.T, r waResult) {
	t.Helper()
	n := 0
	for _, ar := range r.sum.Actions {
		if ar.Ref.Kind == domain.ArtifactAgent && ar.Ref.Key == waAgent {
			n++
		}
	}
	if n != 1 {
		t.Errorf("subagent has %d action records, want exactly 1 (every required agent is accounted for)", n)
	}
	if got := len(waAgentLines(r.latest)); got != 1 {
		t.Errorf("latest.log has %d action lines for the subagent, want exactly 1", got)
	}
}

// waAssertNotPrompted checks the conflict prompt was never raised.
func waAssertNotPrompted(t *testing.T, r waResult) {
	t.Helper()
	for _, id := range r.stub.QuestionOrder() {
		if id == domain.QLocalModification {
			t.Error("the run raised a conflict prompt; an already-deployed agent must never be prompted for")
		}
	}
}

func TestWorkflowUpdate_AbsentAgent_IsCreatedAndOutcomeIsSuccess(t *testing.T) {
	for _, h := range []string{hClaude, hCLI} {
		t.Run(h, func(t *testing.T) {
			ws := waWorkspace(t, h)
			waRemoveAgent(t, ws, h)

			r := waRun(t, ws, h, waOpts{})

			if r.err != nil {
				t.Fatalf("UpdateWorkflows: %v", r.err)
			}
			if ar, ok := waAction(r.sum); !ok || ar.Taken != domain.TakenCreated {
				t.Errorf("subagent action = %q (recorded %v), want %q", ar.Taken, ok, domain.TakenCreated)
			}
			if !gamExists(ws, waAgentRel(t, h)) {
				t.Error("the absent agent was not written")
			}
			waAssertOneAgentRecord(t, r)
			waAssertOutcome(t, r, domain.OutcomeSuccess)
			if todos := waSkippedTodos(r.sum); len(todos) != 0 {
				t.Errorf("a created agent has Skipped files entries: %+v", todos)
			}
		})
	}
}

// waKeptScenarios are the ways an agent can be deployed. Each leaves a copy the run must keep.
var waKeptScenarios = []struct {
	name   string
	change func(t *testing.T, ws, harness string) string // returns the workspace-relative path of the copy
}{
	{"current", func(t *testing.T, ws, h string) string { return waAgentRel(t, h) }},
	{"stale", func(t *testing.T, ws, h string) string { waMakeStale(t, ws, h); return waAgentRel(t, h) }},
	{"locally-modified", func(t *testing.T, ws, h string) string { waMakeModified(t, ws, h); return waAgentRel(t, h) }},
	{"renamed", func(t *testing.T, ws, h string) string { return waRename(t, ws, h) }},
}

func TestWorkflowUpdate_DeployedAgent_IsKeptUntouchedAndRecordedAsUnchanged(t *testing.T) {
	for _, h := range parityHarnesses {
		for _, sc := range waKeptScenarios {
			t.Run(h+"/"+sc.name, func(t *testing.T) {
				ws := waWorkspace(t, h)
				onDisk := sc.change(t, ws, h)
				before := string(gamRead(t, ws, onDisk))
				entriesBefore := waAgentEntries(t, ws)

				r := waRun(t, ws, h, waOpts{})

				if r.err != nil {
					t.Fatalf("UpdateWorkflows: %v", r.err)
				}
				ar, ok := waAction(r.sum)
				if !ok || ar.Taken != domain.TakenUnchanged {
					t.Fatalf("subagent action = %q (recorded %v), want %q", ar.Taken, ok, domain.TakenUnchanged)
				}
				if !strings.HasSuffix(filepath.ToSlash(ar.TargetPath), onDisk) {
					t.Errorf("record names %q, want the file on disk %q", ar.TargetPath, onDisk)
				}
				if after := string(gamRead(t, ws, onDisk)); after != before {
					t.Errorf("kept agent file was written:\nbefore %q\nafter  %q", before, after)
				}
				if got := waAgentEntries(t, ws); !reflect.DeepEqual(got, entriesBefore) {
					t.Errorf("manifest records of the kept agent changed:\nbefore %+v\nafter  %+v", entriesBefore, got)
				}
				if lines := waAgentLines(r.latest); len(lines) != 1 || !strings.Contains(lines[0], "unchanged") {
					t.Errorf("latest.log lines for the kept agent = %q, want one unchanged line", lines)
				}
				waAssertOneAgentRecord(t, r)
				waAssertNotPrompted(t, r)
				waAssertOutcome(t, r, domain.OutcomeSuccess)
			})
		}
	}
}

func TestWorkflowUpdate_RecordedGhcpLegacyAgent_IsKeptAtItsLegacyName(t *testing.T) {
	for _, h := range gamTargets {
		t.Run(h, func(t *testing.T) {
			ws := waWorkspace(t, h)
			legacy, legacyRel := waRecordAsLegacy(t, ws, h)
			entriesBefore := waAgentEntries(t, ws)

			r := waRun(t, ws, h, waOpts{})

			if r.err != nil {
				t.Fatalf("UpdateWorkflows: %v", r.err)
			}
			ar, ok := waAction(r.sum)
			if !ok || ar.Taken != domain.TakenUnchanged {
				t.Fatalf("subagent action = %q (recorded %v), want %q", ar.Taken, ok, domain.TakenUnchanged)
			}
			if !strings.HasSuffix(filepath.ToSlash(ar.TargetPath), legacyRel) {
				t.Errorf("record names %q, want the legacy file %q", ar.TargetPath, legacyRel)
			}
			if got := gamRead(t, ws, legacyRel); string(got) != string(legacy) {
				t.Errorf("legacy file was written:\nbefore %q\nafter  %q", legacy, got)
			}
			if gamExists(ws, gamRel(waAgent, ".agent.md")) {
				t.Error("the kept legacy agent was also deployed under its new name")
			}
			if got := waAgentEntries(t, ws); !reflect.DeepEqual(got, entriesBefore) {
				t.Errorf("manifest records of the kept legacy agent changed:\nbefore %+v\nafter  %+v", entriesBefore, got)
			}
			waAssertOneAgentRecord(t, r)
			waAssertOutcome(t, r, domain.OutcomeSuccess)
		})
	}
}

func TestWorkflowUpdate_UnreadableAgentFile_IsNotDeployedAndNeverPromptedOrWritten(t *testing.T) {
	for _, h := range []string{hClaude, hCLI} {
		t.Run(h, func(t *testing.T) {
			ws := waWorkspace(t, h)
			waMakeUnreadable(t, ws, h)

			// Overwrite is the default decision of every prompt, so a prompt or write would show.
			r := waRun(t, ws, h, waOpts{conflict: domain.DecisionOverwrite})

			waAssertNotDeployed(t, r)
			waAssertOneAgentRecord(t, r)
			waAssertNotPrompted(t, r)
			if got := string(gamRead(t, ws, waAgentRel(t, h))); got != waUnreadableBody {
				t.Errorf("unreadable agent file was changed: %q", got)
			}
		})
	}
}

func TestWorkflowUpdate_SameNameForeignFile_SkipIsNotDeployedAndLeavesFileByteIdentical(t *testing.T) {
	for _, h := range []string{hClaude, hCLI} {
		t.Run(h, func(t *testing.T) {
			ws := waWorkspace(t, h)
			before := waMakeForeign(t, ws, h)

			r := waRun(t, ws, h, waOpts{answer: domain.DecisionSkip})

			waAssertNotDeployed(t, r)
			waAssertOneAgentRecord(t, r)
			if got := string(gamRead(t, ws, waAgentRel(t, h))); got != before {
				t.Errorf("foreign file changed although the user chose skip:\n%q", got)
			}
		})
	}
}

func TestWorkflowUpdate_OutcomeIsCompletedWithSkipsExactlyWhenAnAgentIsNotDeployed(t *testing.T) {
	cases := []struct {
		name   string
		change func(t *testing.T, ws, h string)
		want   domain.Outcome
	}{
		{"created", func(t *testing.T, ws, h string) { waRemoveAgent(t, ws, h) }, domain.OutcomeSuccess},
		{"kept", func(t *testing.T, ws, h string) { waMakeModified(t, ws, h) }, domain.OutcomeSuccess},
		{"unreadable", func(t *testing.T, ws, h string) { waMakeUnreadable(t, ws, h) }, domain.OutcomeCompletedWithGaps},
		{"foreign-skipped", func(t *testing.T, ws, h string) { waMakeForeign(t, ws, h) }, domain.OutcomeCompletedWithGaps},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			ws := waWorkspace(t, hClaude)
			c.change(t, ws, hClaude)

			r := waRun(t, ws, hClaude, waOpts{conflict: domain.DecisionSkip})

			if r.err != nil {
				t.Fatalf("UpdateWorkflows: %v", r.err)
			}
			waAssertOutcome(t, r, c.want)
			if !strings.Contains(r.history, "=== END outcome="+string(c.want)+" ===") {
				t.Errorf("history.log lacks the END line with outcome %q", c.want)
			}
		})
	}
}

func TestWorkflowUpdate_FailedWriteOfARequiredAgentSkill_StillRevertsTheRun(t *testing.T) {
	ws := waWorkspace(t, hClaude)
	waRemoveAgent(t, ws, hClaude)
	skillRel := waSkillRel(t, ws)
	waRemoveSkill(t, ws)
	// A file where the skill's directory must go makes the skill's write fail.
	gamWrite(t, ws, filepath.ToSlash(filepath.Dir(skillRel)), "blocker")

	r := waRun(t, ws, hClaude, waOpts{})

	var reverted *app.RevertedRunError
	if !errors.As(r.err, &reverted) {
		t.Fatalf("error = %v, want *app.RevertedRunError", r.err)
	}
	if gamExists(ws, waAgentRel(t, hClaude)) {
		t.Error("the created agent survived the reversal of the failed run")
	}
	if !strings.Contains(r.latest, "failed") {
		t.Errorf("latest.log of the failed run has no failed line:\n%s", r.latest)
	}
}

// When the agents' directory cannot be created the run falls back to a non-atomic tier, so a
// failed write of the required agent does not revert the run: the agent is accounted for as not
// deployed, with a failed record, one log line and a "Skipped files" entry, and the outcome is
// completed-with-skips.
func TestWorkflowUpdate_FailedWriteOfTheRequiredAgent_IsAccountedForAsNotDeployed(t *testing.T) {
	ws := waWorkspace(t, hClaude)
	waRemoveAgent(t, ws, hClaude)
	agentDir := filepath.Dir(gamAbs(ws, waAgentRel(t, hClaude)))
	if err := os.RemoveAll(agentDir); err != nil {
		t.Fatalf("remove agents dir: %v", err)
	}
	// A file where the agents' directory must go makes the agent's write fail.
	if err := os.WriteFile(agentDir, []byte("blocker"), 0o644); err != nil {
		t.Fatalf("create blocker: %v", err)
	}

	r := waRun(t, ws, hClaude, waOpts{})

	if r.err != nil {
		t.Fatalf("UpdateWorkflows: %v", r.err)
	}
	ar, ok := waAction(r.sum)
	if !ok || ar.Taken != domain.TakenFailed || ar.Err == "" {
		t.Errorf("subagent action = %q err=%q (recorded %v), want a failed record with its error", ar.Taken, ar.Err, ok)
	}
	waAssertOneAgentRecord(t, r)
	if lines := waAgentLines(r.latest); len(lines) == 1 && !strings.Contains(lines[0], "failed") {
		t.Errorf("latest.log line for the subagent = %q, want a failed line", lines[0])
	}
	if todos := waSkippedTodos(r.sum); len(todos) != 1 || todos[0].Detail == "" {
		t.Errorf("Skipped files TODO items for the subagent = %+v, want exactly one with a reason", todos)
	}
	waAssertOutcome(t, r, domain.OutcomeCompletedWithGaps)
}

