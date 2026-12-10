package app_test

// ambiguous_id_flows_test.go verifies, through the four id-resolving flows (deploy, deploy
// agents, update, workflow update), each as a real run and as a dry run, what happens when two
// corroborated deployed files declare the same agent id: by deploy stamp next to the planned
// file, by deploy stamp with neither file at the planned path, and by manifest record without a
// stamp.
//
// Verified behaviours:
//   - The run does not fail. It completes with skips; the agent is reported as one skipped
//     record, one "Skipped files" TODO entry and one skipped latest.log line, each naming the
//     agent, the id, every colliding file (forward-slash paths), Deploy as the decider and the
//     fix, and claiming no user choice. No other TODO entry concerns the agent.
//   - Every colliding file is byte-identical afterwards and has no backup; no file is created
//     at the agent's planned path. Every other agent, the skill and the hook are handled as
//     in the same run over a twin workspace without the duplicate.
//   - A real run writes the entry to the TODO file (deploy agents included, whose TODO
//     collector is reset before planning); a dry run writes nothing to the workspace.
//   - The dry run's plan lists the agent with the ambiguity reason, as the dry-run report and
//     the review show it.

import (
	"os"
	"strings"
	"testing"

	"mosaic-deploy/internal/domain"
)

func TestAmbiguousAgentID_EveryFlow_SkipsTheAgentAndReportsWhy(t *testing.T) {
	forEachAmbiguityCase(t, aiFlows(), []bool{false, true}, func(t *testing.T, f aiFlow, l aiLayout, dry bool) {
		sc := aiRunScenario(t, f, l, dry)

		aiAssertReportedSkip(t, sc.got, sc.conflicting)
	})
}

func TestAmbiguousAgentID_EveryFlow_LeavesTheCollidingFilesAndHandlesEverythingElseAsWithoutIt(t *testing.T) {
	forEachAmbiguityCase(t, aiFlows(), []bool{false, true}, func(t *testing.T, f aiFlow, l aiLayout, dry bool) {
		sc := aiRunScenario(t, f, l, dry)

		if sc.got.err != nil {
			t.Fatalf("flow failed: %v", sc.got.err)
		}
		aiAssertConflictingUnchanged(t, sc, l)
		aiAssertOthersAsBaseline(t, sc)
	})
}

func TestAmbiguousAgentID_RealRun_WritesTheSkippedEntryToTheTodoFile(t *testing.T) {
	forEachAmbiguityCase(t, aiFlows(), []bool{false}, func(t *testing.T, f aiFlow, l aiLayout, dry bool) {
		sc := aiRunScenario(t, f, l, dry)

		if sc.got.err != nil {
			t.Fatalf("flow failed: %v", sc.got.err)
		}
		if sc.got.sum.TodoFilePath == "" {
			t.Fatal("run summary names no TODO file; the skipped agent must be listed there")
		}
		b, err := os.ReadFile(sc.got.sum.TodoFilePath)
		if err != nil {
			t.Fatalf("read TODO file: %v", err)
		}
		srAssertText(t, "TODO file", string(b), append([]string{"Skipped files"}, aiReasonPhrases(sc.conflicting)...), aiForbidden)
	})
}

func TestAmbiguousAgentID_DryRun_WritesNothing(t *testing.T) {
	forEachAmbiguityCase(t, aiFlows(), []bool{true}, func(t *testing.T, f aiFlow, l aiLayout, dry bool) {
		sc := aiRunScenario(t, f, l, dry)

		if sc.got.err != nil {
			t.Fatalf("flow failed: %v", sc.got.err)
		}
		assertUnchanged(t, sc.wsBefore, snapshotDir(t, sc.ws))
	})
}

func TestAmbiguousAgentID_DryRun_PlanShowsTheAgentWithTheAmbiguityReason(t *testing.T) {
	forEachAmbiguityCase(t, aiFlows(), []bool{true}, func(t *testing.T, f aiFlow, l aiLayout, dry bool) {
		sc := aiRunScenario(t, f, l, dry)

		if sc.got.err != nil {
			t.Fatalf("flow failed: %v", sc.got.err)
		}
		if sc.got.sum.DryRunPlan == nil {
			t.Fatal("dry run summary carries no plan")
		}
		item, ok := findPlanItem(sc.got.sum.DryRunPlan.Items, aiAgent)
		if !ok {
			t.Fatalf("dry-run plan has no item for %s; the skipped agent must be shown", aiAgent)
		}
		if item.Action == domain.ActionCreate {
			t.Errorf("dry-run plan creates %s; an ambiguous agent is never created", aiAgent)
		}
		srAssertText(t, "dry-run plan reasons", strings.Join(item.Reasons, "\n"), aiReasonPhrases(sc.conflicting), aiForbidden)
	})
}
