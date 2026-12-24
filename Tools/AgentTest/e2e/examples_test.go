package e2e

// T18.11 — the documentation-grade sample suite: one full-workflow
// orchestrator-layer test and one single-decision subagent-layer test,
// authored under Tools/AgentTest/examples/ (distinct from
// testdata/examples/, which is pre-flight's own reference fixtures, parsed
// but never executed). This test runs both, selected by name, through the
// real entry point: a pre-flight failure or a run failure here breaks the
// build, so the samples cannot silently drift from the implementation they
// document. Further examples in the suite are checked by pre-flight but not
// run here, because this test's script only drives these two.

import (
	"path/filepath"
	"strings"
	"testing"

	"mosaic-agent-test/internal/cli"
	"mosaic-agent-test/internal/domain"
)

func TestExamples_DocumentationGradeSamples_PassPreflightAndRunGreen(t *testing.T) {
	requirementsRefinement := domain.CollaboratorIdentity{ToolName: "dispatch", AgentIdentity: "requirements-refinement"}
	researcher := domain.CollaboratorIdentity{ToolName: "dispatch", AgentIdentity: "researcher"}
	libResearcher := domain.CollaboratorIdentity{ToolName: "dispatch", AgentIdentity: "library-researcher"}
	planner := domain.CollaboratorIdentity{ToolName: "dispatch", AgentIdentity: "planner"}

	script := fakeOptionsFor([]subjectStep{
		invoke("dispatch", "requirements-refinement"),
		// No Result turn between these two Invoke turns: one concurrency
		// batch, matching the declared research-fanout parallel group.
		invoke("dispatch", "researcher"),
		invoke("dispatch", "library-researcher"),
		invoke("dispatch", "planner"),
		finish(`{"agent_instance_id":"orchestrator#5","run_id":"full-workflow-run","status_code":"SUCCESS","status_message":"Workflow complete."}`),
	},
	)
	details := map[string][]sidecarDetail{
		requirementsRefinement.Key(): {{AgentInstanceID: "requirements-refinement#1", TaskDescription: "Refine the requirements."}},
		researcher.Key():             {{AgentInstanceID: "researcher#2", TaskDescription: "Research the approach."}},
		libResearcher.Key():          {{AgentInstanceID: "library-researcher#3", TaskDescription: "Research candidate libraries."}},
		planner.Key():                {{AgentInstanceID: "planner#4", TaskDescription: "Write the plan for this workflow."}},
	}

	sampleIDs := []string{"full-workflow", "single-decision"}

	sc := Scenario{
		Dir: "examples",
		Args: []string{
			"run", filepath.Join(moduleRoot(t), "examples", "examples.suite.yaml"),
			"--tests", strings.Join(sampleIDs, ","),
			"--format", "json",
			"--subject-model", scenarioSubjectModel,
		},
		Script:            script,
		InvocationDetails: details,
		// single-decision shares this scenario's one Scenario.Script (every
		// stand-in process replays it from its start, whichever test the run
		// belongs to) but must not dispatch any collaborator at all: its own
		// stub registry is empty, and it exists to demonstrate a subject that
		// decides without dispatching anyone.
		SkipInvokeForTestIDs: []string{"single-decision"},
	}

	out := RunScenario(t, sc)

	if out.ExitCode != cli.ExitSuccess {
		t.Fatalf("RunScenario: exit code = %d, want %d (ExitSuccess) — the sample suite must pass pre-flight and run green\nstdout: %s\nstderr: %s",
			out.ExitCode, cli.ExitSuccess, out.Stdout, out.Stderr)
	}
	if out.Result.SuiteID != "documentation-examples" {
		t.Errorf("Result.SuiteID = %q, want %q\nstdout: %s", out.Result.SuiteID, "documentation-examples", out.Stdout)
	}

	byID := map[string]wireTestReportDoc{}
	for _, tr := range out.Result.Tests {
		byID[tr.TestName] = tr
	}

	for _, id := range sampleIDs {
		tr, ok := byID[id]
		if !ok {
			t.Fatalf("no result for sample test %q\nstdout: %s", id, out.Stdout)
		}
		if got := tr.Aggregate.Verdict; got != string(domain.VerdictPass) {
			t.Errorf("sample %q: Aggregate.Verdict = %q, want %q\nstdout: %s", id, got, domain.VerdictPass, out.Stdout)
		}
		for _, run := range tr.Runs {
			for _, a := range run.Assertions {
				// protocol_violations is not_evaluated rather than pass for
				// the full-workflow sample: it declares layer: orchestrator,
				// and protocol-message validation is suppressed for that
				// layer by design (see layer_rule_test.go) — not_evaluated
				// here is the correct outcome, not a failure.
				if a.Outcome != string(domain.AssertionPass) && a.Outcome != string(domain.AssertionNotEvaluated) {
					t.Errorf("sample %q: assertion %s(%s) outcome = %q, want %q or %q\nstdout: %s",
						id, a.Class, a.Target, a.Outcome, domain.AssertionPass, domain.AssertionNotEvaluated, out.Stdout)
				}
			}
		}
	}
}
