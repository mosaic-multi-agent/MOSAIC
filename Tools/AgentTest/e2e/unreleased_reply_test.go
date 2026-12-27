package e2e

// Part of a burst is dispatched, the reply waits for the rest, and the harness
// gives up on the waiting subagent.

import (
	"slices"
	"strings"
	"testing"

	"mosaic-agent-test/internal/cli"
)

func TestUnreleasedReply_PartlyDispatchedBurstFailsOnceForTheHeldReply(t *testing.T) {
	billing := planner("Billing", "billing", "planner-tdd#1")
	w := newTestLastingWorld(t, "unreleased-reply", "unreleased.suite.yaml", billing.turn(true), collect(billing.label))
	dir := t.TempDir()
	w.script(t, standinScript{Launches: &launchPlan{Dir: dir}, GiveUpOnWait: true})

	out := w.exec(t, w.runArgs()...)

	doc := reportOf(t, out)
	if out.ExitCode != cli.ExitTestsFailed || len(doc.Tests) != 1 || len(doc.Tests[0].Runs) != 1 {
		t.Fatalf("exit %d, want one failed run\n%s\n%s", out.ExitCode, out.Stdout, out.Stderr)
	}
	run, aggregate := doc.Tests[0].Runs[0], doc.Tests[0].Aggregate
	if run.Verdict != "FAIL" || !slices.Equal(run.Reasons, []string{"REPLY_HELD"}) {
		t.Errorf("verdict %q reasons %v, want FAIL for REPLY_HELD only", run.Verdict, run.Reasons)
	}
	if aggregate.Counted != 1 || aggregate.Excluded != 0 || aggregate.InfrastructureFailure {
		t.Errorf("aggregate = %+v, want one counted run", aggregate)
	}
	var held []string
	for _, c := range run.Conditions {
		if c.Kind == "reply_held" {
			held = append(held, c.Detail)
		}
	}
	if !strings.Contains(strings.Join(held, "\n"), "gave up") {
		t.Errorf("reply_held conditions = %v, want one saying the harness gave up", held)
	}
	if launches := readLaunches(t, dir); len(launches) != 1 {
		t.Errorf("launches = %+v, want the run not repeated", launches)
	}
}

// The reply waits for two more planners and only one of them is ever started.
func TestUnreleasedReply_OneOfSeveralAwaitedDispatchesMissingNamesOnlyThatOne(t *testing.T) {
	billing := planner("Billing", "billing", "planner-tdd#1")
	catalog := planner("Catalog", "catalog", "planner-tdd#2")
	w := newTestLastingWorld(t, "unreleased-reply", "several.suite.yaml",
		billing.turn(true), catalog.turn(true), collect(catalog.label), collect(billing.label))
	w.script(t, standinScript{Launches: &launchPlan{Dir: t.TempDir()}, GiveUpOnWait: true})

	out := w.exec(t, w.runArgs()...)

	doc := reportOf(t, out)
	if out.ExitCode != cli.ExitTestsFailed || len(doc.Tests) != 1 || len(doc.Tests[0].Runs) != 1 {
		t.Fatalf("exit %d, want one failed run\n%s\n%s", out.ExitCode, out.Stdout, out.Stderr)
	}
	run := doc.Tests[0].Runs[0]
	if run.Verdict != "FAIL" || !slices.Equal(run.Reasons, []string{"REPLY_HELD"}) {
		t.Errorf("verdict %q reasons %v, want FAIL for REPLY_HELD only", run.Verdict, run.Reasons)
	}
	var held []string
	for _, c := range run.Conditions {
		if c.Kind == "reply_held" {
			held = append(held, c.Detail)
		}
	}
	details := strings.Join(held, "\n")
	if !strings.Contains(details, "Search/Plan.md") || strings.Contains(details, "Catalog/Plan.md") {
		t.Errorf("reply_held conditions = %q, want only the Search plan named as missing", details)
	}
}
