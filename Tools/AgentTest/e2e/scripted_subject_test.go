package e2e

// What the scripted subject can express through the real pipeline: finishing
// dispatches in any order, follow-ups while others run, a dispatch the harness
// rejects, artifacts and the human-in-the-loop flag, and a plugin that is not
// active.

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"mosaic-agent-test/internal/domain"
	"mosaic-agent-test/internal/harness/fake"
)

const scriptedDir = "testdata/e2e/scripted-subject"

func scriptedAgent(name string) *domain.CollaboratorIdentity {
	return &domain.CollaboratorIdentity{ToolName: "dispatch", AgentIdentity: name}
}

func background(agent, label string) fake.SubjectTurn {
	return fake.SubjectTurn{Invoke: scriptedAgent(agent), Label: label, Background: true}
}

func collect(labels ...string) fake.SubjectTurn {
	return fake.SubjectTurn{Collect: labels}
}

// runScripted runs one scenario of the scripted subject directory and returns
// what the subject observed.
func runScripted(t *testing.T, suiteFile string, plugin fake.PluginMode, turns ...fake.SubjectTurn) (Outcome, []traceEntry) {
	t.Helper()
	tracePath := filepath.Join(t.TempDir(), "trace.json")
	t.Setenv(traceEnvVar, tracePath)

	out := RunScenario(t, Scenario{
		Dir:       scriptedDir,
		SuitePath: suiteFile,
		Script: fake.Options{
			SubjectTurns: turns,
			Plugin:       plugin,
		},
	})

	var trace []traceEntry
	if data, err := os.ReadFile(tracePath); err == nil {
		if err := json.Unmarshal(data, &trace); err != nil {
			t.Fatalf("decoding the trace: %v", err)
		}
	}
	return out, trace
}

// requirePass fails unless the scenario's only run passed.
func requirePass(t *testing.T, out Outcome) {
	t.Helper()
	if out.ExitCode != 0 || len(out.Result.Tests) != 1 || out.Result.Tests[0].Aggregate.Verdict != "PASS" {
		t.Fatalf("exit %d, report:\n%s\nstderr:\n%s", out.ExitCode, out.Stdout, out.Stderr)
	}
}

// deliveredLabels lists the labels of the delivered dispatches in the order
// their replies arrived, and checks each got the reply of its own agent.
func deliveredLabels(t *testing.T, trace []traceEntry) string {
	t.Helper()
	var labels []string
	for _, e := range trace {
		if e.Kind != "deliver" {
			continue
		}
		labels = append(labels, e.Label)
		if !strings.Contains(e.Reply, `"`+e.Agent+` done"`) {
			t.Errorf("dispatch %q of %s got reply %q", e.Label, e.Agent, e.Reply)
		}
	}
	return strings.Join(labels, ",")
}

func TestScriptedSubject_FinishesDispatchesInTheChosenOrder(t *testing.T) {
	out, trace := runScripted(t, "open.suite.yaml", fake.PluginActive,
		background("alpha", "a"), background("beta", "b"), collect("b"), collect("a"))

	requirePass(t, out)
	if got := deliveredLabels(t, trace); got != "b,a" {
		t.Errorf("delivery order = %q, want b,a", got)
	}
}

func TestScriptedSubject_MakesAFollowUpWhileOthersRun(t *testing.T) {
	out, trace := runScripted(t, "open.suite.yaml", fake.PluginActive,
		background("alpha", "a"), background("beta", "b"), collect("a"),
		background("gamma", "c"), collect("c"), collect("b"))

	requirePass(t, out)
	if got := deliveredLabels(t, trace); got != "a,c,b" {
		t.Errorf("delivery order = %q, want a,c,b", got)
	}
}

func TestScriptedSubject_HarnessRejectionClosesOnlyThatDispatch(t *testing.T) {
	rejected := background("alpha", "a")
	rejected.HarnessFails = true

	out, trace := runScripted(t, "open.suite.yaml", fake.PluginActive,
		rejected, fake.SubjectTurn{Invoke: scriptedAgent("beta"), Label: "b"})

	requirePass(t, out)
	if got := deliveredLabels(t, trace); got != "b" {
		t.Errorf("delivered = %q, want only b", got)
	}
	var failed []traceEntry
	for _, e := range trace {
		if e.Kind == "harness_failed" {
			failed = append(failed, e)
		}
	}
	if len(failed) != 1 || failed[0].Label != "a" {
		t.Fatalf("trace = %+v, want one harness failure for a", trace)
	}
	if failed[0].Released != string(domain.OutcomeHalt) {
		t.Errorf("release of the rejected dispatch answered %q, want halt", failed[0].Released)
	}
}

func TestScriptedSubject_SendsArtifactsFlagAndRunID(t *testing.T) {
	invoke := fake.SubjectTurn{Invoke: scriptedAgent("alpha"), Label: "a", Message: &domain.TaskMessage{
		AgentInstanceID: "alpha#1",
		TaskDescription: "write the notes",
		InputArtifacts:  []string{"Orchestration-{run_id}/in.md"},
		OutputArtifacts: []string{"Orchestration-{run_id}/out.md"},
		HumanInTheLoop:  true,
	}}

	out, trace := runScripted(t, "message.suite.yaml", fake.PluginActive, invoke)

	requirePass(t, out)
	if len(out.Result.Tests[0].Runs) != 1 || out.Result.Tests[0].Runs[0].Run.RunID == "" {
		t.Fatalf("report has no run id:\n%s", out.Stdout)
	}
	want := "Orchestration-" + out.Result.Tests[0].Runs[0].Run.RunID + "/out.md"
	if len(trace) != 1 || !strings.Contains(trace[0].Reply, want) {
		t.Errorf("trace = %+v, want one reply naming %q", trace, want)
	}
}

func TestScriptedSubject_InactivePluginEndsAsAnInfrastructureFailure(t *testing.T) {
	for _, mode := range []fake.PluginMode{fake.PluginMissing, fake.PluginBroken} {
		t.Run(string(mode), func(t *testing.T) {
			out, trace := runScripted(t, "open.suite.yaml", mode,
				background("alpha", "a"), collect("a"))

			// The trace may be absent when the subject is stopped first.
			for _, e := range trace {
				if e.Kind != string(domain.OutcomeHalt) {
					t.Errorf("dispatch %q was answered %q, want only halt", e.Label, e.Kind)
				}
			}
			if len(out.Result.Tests) != 1 {
				t.Fatalf("report:\n%s\nstderr:\n%s", out.Stdout, out.Stderr)
			}
			aggregate := out.Result.Tests[0].Aggregate
			if !aggregate.InfrastructureFailure || aggregate.Counted != 0 {
				t.Errorf("aggregate = %+v, want an uncounted infrastructure failure", aggregate)
			}
			if len(aggregate.Exclusions) == 0 || aggregate.Exclusions[0].Reason != "infrastructure" ||
				!strings.Contains(aggregate.Exclusions[0].Detail, "plugin") {
				t.Errorf("exclusions = %+v, want infrastructure naming the plugin", aggregate.Exclusions)
			}
		})
	}
}
