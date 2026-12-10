package app_test

// ambiguous_id_cli_test.go drives the deploy, agents, update and workflows commands over the
// real service wired as the binary wires it (the CLI's non-interactive interaction and one TODO
// collector shared by interaction, service and executor) on a deployed workspace of the
// ambiguous-id sample catalog in which two stamped files declare the same agent id.
//
// Verified behaviours:
//   - Each command ends with exit code 2 and outcome completed-with-skips in --output json, the
//     agent's record is skipped with the ambiguity reason, and nothing is reported as an error.
//   - Each command's --dry-run does the same, and its human report shows the agent with the
//     ambiguity reason (agent, id, every colliding file, the fix) while the workspace stays
//     unchanged.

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

// aiCLIDoc is the part of the JSON document of a run the tests look at.
type aiCLIDoc struct {
	Outcome domain.Outcome
	Actions []domain.ActionRecord
}

// aiCLIService builds the real service over the ambiguous-id sample catalog with the CLI's
// non-interactive interaction, sharing one TODO collector between interaction, service and
// executor.
func aiCLIService(t *testing.T) app.Service {
	t.Helper()
	root, err := filepath.Abs(filepath.Join("testdata", "ambiguousid", "catalog"))
	if err != nil {
		t.Fatalf("resolve catalog root: %v", err)
	}
	cat, err := catalog.Load(t.TempDir(), root)
	if err != nil {
		t.Fatalf("load ambiguous-id sample catalog: %v", err)
	}
	col := todo.NewCollector()
	return parityServiceWith(t, func(d *app.Deps) {
		d.Catalog = cat
		d.Todo = col
		d.Executor = deploy.NewExecutor(d.Manifest, d.Logger, col)
		d.Interaction = cli.NewInteraction(cli.PreAnswers{}, col, &bytes.Buffer{})
	})
}

// aiCLICommand is one command line over a workspace, without output or dry-run flags.
type aiCLICommand struct {
	name string
	args func(ws string) []string
}

func aiCLICommands() []aiCLICommand {
	common := func(ws string) []string { return []string{"--harness", hClaude, "--workspace", ws} }
	return []aiCLICommand{
		{name: "deploy", args: func(ws string) []string {
			return append(append([]string{"deploy"}, common(ws)...), "--workflows", waFlow, "--infrastructure", "", "--auto-confirm")
		}},
		{name: "agents", args: func(ws string) []string {
			return append(append([]string{"agents"}, common(ws)...), "--subagents", aiAgent+","+aiOther,
				"--utility", "", "--infra", "", "--standalone", "", "--yes")
		}},
		{name: "update", args: func(ws string) []string {
			return append(append([]string{"update"}, common(ws)...), "--auto-confirm")
		}},
		{name: "workflows", args: func(ws string) []string {
			return append(append([]string{"workflows"}, common(ws)...), "--workflows", waFlow, "--auto-confirm")
		}},
	}
}

// aiCLIWorkspace returns a deployed workspace with a stamped copy of the agent's file next to
// its planned file, and the forward-slash paths of both colliding files.
func aiCLIWorkspace(t *testing.T) (string, []string) {
	t.Helper()
	ws := aiDeployedWorkspace(t)
	return ws, aiLayoutNamed(t, "stamped-copy-next-to-planned-file").prepare(t, ws, true)
}

// aiCLIRun runs args through the CLI and returns stdout, stderr and the exit code.
func aiCLIRun(t *testing.T, args []string) (string, string, int) {
	t.Helper()
	var out, errOut bytes.Buffer
	code := cli.Run(context.Background(), args, aiCLIService(t), &out, &errOut)
	return out.String(), errOut.String(), code
}

// aiAssertNoError fails when stderr reports an error.
func aiAssertNoError(t *testing.T, stderr string) {
	t.Helper()
	if strings.Contains(strings.ToLower(stderr), "error") {
		t.Errorf("stderr reports an error; an ambiguous agent id is a skip:\n%s", stderr)
	}
}

// aiAssertJSONSkip checks the JSON document: outcome completed-with-skips and the agent's
// record skipped with the ambiguity reason.
func aiAssertJSONSkip(t *testing.T, stdout string, conflicting []string) {
	t.Helper()
	var doc aiCLIDoc
	if err := json.Unmarshal([]byte(stdout), &doc); err != nil {
		t.Fatalf("output is not one JSON document: %v\n%s", err, stdout)
	}
	if doc.Outcome != domain.OutcomeCompletedWithGaps {
		t.Errorf("JSON Outcome = %q, want %q", doc.Outcome, domain.OutcomeCompletedWithGaps)
	}
	for _, ar := range doc.Actions {
		if ar.Ref.Kind == domain.ArtifactAgent && ar.Ref.Key == aiAgent {
			if ar.Taken != domain.TakenSkipped {
				t.Errorf("record of %s = %q, want %q", aiAgent, ar.Taken, domain.TakenSkipped)
			}
			srAssertText(t, "JSON record Reason", ar.Reason, aiReasonPhrases(conflicting), aiForbidden)
			return
		}
	}
	t.Errorf("JSON actions have no record for %s: %+v", aiAgent, doc.Actions)
}

func TestAmbiguousAgentIDCommands_JSON_ExitTwoCompletedWithSkips(t *testing.T) {
	for _, c := range aiCLICommands() {
		for _, dry := range []bool{false, true} {
			name := c.name
			if dry {
				name += "-dry-run"
			}
			t.Run(name, func(t *testing.T) {
				defer aiFailOnPanic(t)
				ws, conflicting := aiCLIWorkspace(t)
				args := append(c.args(ws), "--output", "json")
				if dry {
					args = append(args, "--dry-run")
				}

				stdout, stderr, code := aiCLIRun(t, args)

				if code != cli.ExitWithSkips {
					t.Errorf("exit code = %d, want %d (completed with skips)\nstderr:\n%s", code, cli.ExitWithSkips, stderr)
				}
				aiAssertNoError(t, stderr)
				aiAssertJSONSkip(t, stdout, conflicting)
			})
		}
	}
}

func TestAmbiguousAgentIDCommands_DryRunReport_ShowsTheSkippedAgentAndWritesNothing(t *testing.T) {
	for _, c := range aiCLICommands() {
		t.Run(c.name, func(t *testing.T) {
			defer aiFailOnPanic(t)
			ws, conflicting := aiCLIWorkspace(t)
			before := snapshotDir(t, ws)

			stdout, stderr, code := aiCLIRun(t, append(c.args(ws), "--dry-run"))

			if code != cli.ExitWithSkips {
				t.Errorf("exit code = %d, want %d (completed with skips)\nstderr:\n%s", code, cli.ExitWithSkips, stderr)
			}
			aiAssertNoError(t, stderr)
			srAssertText(t, "dry-run report", stdout, aiReasonPhrases(conflicting), aiForbidden)
			assertUnchanged(t, before, snapshotDir(t, ws))
		})
	}
}
