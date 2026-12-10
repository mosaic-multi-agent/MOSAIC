package app_test

// skip_reason_stubplan_test.go specifies skip reasons for plans that are hard to reach with the
// real planner: several conflicts in one run (the "Skip all remaining" latch) and a hook file
// conflict in the hooks flow. The plan comes from a stub planner; the executor and the TODO
// collector are real.
//
// Verified behaviours:
//   - "Skip all remaining" answered on the first conflict: the reason of that item and of every
//     later item decided by the latch says the user chose Skip all remaining (deploy, update).
//   - Each skipped item has exactly one "Skipped files" entry carrying its reason.
//   - Hooks flow: a hook file without a MOSAIC record is described with the neutral "Deploy has
//     no record of writing" phrase, never as locally modified, and the cause names the decider
//     (--conflict skip, answered Skip, prompt closed without an answer, a run that could not
//     ask, a dry run).

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"mosaic-deploy/internal/app"
	"mosaic-deploy/internal/app/interactiontest"
	"mosaic-deploy/internal/deploy"
	"mosaic-deploy/internal/domain"
	"mosaic-deploy/internal/manifest"
	"mosaic-deploy/internal/todo"
)

const (
	srHookKey    = "git-hooks"
	srHookTarget = ".mosaic/hooks/git-hooks/pre-commit"
)

// newSkipReasonStubDeps returns deps whose planner returns p, with the real executor and a real
// TODO collector.
func newSkipReasonStubDeps(t *testing.T, stub *interactiontest.Stub, p func(ws string) domain.Plan) (app.Deps, string) {
	t.Helper()
	deps, ws := newBaseDeps(t, stub)
	col := todo.NewCollector()
	deps.Todo = col
	deps.Planner = &stubPlanner{plan: p(ws)}
	deps.Executor = deploy.NewExecutor(manifest.NewStore(), &stubLogger{}, col)
	return deps, ws
}

// srSkippedTodosOf returns the "Skipped files" entries with the given subject.
func srSkippedTodosOf(sum domain.RunSummary, subject string) []domain.TodoItem {
	var out []domain.TodoItem
	for _, it := range sum.Todos {
		if it.Category == domain.TodoSkippedFiles && it.Subject == subject {
			out = append(out, it)
		}
	}
	return out
}

// srRecordOf returns the action record of the artifact with key.
func srRecordOf(t *testing.T, sum domain.RunSummary, key string) domain.ActionRecord {
	t.Helper()
	for _, ar := range sum.Actions {
		if ar.Ref.Key == key {
			return ar
		}
	}
	t.Fatalf("no action record for %s in %+v", key, sum.Actions)
	return domain.ActionRecord{}
}

// srAssertItemReason checks the skipped record of key and its single "Skipped files" entry.
func srAssertItemReason(t *testing.T, sum domain.RunSummary, key string, want, forbid []string) {
	t.Helper()
	ar := srRecordOf(t, sum, key)
	if ar.Taken != domain.TakenSkipped {
		t.Fatalf("record of %s = %q, want %q", key, ar.Taken, domain.TakenSkipped)
	}
	srAssertText(t, "record Reason of "+key, ar.Reason, want, forbid)
	todos := srSkippedTodosOf(sum, key)
	if len(todos) != 1 {
		t.Errorf("Skipped files entries for %s = %+v, want exactly one", key, todos)
		return
	}
	srAssertText(t, "Skipped files entry of "+key, todos[0].Detail, want, forbid)
}

func TestSkipReason_SkipAllRemaining_LatchedItemsNameTheUsersSkipAllChoice(t *testing.T) {
	flows := []struct {
		name string
		plan func(ws string) domain.Plan
		run  func(svc app.Service, ws string) (domain.RunSummary, error)
	}{
		{"deploy", threeConflictDeployPlan, func(svc app.Service, ws string) (domain.RunSummary, error) {
			return svc.DeployNew(context.Background(), app.DeployRequest{
				HarnessID: "stub-harness", WorkspacePath: ws, AutoConfirmPlan: true})
		}},
		{"update", threeConflictUpdatePlan, func(svc app.Service, ws string) (domain.RunSummary, error) {
			return svc.Update(context.Background(), app.UpdateRequest{
				HarnessID: "stub-harness", WorkspacePath: ws, AutoConfirmPlan: true})
		}},
	}
	for _, f := range flows {
		t.Run(f.name, func(t *testing.T) {
			stub := interactiontest.NewBuilder().
				AnswerSelectOne(domain.QLocalModification, "agent-a.md", "all:skip").
				AnswerReview(true).Build()
			deps, ws := newSkipReasonStubDeps(t, stub, f.plan)

			sum, err := f.run(app.New(deps), ws)

			if err != nil {
				t.Fatalf("flow failed: %v", err)
			}
			for _, key := range []string{"agent-a", "agent-b", "agent-c"} {
				srAssertItemReason(t, sum, key, []string{srCauseSkipAll}, []string{srCauseCouldNotAsk, srOldText})
			}
		})
	}
}

// srHookConflictPlan is a hooks plan with one conflict on a hook file.
func srHookConflictPlan(ws string) domain.Plan {
	p := hooksPlan(ws)
	p.Items = []domain.PlanItem{{
		Ref:        domain.ArtifactRef{Kind: domain.ArtifactHook, Key: srHookKey},
		TargetPath: srHookTarget,
		Action:     domain.ActionConflict,
		Reasons:    []string{"file exists on disk but has no manifest record for this target path; cannot confirm origin"},
	}}
	return p
}

func TestSkipReason_HookFileWithoutRecord_UsesTheNeutralProblemAndNamesTheDecider(t *testing.T) {
	cases := []struct {
		name     string
		stub     func() *interactiontest.Stub
		dry      bool
		conflict domain.ConflictDecision
		want     []string
		forbid   []string
	}{
		{name: "conflict-option", stub: srUnanswered, conflict: domain.DecisionSkip,
			want: []string{srCauseOption}, forbid: []string{srChoiceClaim, srCauseCouldNotAsk}},
		{name: "answered-skip", stub: func() *interactiontest.Stub {
			return interactiontest.NewBuilder().
				AnswerSelectOne(domain.QLocalModification, srHookTarget, string(domain.DecisionSkip)).
				AnswerSelectOne(domain.QLocalModification, filepath.FromSlash(srHookTarget), string(domain.DecisionSkip)).
				AnswerReview(true).Build()
		}, want: []string{srCauseSkip}, forbid: []string{srCauseSkipAll, srCauseCouldNotAsk}},
		{name: "prompt-closed", stub: func() *interactiontest.Stub {
			return interactiontest.NewBuilder().
				AnswerCancelledChoice(domain.QLocalModification, srHookTarget).
				AnswerCancelledChoice(domain.QLocalModification, filepath.FromSlash(srHookTarget)).
				AnswerReview(true).Build()
		}, want: []string{srCauseClosed}, forbid: []string{srChoiceClaim, srCauseCouldNotAsk}},
		{name: "could-not-ask", stub: srUnanswered,
			want: []string{srCauseCouldNotAsk, srCausePointer}, forbid: []string{srChoiceClaim, srCauseDryRun}},
		{name: "dry-run", stub: srUnanswered, dry: true,
			want: []string{srCauseDryRun, srCauseUndecided}, forbid: []string{srChoiceClaim, srCauseCouldNotAsk}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			deps, ws := newSkipReasonStubDeps(t, c.stub(), srHookConflictPlan)
			deps.Catalog = catalogWithHookBundles()
			srWriteWorkspaceFile(t, ws, srHookTarget, "#!/bin/sh\necho hand-made hook\n")

			sum, err := app.New(deps).DeployHooks(context.Background(), app.DeployHooksRequest{
				HarnessID: "stub-harness", WorkspacePath: ws, Scope: domain.ScopeProject,
				HookIDs: []string{srHookKey}, AutoConfirmPlan: true, DryRun: c.dry, ConflictDefault: c.conflict})

			if err != nil {
				t.Fatalf("DeployHooks: %v", err)
			}
			want := append([]string{srProblemNoRecord}, c.want...)
			forbid := append([]string{srProblemModified, srProblemForeign, srOldText}, c.forbid...)
			srAssertItemReason(t, sum, srHookKey, want, forbid)
		})
	}
}

// srWriteWorkspaceFile writes content to the workspace-relative path rel.
func srWriteWorkspaceFile(t *testing.T, ws, rel, content string) {
	t.Helper()
	p := filepath.Join(ws, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatalf("write %s: %v", rel, err)
	}
}
