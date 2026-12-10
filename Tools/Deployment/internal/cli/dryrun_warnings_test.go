package cli_test

// dryrun_warnings_test.go specifies the console warnings of --dry-run: a dry run of deploy,
// update or workflows prints the same "warning: " lines the real run prints for the same run
// summary (kept workflows, undelivered orchestrator content, role-forbidden regions), after the
// dry-run report and once each. agents and hooks print none, dry or real.

import (
	"bytes"
	"context"
	"reflect"
	"strings"
	"testing"

	"mosaic-deploy/internal/cli"
	"mosaic-deploy/internal/domain"
)

const keptWarningDry = "custom-kept is not in the catalog stack; kept as deployed, not updated or validated."

// dryRunWarningTodos returns the three warning kinds plus items that are never printed as warnings.
func dryRunWarningTodos() []domain.TodoItem {
	todos := []domain.TodoItem{
		{Category: domain.TodoManual, Subject: "custom-kept", Detail: keptWarningDry, Kind: domain.GapWorkflowKept},
	}
	return append(todos, regionWarningTodos()...)
}

// dryRunWarningSummary is a dry-run summary of mode c.mode with every warning kind in its TODO list.
func dryRunWarningSummary(ws string, c dryRunCommand) domain.RunSummary {
	s := dryRunSummary(ws, c.mode, dryRunPlan(ws, c.mode, false))
	s.Todos = dryRunWarningTodos()
	return s
}

// runRealRun runs the command of c without --dry-run (confirmed) against a service returning summary.
func runRealRun(t *testing.T, c dryRunCommand, summary domain.RunSummary) string {
	t.Helper()
	svc := &spyService{deployResp: summary, updateResp: summary, workflowsResp: summary,
		deployAgentsResp: summary, deployHooksResp: summary}
	args := []string{c.name, "--harness", "stub-harness", "--workspace", summary.WorkspacePath, "--auto-confirm"}
	var out bytes.Buffer
	cli.Run(context.Background(), args, svc, &out, &bytes.Buffer{})
	return out.String()
}

// warningModeCommands returns the dry-run commands whose real run prints workspace warnings.
func warningModeCommands(ws string) []dryRunCommand {
	return dryRunCommands(ws)[:3]
}

func TestDryRunWarnings_PrintSameWarningLinesAsRealRun(t *testing.T) {
	ws := "/ws/dry-run-warnings"
	for _, c := range warningModeCommands(ws) {
		t.Run(c.name, func(t *testing.T) {
			dry := dryRunWarningSummary(ws, c)
			realSum := dry
			realSum.DryRunPlan = nil

			dryOut, _, _, _ := runDryRun(t, c, dry)
			realOut := runRealRun(t, c, realSum)

			realLines := warningLines(realOut)
			if len(realLines) != 3 {
				t.Fatalf("real run printed %d warning lines, want 3; output:\n%s", len(realLines), realOut)
			}
			if got := warningLines(dryOut); !reflect.DeepEqual(got, realLines) {
				t.Errorf("dry-run warning lines = %q, want the real run's %q; output:\n%s", got, realLines, dryOut)
			}
		})
	}
}

func TestDryRunWarnings_PrintKeptWorkflowWarningInFull(t *testing.T) {
	ws := "/ws/dry-run-warnings"
	for _, c := range warningModeCommands(ws)[1:] {
		t.Run(c.name, func(t *testing.T) {
			s := dryRunSummary(ws, c.mode, dryRunPlan(ws, c.mode, false))
			s.Todos = []domain.TodoItem{
				{Category: domain.TodoManual, Subject: "custom-kept", Detail: keptWarningDry, Kind: domain.GapWorkflowKept},
			}

			out, _, _, _ := runDryRun(t, c, s)

			if !strings.Contains(out, "\nwarning: "+keptWarningDry+"\n") {
				t.Errorf("kept-workflow warning not printed in the dry run; output:\n%s", out)
			}
		})
	}
}

func TestDryRunWarnings_EachWarningPrintedOnce(t *testing.T) {
	ws := "/ws/dry-run-warnings"
	for _, c := range warningModeCommands(ws) {
		t.Run(c.name, func(t *testing.T) {
			out, _, _, _ := runDryRun(t, c, dryRunWarningSummary(ws, c))

			for _, detail := range []string{keptWarningDry, undeliveredDetail, roleForbiddenText} {
				if n := strings.Count(out, "warning: "+detail+"\n"); n != 1 {
					t.Errorf("warning %q printed %d times, want once; output:\n%s", detail, n, out)
				}
			}
		})
	}
}

func TestDryRunWarnings_FollowTheUnchangedReport(t *testing.T) {
	ws := "/ws/dry-run-warnings"
	for _, c := range warningModeCommands(ws) {
		t.Run(c.name, func(t *testing.T) {
			withWarnings := dryRunWarningSummary(ws, c)
			without := withWarnings
			without.Todos = nil

			outWith, _, _, _ := runDryRun(t, c, withWarnings)
			outWithout, _, _, _ := runDryRun(t, c, without)

			if len(warningLines(outWith)) == 0 {
				t.Fatalf("no warning lines in the dry run; output:\n%s", outWith)
			}
			if !strings.HasPrefix(outWith, outWithout) {
				t.Errorf("report changed or warnings precede it.\nwithout warnings:\n%s\nwith warnings:\n%s", outWithout, outWith)
			}
		})
	}
}

func TestDryRunWarnings_UnrelatedTodoItemsAreNotPrinted(t *testing.T) {
	ws := "/ws/dry-run-warnings"
	for _, c := range warningModeCommands(ws) {
		t.Run(c.name, func(t *testing.T) {
			s := dryRunSummary(ws, c.mode, dryRunPlan(ws, c.mode, false))
			s.Todos = []domain.TodoItem{regionWarningTodos()[0], regionWarningTodos()[3]}

			out, _, _, _ := runDryRun(t, c, s)

			if lines := warningLines(out); len(lines) != 0 {
				t.Errorf("unrelated TODO items printed as warnings: %q", lines)
			}
		})
	}
}

func TestDryRunWarnings_AgentsAndHooksPrintNone(t *testing.T) {
	ws := "/ws/dry-run-warnings"
	for _, c := range dryRunCommands(ws)[3:] {
		t.Run(c.name, func(t *testing.T) {
			dry := dryRunWarningSummary(ws, c)
			realSum := dry
			realSum.DryRunPlan = nil

			dryOut, _, _, _ := runDryRun(t, c, dry)
			realOut := runRealRun(t, c, realSum)

			if lines := warningLines(dryOut); len(lines) != 0 {
				t.Errorf("%s dry run printed warnings: %q", c.name, lines)
			}
			if lines := warningLines(realOut); len(lines) != 0 {
				t.Errorf("%s real run printed warnings: %q", c.name, lines)
			}
		})
	}
}
