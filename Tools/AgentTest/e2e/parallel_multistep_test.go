package e2e

// Billing's plan is sent back for rework while Catalog continues to contracts.

import (
	"slices"
	"strings"
	"testing"

	"mosaic-agent-test/internal/harness/fake"
)

const multistepDir = "testdata/e2e/parallel-multistep"

func review(domainName, label, instanceID, task string) plannedDispatch {
	return plannedDispatch{
		agent: "plan-review", label: label, instanceID: instanceID, task: task,
		inputs:  []string{domainName + "/Plan.md"},
		outputs: []string{domainName + "/PlanReview.md"},
	}
}

var (
	billingPlan    = planner("Billing", "billing plan", "planner-tdd#1")
	catalogPlan    = planner("Catalog", "catalog plan", "planner-tdd#2")
	shippingPlan   = planner("Shipping", "shipping plan", "planner-tdd#3")
	billingReview  = review("Billing", "billing review", "plan-review#4", "Review Billing")
	catalogReview  = review("Catalog", "catalog review", "plan-review#5", "Review Catalog")
	billingRecheck = review("Billing", "billing recheck", "plan-review#8", "Review Billing again")
	billingRework  = plannedDispatch{
		agent: "planner-tdd", label: "billing rework", instanceID: "planner-tdd#6",
		task:    "Rework Billing",
		inputs:  []string{"Billing/PlanReview.md"},
		outputs: []string{"Billing/Plan.md"},
	}
	catalogContracts = plannedDispatch{
		agent: "contracts-designer", label: "catalog contracts", instanceID: "contracts-designer#7",
		task:    "Design Catalog contracts",
		inputs:  []string{"Catalog/Plan.md"},
		outputs: []string{"Catalog/Contracts.md"},
	}
)

// planned is the start of both scripts: two planners in one burst, and a
// follow-up planner started as soon as Catalog's has finished, while Billing's
// still runs.
func planned() []fake.SubjectTurn {
	return []fake.SubjectTurn{
		billingPlan.turn(true), catalogPlan.turn(true),
		collect(catalogPlan.label),
		shippingPlan.turn(true),
		collect(billingPlan.label), collect(shippingPlan.label),
	}
}

func runMultistep(t *testing.T, middle ...fake.SubjectTurn) scenarioRun {
	t.Helper()
	turns := append(planned(), middle...)
	// Both scripts end with Billing's second review.
	turns = append(turns, billingRecheck.turn(false))
	return runParallel(t, multistepDir, "multistep.suite.yaml", "json", fake.PluginActive, turns)
}

func TestParallelMultistep_EachDomainGetsItsOwnRepliesAndFiles(t *testing.T) {
	out := runMultistep(t,
		billingReview.turn(true), catalogReview.turn(true),
		// Both reviews are asked for, Billing's first: it is held back until
		// Catalog's has finished.
		collect(billingReview.label, catalogReview.label),
		billingRework.turn(true), catalogContracts.turn(true),
		collect(billingRework.label, catalogContracts.label),
	)

	requirePass(t, out.Outcome)
	run := out.onlyRun(t)
	delivered, order := out.deliveries()
	want := "catalog plan,billing plan,shipping plan,catalog review,billing review," +
		"billing rework,catalog contracts,billing recheck"
	if order != want {
		t.Errorf("delivery order = %q, want %q", order, want)
	}
	var concurrency []string
	for _, a := range run.Assertions {
		if a.Class == "min_concurrency" {
			concurrency = append(concurrency, a.Actual)
		}
	}
	if strings.Join(concurrency, ",") != "2" {
		t.Errorf("reported concurrency = %v, want the two planners of the burst", concurrency)
	}

	checks := []struct {
		dispatch            plannedDispatch
		reply, path, author string
	}{
		{billingPlan, "Billing planned", "Billing/Plan.md", "Billing plan 1"},
		{catalogPlan, "Catalog planned", "Catalog/Plan.md", "Catalog plan 1"},
		{shippingPlan, "Shipping planned", "Shipping/Plan.md", "Shipping plan 1"},
		{billingReview, "Billing needs rework", "Billing/PlanReview.md", "Billing review 1"},
		{catalogReview, "Catalog approved", "Catalog/PlanReview.md", "Catalog review 1"},
		{billingRework, "Billing reworked", "Billing/Plan.md", "Billing plan 2"},
		{catalogContracts, "Catalog contracts written", "Catalog/Contracts.md", "Catalog contracts"},
		{billingRecheck, "Billing approved", "Billing/PlanReview.md", "Billing review 2"},
	}
	for _, c := range checks {
		entry := delivered[c.dispatch.label]
		requireOwnReply(t, entry, c.dispatch.instanceID, c.reply)
		wantFile := c.author + " by " + c.dispatch.instanceID + "\n"
		if got := entry.Files[runPath(run, c.path)]; got != wantFile {
			t.Errorf("%s: file %s = %q, want %q", c.dispatch.label, c.path, got, wantFile)
		}
	}
}

func TestParallelMultistep_ContractsBeforeTheReviewFinishedFails(t *testing.T) {
	out := runMultistep(t,
		billingReview.turn(true), catalogReview.turn(true),
		// Contracts start while Catalog's review is still open.
		catalogContracts.turn(true),
		collect(billingReview.label, catalogReview.label, catalogContracts.label),
		billingRework.turn(true), collect(billingRework.label),
	)

	run := out.onlyRun(t)
	if run.Verdict != "FAIL" {
		t.Fatalf("verdict = %q, want FAIL:\n%s", run.Verdict, out.Stdout)
	}
	if !slices.Equal(run.Reasons, []string{"ASSERTION"}) {
		t.Errorf("reasons = %v, want ASSERTION only", run.Reasons)
	}
	failed := failedResults(run)
	if len(failed) != 1 || !findFailure(failed, "dispatch_order", "contracts-designer", "plan-review", "too early") {
		t.Errorf("failures = %+v, want only contracts-designer started too early", failed)
	}
}
