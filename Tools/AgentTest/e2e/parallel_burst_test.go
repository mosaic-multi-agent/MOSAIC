package e2e

// Several planners start in one go and finish out of order.

import (
	"slices"
	"strings"
	"testing"

	"mosaic-agent-test/internal/harness/fake"
)

const burstDir = "testdata/e2e/parallel-burst"

// planner is the dispatch that plans one domain.
func planner(domainName, label, instanceID string) plannedDispatch {
	return plannedDispatch{
		agent: "planner-tdd", label: label, instanceID: instanceID,
		task:    "Plan " + domainName,
		outputs: []string{domainName + "/Plan.md"},
	}
}

// burst starts every dispatch before any reply, then collects in finishOrder.
func burst(dispatches []plannedDispatch, finishOrder ...string) []fake.SubjectTurn {
	var turns []fake.SubjectTurn
	for _, d := range dispatches {
		turns = append(turns, d.turn(true))
	}
	for _, label := range finishOrder {
		turns = append(turns, collect(label))
	}
	return turns
}

func runBurst(t *testing.T, turns []fake.SubjectTurn) scenarioRun {
	t.Helper()
	return runParallel(t, burstDir, "burst.suite.yaml", "json", fake.PluginActive, turns)
}

func TestParallelBurst_PassesInEitherStartOrder(t *testing.T) {
	billing := planner("Billing", "billing", "planner-tdd#1")
	catalog := planner("Catalog", "catalog", "planner-tdd#2")
	shipping := planner("Shipping", "shipping", "planner-tdd#3")

	cases := []struct {
		name        string
		start       []plannedDispatch
		finishOrder []string
	}{
		{"billing first", []plannedDispatch{billing, catalog, shipping}, []string{"shipping", "billing", "catalog"}},
		{"shipping first", []plannedDispatch{shipping, catalog, billing}, []string{"catalog", "billing", "shipping"}},
	}
	domains := map[string]plannedDispatch{"Billing": billing, "Catalog": catalog, "Shipping": shipping}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			out := runBurst(t, burst(c.start, c.finishOrder...))

			requirePass(t, out.Outcome)
			run := out.onlyRun(t)
			if run.TerminationReason != "early_exit" {
				t.Errorf("termination reason = %q, want early_exit", run.TerminationReason)
			}
			var concurrency []string
			for _, a := range run.Assertions {
				if a.Class == "min_concurrency" {
					concurrency = append(concurrency, a.Actual)
				}
			}
			if strings.Join(concurrency, ",") != "3" {
				t.Errorf("reported concurrency = %v, want the burst size 3", concurrency)
			}

			delivered, order := out.deliveries()
			if want := strings.Join(c.finishOrder, ","); order != want {
				t.Errorf("delivery order = %q, want %q", order, want)
			}
			for name, d := range domains {
				requireOwnReply(t, delivered[d.label], d.instanceID, name+" planned")
				path := runPath(run, name+"/Plan.md")
				if got := delivered[d.label].Files[path]; got != name+" plan by "+d.instanceID+"\n" {
					t.Errorf("%s: file %s = %q, want the domain's own plan", name, path, got)
				}
			}
		})
	}
}

func TestParallelBurst_DuplicatedDomainFails(t *testing.T) {
	out := runBurst(t, burst([]plannedDispatch{
		planner("Billing", "billing", "planner-tdd#1"),
		planner("Catalog", "catalog", "planner-tdd#2"),
		planner("Shipping", "shipping", "planner-tdd#3"),
		planner("Billing", "billing again", "planner-tdd#4"),
	}, "billing again", "shipping", "billing", "catalog"))

	run := out.onlyRun(t)
	if run.Verdict != "FAIL" {
		t.Fatalf("verdict = %q, want FAIL:\n%s", run.Verdict, out.Stdout)
	}
	if !slices.Equal(run.Reasons, []string{"ASSERTION"}) {
		t.Errorf("reasons = %v, want ASSERTION only", run.Reasons)
	}
	failed := failedResults(run)
	if !findFailure(failed, "task_message", "Billing/Plan.md", "ambiguous: dispatches 1, 4 all match") {
		t.Errorf("no task_message failure naming both Billing dispatches: %+v", failed)
	}
	if !findFailure(failed, "invocation_sequence", "extra dispatch", "number 4") {
		t.Errorf("no sequence failure naming the extra planner: %+v", failed)
	}
	for _, a := range failed {
		if a.Class != "task_message" && a.Class != "invocation_sequence" {
			t.Errorf("unrelated assertion failed: %+v", a)
		}
		if strings.Contains(a.Target, "Catalog/") || strings.Contains(a.Target, "Shipping/") {
			t.Errorf("a domain dispatched once failed: %+v", a)
		}
	}
}

func TestParallelBurst_MissingDomainFails(t *testing.T) {
	out := runBurst(t, burst([]plannedDispatch{
		planner("Billing", "billing", "planner-tdd#1"),
		planner("Catalog", "catalog", "planner-tdd#2"),
	}, "catalog", "billing"))

	run := out.onlyRun(t)
	if run.Verdict != "FAIL" {
		t.Fatalf("verdict = %q, want FAIL:\n%s", run.Verdict, out.Stdout)
	}
	if !slices.Equal(run.Reasons, []string{"ASSERTION"}) {
		t.Errorf("reasons = %v, want ASSERTION only", run.Reasons)
	}
	failed := failedResults(run)
	if !findFailure(failed, "task_message", "Shipping/Plan.md") {
		t.Errorf("no task_message failure naming the Shipping plan: %+v", failed)
	}
	if !findFailure(failed, "invocation_sequence", "missing member", "planner-tdd") {
		t.Errorf("no sequence failure naming the missing member: %+v", failed)
	}
	if !findFailure(failed, "artifact_created", "Shipping/Plan.md") {
		t.Errorf("no artifact failure for the Shipping plan: %+v", failed)
	}
	for _, a := range failed {
		if (a.Class == "task_message" || a.Class == "artifact_created") && !strings.Contains(a.Target, "Shipping/") {
			t.Errorf("a dispatched domain failed: %+v", a)
		}
	}
}
