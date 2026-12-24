package e2e

// What a parallel run reports when a reply is never released, or when the tool
// itself cannot answer a dispatch. A held reply is the subject's failure and
// counts; a fault of the setup or of the tool does not.

import (
	"slices"
	"strings"
	"testing"

	"mosaic-agent-test/internal/harness/fake"
)

const failuresDir = "testdata/e2e/parallel-failures"

// billingDispatch is a background planner that is then waited for.
func billingDispatch(extraOutputs ...string) []fake.SubjectTurn {
	d := planner("Billing", "billing", "planner-tdd#1")
	d.outputs = append(d.outputs, extraOutputs...)
	return []fake.SubjectTurn{d.turn(true), collect(d.label)}
}

// requireTextReport runs the scenario again with the text report and checks
// what a reader of it is told.
func requireTextReport(t *testing.T, dir, suiteFile string, plugin fake.PluginMode, turns []fake.SubjectTurn, texts ...string) {
	t.Helper()
	out := runParallel(t, dir, suiteFile, "text", plugin, turns)
	if out.ExitCode == 0 {
		t.Errorf("text run exit code = 0, want a failure")
	}
	for _, text := range texts {
		if !strings.Contains(string(out.Stdout), text) {
			t.Errorf("text report does not mention %q:\n%s", text, out.Stdout)
		}
	}
}

func TestParallelFailures_ReplyNeverReleasedCountsAsAFailure(t *testing.T) {
	// The subject asks for the reply, but never makes the dispatch it waits
	// for, and gives up.
	turns := billingDispatch()

	out := runParallel(t, failuresDir, "never-released.suite.yaml", "json", fake.PluginActive, turns)

	if _, order := out.deliveries(); order != "" {
		t.Errorf("replies were delivered for %q, want the reply held", order)
	}
	run := out.onlyRun(t)
	if run.Verdict != "FAIL" || !slices.Equal(run.Reasons, []string{"REPLY_HELD"}) {
		t.Errorf("verdict %q reasons %v, want FAIL for REPLY_HELD only", run.Verdict, run.Reasons)
	}
	aggregate := out.doc.Tests[0].Aggregate
	if aggregate.Counted != 1 || aggregate.Passed != 0 || aggregate.InfrastructureFailure || len(aggregate.Exclusions) != 0 {
		t.Errorf("aggregate = %+v, want one counted failed run", aggregate)
	}
	held := conditionDetails(run, "reply_held")
	for _, text := range []string{"dispatch 1", "planner-tdd", "plan-review", "Billing/Plan.md"} {
		if !strings.Contains(held, text) {
			t.Errorf("reply_held condition %q does not mention %q", held, text)
		}
	}
	requireTextReport(t, failuresDir, "never-released.suite.yaml", fake.PluginActive, turns,
		"reply_held", "plan-review")
}

// infrastructureCase is one way the tool itself fails to answer a dispatch.
type infrastructureCase struct {
	name, dir, suite string
	plugin           fake.PluginMode
	turns            []fake.SubjectTurn
	cause            []string // texts the reported cause must contain
}

func infrastructureCases() []infrastructureCase {
	return []infrastructureCase{
		{
			name: "stub files cannot be created", dir: failuresDir, suite: "uncreatable-files.suite.yaml",
			turns: billingDispatch(), cause: []string{"blocker"},
		},
		{
			name: "two stubs fit equally well", dir: failuresDir, suite: "equal-stubs.suite.yaml",
			turns: billingDispatch("Catalog/Plan.md"), cause: []string{"Billing/Plan.md", "Catalog/Plan.md"},
		},
		{
			name: "plugin not active", dir: burstDir, suite: "burst.suite.yaml", plugin: fake.PluginMissing,
			turns: billingDispatch(), cause: []string{"plugin"},
		},
	}
}

func TestParallelFailures_ToolFaultsAreNotCountedInPassRates(t *testing.T) {
	for _, c := range infrastructureCases() {
		t.Run(c.name, func(t *testing.T) {
			out := runParallel(t, c.dir, c.suite, "json", c.plugin, c.turns)

			if _, order := out.deliveries(); order != "" {
				t.Errorf("replies were delivered for %q, want none", order)
			}
			if len(out.doc.Tests) != 1 || len(out.doc.Tests[0].Runs) == 0 {
				t.Fatalf("report:\n%s\nstderr:\n%s", out.Stdout, out.Stderr)
			}
			aggregate := out.doc.Tests[0].Aggregate
			if aggregate.Counted != 0 || !aggregate.InfrastructureFailure {
				t.Errorf("aggregate = %+v, want no counted run and an infrastructure failure", aggregate)
			}
			if len(aggregate.Exclusions) == 0 {
				t.Fatalf("no exclusions:\n%s", out.Stdout)
			}
			for _, excluded := range aggregate.Exclusions {
				requireMentions(t, "exclusion detail", excluded.Detail, c.cause)
				if excluded.Reason != "infrastructure" {
					t.Errorf("exclusion reason = %q, want infrastructure", excluded.Reason)
				}
			}
			for _, run := range out.doc.Tests[0].Runs {
				if run.Verdict != "FAIL" || !slices.Contains(run.Reasons, "INFRASTRUCTURE") ||
					slices.Contains(run.Reasons, "ASSERTION") {
					t.Errorf("verdict %q reasons %v, want FAIL for INFRASTRUCTURE", run.Verdict, run.Reasons)
				}
				requireMentions(t, "condition", conditionDetails(run, "infrastructure_fault"), c.cause)
			}
			requireTextReport(t, c.dir, c.suite, c.plugin, c.turns,
				append([]string{"infrastructure"}, c.cause...)...)
		})
	}
}

func conditionDetails(run parallelRunReport, kind string) string {
	var details []string
	for _, c := range run.Conditions {
		if c.Kind == kind {
			details = append(details, c.Detail)
		}
	}
	return strings.Join(details, " | ")
}

func requireMentions(t *testing.T, what, got string, texts []string) {
	t.Helper()
	for _, text := range texts {
		if !strings.Contains(got, text) {
			t.Errorf("%s = %q, want it to mention %q", what, got, text)
		}
	}
}
