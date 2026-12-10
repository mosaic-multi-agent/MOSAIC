package app_test

// workflow_update_accounting_dryrun_test.go specifies the dry run of the workflow-only update:
// the reviewed plan, the dry-run plan of the summary and the dry-run action records show, for
// the subagent the selected workflow references, the same per-agent result as a real run.
//
//	created (no file)          plan: create     record: created
//	created (overwrite chosen) plan: conflict   record: updated
//	kept (deployed copy)       plan: unchanged  record: unchanged, sole reason = kept reason
//	not deployed               plan: conflict   record: skipped with a reason; the plan item's
//	                                            last reason is that reason, naming what is wrong
//	                                            with the file (unreadable, not written by MOSAIC)
//
// A dry run writes nothing and ends with the outcome a real run would.

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"mosaic-deploy/internal/domain"
)

// waScenario is one per-agent situation with what a run must show for it.
type waScenario struct {
	name        string
	setup       func(t *testing.T, ws, harness string)
	opts        waOpts
	planAction  domain.PlanAction
	taken       domain.ActionTaken
	notDeployed bool
	// problem is the file-problem phrase the skip reason of a not deployed agent names.
	problem string
	kept    bool
}

func waScenarios() []waScenario {
	return []waScenario{
		{name: "created", setup: func(t *testing.T, ws, h string) { waRemoveAgent(t, ws, h) },
			planAction: domain.ActionCreate, taken: domain.TakenCreated},
		{name: "kept", setup: func(t *testing.T, ws, h string) { waMakeModified(t, ws, h) },
			planAction: domain.ActionUnchanged, taken: domain.TakenUnchanged, kept: true},
		{name: "unreadable", setup: func(t *testing.T, ws, h string) { waMakeUnreadable(t, ws, h) },
			planAction: domain.ActionConflict, taken: domain.TakenSkipped, notDeployed: true, problem: "could not be read"},
		{name: "foreign-skipped", setup: func(t *testing.T, ws, h string) { waMakeForeign(t, ws, h) },
			opts: waOpts{answer: domain.DecisionSkip}, planAction: domain.ActionConflict, taken: domain.TakenSkipped,
			notDeployed: true, problem: "not written by MOSAIC"},
		{name: "foreign-overwritten", setup: func(t *testing.T, ws, h string) { waMakeForeign(t, ws, h) },
			opts: waOpts{answer: domain.DecisionOverwrite}, planAction: domain.ActionConflict, taken: domain.TakenUpdated},
	}
}

// waSnapshot returns the content of every file under ws by relative path.
func waSnapshot(t *testing.T, ws string) map[string]string {
	t.Helper()
	out := map[string]string{}
	err := filepath.WalkDir(ws, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		b, rerr := os.ReadFile(p)
		if rerr != nil {
			return rerr
		}
		rel, _ := filepath.Rel(ws, p)
		out[filepath.ToSlash(rel)] = string(b)
		return nil
	})
	if err != nil {
		t.Fatalf("snapshot of %s: %v", ws, err)
	}
	return out
}

// waPlanAgent returns the subagent's item of a plan.
func waPlanAgent(t *testing.T, p *domain.Plan) domain.PlanItem {
	t.Helper()
	if p == nil {
		t.Fatal("no plan")
	}
	for _, it := range p.Items {
		if it.Ref.Kind == domain.ArtifactAgent && it.Ref.Key == waAgent {
			return it
		}
	}
	t.Fatalf("the plan has no item for the subagent: %+v", p.Items)
	return domain.PlanItem{}
}

func TestWorkflowUpdate_DryRun_PlanShowsThePerAgentResult(t *testing.T) {
	for _, sc := range waScenarios() {
		t.Run(sc.name, func(t *testing.T) {
			ws := waWorkspace(t, hClaude)
			sc.setup(t, ws, hClaude)
			o := sc.opts
			o.dry = true

			r := waRun(t, ws, hClaude, o)

			if r.err != nil {
				t.Fatalf("UpdateWorkflows: %v", r.err)
			}
			item := waPlanAgent(t, r.sum.DryRunPlan)
			if item.Action != sc.planAction {
				t.Errorf("dry-run plan action = %s, want %s", item.Action, sc.planAction)
			}
			last := ""
			if n := len(item.Reasons); n > 0 {
				last = item.Reasons[n-1]
			}
			if sc.notDeployed && !strings.Contains(last, sc.problem) {
				t.Errorf("last reason = %q, want the skip reason naming %q", last, sc.problem)
			}
			if !sc.notDeployed && (strings.Contains(last, "could not be read") || strings.Contains(last, "not written by MOSAIC")) {
				t.Errorf("last reason = %q, want no skip reason for an agent that is written or kept", last)
			}
			if sc.kept && (len(item.Reasons) != 1 || !strings.Contains(item.Reasons[0], "already deployed")) {
				t.Errorf("kept item reasons = %q, want exactly the kept reason", item.Reasons)
			}
		})
	}
}

func TestWorkflowUpdate_DryRun_ReviewedPlanEqualsTheDryRunPlanForTheAgent(t *testing.T) {
	for _, sc := range waScenarios() {
		t.Run(sc.name, func(t *testing.T) {
			ws := waWorkspace(t, hClaude)
			sc.setup(t, ws, hClaude)
			o := sc.opts
			o.dry = true

			r := waRun(t, ws, hClaude, o)

			if len(r.plans) != 1 {
				t.Fatalf("reviews = %d, want 1", len(r.plans))
			}
			reviewed, dry := waPlanAgent(t, &r.plans[0]), waPlanAgent(t, r.sum.DryRunPlan)
			if reviewed.Action != dry.Action || strings.Join(reviewed.Reasons, "|") != strings.Join(dry.Reasons, "|") {
				t.Errorf("reviewed item %+v differs from the dry-run item %+v", reviewed, dry)
			}
		})
	}
}

func TestWorkflowUpdate_DryRun_ActionRecordsAndOutcomeEqualARealRun(t *testing.T) {
	for _, sc := range waScenarios() {
		t.Run(sc.name, func(t *testing.T) {
			dryWs, realWs := waWorkspace(t, hClaude), waWorkspace(t, hClaude)
			sc.setup(t, dryWs, hClaude)
			sc.setup(t, realWs, hClaude)
			o := sc.opts

			o.dry = true
			dry := waRun(t, dryWs, hClaude, o)
			o.dry = false
			real := waRun(t, realWs, hClaude, o)

			if dry.err != nil || real.err != nil {
				t.Fatalf("errors: dry %v, real %v", dry.err, real.err)
			}
			dryAr, dok := waAction(dry.sum)
			realAr, rok := waAction(real.sum)
			if !dok || !rok || dryAr.Taken != sc.taken || realAr.Taken != sc.taken {
				t.Fatalf("subagent record: dry %q (%v), real %q (%v), want %q in both", dryAr.Taken, dok, realAr.Taken, rok, sc.taken)
			}
			if dryAr.Reason != realAr.Reason || (sc.notDeployed && dryAr.Reason == "") {
				t.Errorf("record reason: dry %q, real %q; want equal and set for a not deployed agent", dryAr.Reason, realAr.Reason)
			}
			if dry.sum.Outcome != real.sum.Outcome {
				t.Errorf("outcome: dry %q, real %q, want equal", dry.sum.Outcome, real.sum.Outcome)
			}
			want := domain.OutcomeSuccess
			if sc.notDeployed {
				want = domain.OutcomeCompletedWithGaps
			}
			waAssertOutcome(t, dry, want)
		})
	}
}

func TestWorkflowUpdate_DryRun_NotDeployedAgentIsLoggedWithItsReasonAndWritesNothing(t *testing.T) {
	for _, sc := range waScenarios() {
		if !sc.notDeployed {
			continue
		}
		t.Run(sc.name, func(t *testing.T) {
			ws := waWorkspace(t, hClaude)
			sc.setup(t, ws, hClaude)
			before := waSnapshot(t, ws)
			o := sc.opts
			o.dry = true

			r := waRun(t, ws, hClaude, o)

			if lines := waAgentLines(r.latest); len(lines) != 1 || !strings.Contains(lines[0], "skipped") || !strings.Contains(lines[0], "reason=") {
				t.Errorf("latest.log lines for the subagent = %q, want one skipped line with reason=", lines)
			}
			if todos := waSkippedTodos(r.sum); len(todos) != 1 {
				t.Errorf("Skipped files entries = %+v, want exactly one", todos)
			}
			after := waSnapshot(t, ws)
			for path, content := range before {
				if after[path] != content {
					t.Errorf("dry run changed %s", path)
				}
			}
			if len(after) != len(before) {
				t.Errorf("dry run changed the number of files: %d -> %d", len(before), len(after))
			}
		})
	}
}
