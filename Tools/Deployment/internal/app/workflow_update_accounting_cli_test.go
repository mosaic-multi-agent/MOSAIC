package app_test

// workflow_update_accounting_cli_test.go drives the real workflows command over the real
// service and checks what the console, the JSON document and the exit code say about the
// subagent the selected workflow references.
//
// Verified behaviours:
//   - Exit code 2 (completed with skips) exactly when an agent is not deployed; 0 for runs
//     with only created and kept agents. Dry runs follow the same rule.
//   - The dry-run report lists the agent as create, unchanged (kept) or conflict with a reason
//     line naming what is wrong with the file.
//   - The JSON document lists the agent's record as created, unchanged or skipped; only a
//     skipped record carries a Reason.

import (
	"bytes"
	"context"
	"encoding/json"
	"strings"
	"testing"

	"mosaic-deploy/internal/cli"
	"mosaic-deploy/internal/domain"
)

// waCLI runs the workflows command with the sample workflow and returns stdout and the exit code.
func waCLI(t *testing.T, ws string, extra ...string) (string, int) {
	t.Helper()
	var out bytes.Buffer
	args := append([]string{"workflows", "--harness", hClaude, "--workspace", ws, "--auto-confirm",
		"--workflows=" + waFlow}, extra...)
	code := cli.Run(context.Background(), args, waService(t, t.TempDir(), nil, nil), &out, &bytes.Buffer{})
	return out.String(), code
}

func TestWorkflowsCommand_ExitCodeIsTwoExactlyWhenAnAgentIsNotDeployed(t *testing.T) {
	for _, sc := range waScenarios() {
		for _, dry := range []bool{false, true} {
			name := sc.name
			if dry {
				name += "-dry-run"
			}
			t.Run(name, func(t *testing.T) {
				ws := waWorkspace(t, hClaude)
				sc.setup(t, ws, hClaude)
				conflict := "skip"
				if sc.opts.answer == domain.DecisionOverwrite {
					conflict = "overwrite"
				}
				extra := []string{"--conflict", conflict}
				if dry {
					extra = append(extra, "--dry-run")
				}

				out, code := waCLI(t, ws, extra...)

				want := cli.ExitSuccess
				if sc.notDeployed {
					want = cli.ExitWithSkips
				}
				if code != want {
					t.Errorf("exit code = %d, want %d; output:\n%s", code, want, out)
				}
			})
		}
	}
}

func TestWorkflowsCommand_DryRunReportListsCreatedKeptAndNotDeployedAgents(t *testing.T) {
	cases := []struct {
		scenario string
		line     string
		reason   string
	}{
		{"created", "  create ", ""},
		{"kept", "  unchanged ", "already deployed"},
		{"unreadable", "  locally-modified ", "could not be read"},
		{"foreign-skipped", "  locally-modified ", "not written by MOSAIC"},
	}
	for _, c := range cases {
		t.Run(c.scenario, func(t *testing.T) {
			sc := waScenarioNamed(t, c.scenario)
			ws := waWorkspace(t, hClaude)
			sc.setup(t, ws, hClaude)

			out, _ := waCLI(t, ws, "--dry-run", "--conflict", "skip")

			var agentBlock []string
			collecting := false
			for _, l := range strings.Split(out, "\n") {
				if strings.HasPrefix(l, "  ") && !strings.HasPrefix(l, "    ") {
					collecting = strings.Contains(l, waAgent)
				}
				if collecting {
					agentBlock = append(agentBlock, l)
				}
			}
			if len(agentBlock) == 0 || !strings.HasPrefix(agentBlock[0], c.line) {
				t.Fatalf("report has no %q line for %s:\n%s", c.line, waAgent, out)
			}
			if c.reason != "" && !strings.Contains(strings.Join(agentBlock, "\n"), c.reason) {
				t.Errorf("the lines of %s lack the reason %q:\n%s", waAgent, c.reason, strings.Join(agentBlock, "\n"))
			}
		})
	}
}

func waScenarioNamed(t *testing.T, name string) waScenario {
	t.Helper()
	for _, sc := range waScenarios() {
		if sc.name == name {
			return sc
		}
	}
	t.Fatalf("no scenario %q", name)
	return waScenario{}
}

func TestWorkflowsCommand_JsonListsTheAgentRecordAndOnlySkippedRecordsCarryAReason(t *testing.T) {
	cases := []struct {
		scenario string
		taken    string
		reason   bool
	}{
		{"created", "created", false},
		{"kept", "unchanged", false},
		{"unreadable", "skipped", true},
		{"foreign-skipped", "skipped", true},
	}
	for _, c := range cases {
		for _, dry := range []bool{false, true} {
			name := c.scenario
			if dry {
				name += "-dry-run"
			}
			t.Run(name, func(t *testing.T) {
				sc := waScenarioNamed(t, c.scenario)
				ws := waWorkspace(t, hClaude)
				sc.setup(t, ws, hClaude)
				extra := []string{"--conflict", "skip", "--output", "json"}
				if dry {
					extra = append(extra, "--dry-run")
				}

				out, _ := waCLI(t, ws, extra...)

				var doc struct {
					Actions []map[string]any
				}
				if err := json.Unmarshal([]byte(out), &doc); err != nil {
					t.Fatalf("output is not one JSON document: %v\n%s", err, out)
				}
				var rec map[string]any
				for _, a := range doc.Actions {
					if ref, ok := a["Ref"].(map[string]any); ok && ref["Key"] == waAgent {
						rec = a
					}
				}
				if rec == nil {
					t.Fatalf("JSON actions have no record for %s: %v", waAgent, doc.Actions)
				}
				if rec["Taken"] != c.taken {
					t.Errorf("Taken = %v, want %s", rec["Taken"], c.taken)
				}
				reason, has := rec["Reason"].(string)
				if has != c.reason || (c.reason && !strings.Contains(reason, sc.problem)) {
					t.Errorf("Reason = %q (present %v), want present=%v and a text naming %q", reason, has, c.reason, sc.problem)
				}
			})
		}
	}
}
