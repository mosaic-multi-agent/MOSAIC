package app_test

// ambiguous_id_new_agent_test.go verifies that an agent whose id two corroborated deployed
// files declare is treated as deployed, not as a new agent: update and workflow update ask no
// model question for it and no flow creates it, and nothing removes, renames or backs up the
// colliding files or drops their manifest records.
//
// Verified behaviours:
//   - Update (without model pre-answers) and workflow update never ask the agent's model
//     question and ask the same model questions as the run without the duplicate.
//   - No flow records a create for the agent, and no file appears at its planned path when
//     neither colliding file is there.
//   - A real run keeps the manifest records of the colliding files as they were and adds no
//     record of the agent at the planned path when neither colliding file is there. (A record
//     whose file no longer exists is dropped by every run's manifest reconciliation; that is
//     not part of the ambiguity handling and is not asserted here.)

import (
	"context"
	"path/filepath"
	"reflect"
	"testing"

	"mosaic-deploy/internal/app"
	"mosaic-deploy/internal/domain"
)

// aiFlowsAskingModels are update and workflow update with no model pre-answer, so a model
// question for a new agent would be asked.
func aiFlowsAskingModels() []aiFlow {
	return []aiFlow{
		{name: "update", run: func(svc app.Service, ws string, dry bool) (domain.RunSummary, error) {
			return svc.Update(context.Background(), app.UpdateRequest{
				HarnessID: hClaude, WorkspacePath: ws, AutoConfirmPlan: true, DryRun: dry})
		}},
		aiFlowsNamed("workflow-update")[0],
	}
}

// aiModelQuestions returns the model questions the run asked, in order.
func aiModelQuestions(r aiResult) []string {
	var out []string
	for _, c := range r.stub.Calls() {
		if c.ID == domain.QAgentModel || c.ID == domain.QTierModel {
			out = append(out, string(c.ID)+":"+c.Subject)
		}
	}
	return out
}

func TestAmbiguousAgentID_UpdateFlows_AskNoModelQuestionForTheAgent(t *testing.T) {
	forEachAmbiguityCase(t, aiFlowsAskingModels(), []bool{false, true}, func(t *testing.T, f aiFlow, l aiLayout, dry bool) {
		sc := aiRunScenario(t, f, l, dry)

		if sc.got.err != nil {
			t.Fatalf("flow failed: %v", sc.got.err)
		}
		if sc.got.stub.WasAsked(domain.QAgentModel, aiAgent) {
			t.Errorf("the model question of %s was asked; an ambiguous agent is deployed, not new", aiAgent)
		}
		if got, want := aiModelQuestions(sc.got), aiModelQuestions(sc.baseline); !reflect.DeepEqual(got, want) {
			t.Errorf("model questions = %q, want those of the run without the duplicate %q", got, want)
		}
	})
}

func TestAmbiguousAgentID_EveryFlow_NeverCreatesTheAgent(t *testing.T) {
	forEachAmbiguityCase(t, aiFlows(), []bool{false, true}, func(t *testing.T, f aiFlow, l aiLayout, dry bool) {
		sc := aiRunScenario(t, f, l, dry)

		if sc.got.err != nil {
			t.Fatalf("flow failed: %v", sc.got.err)
		}
		for _, ar := range sc.got.sum.Actions {
			if ar.Ref.Kind == domain.ArtifactAgent && ar.Ref.Key == aiAgent && ar.Taken == domain.TakenCreated {
				t.Errorf("record %+v creates the ambiguous agent; it must be skipped", ar)
			}
		}
		if planned := waAgentRel(t, hClaude); !l.plannedAmong && gamExists(sc.ws, planned) {
			t.Errorf("a file was written at the agent's planned path %s", planned)
		}
	})
}

func TestAmbiguousAgentID_RealRun_KeepsTheCollidingFilesManifestRecords(t *testing.T) {
	forEachAmbiguityCase(t, aiFlows(), []bool{false}, func(t *testing.T, f aiFlow, l aiLayout, dry bool) {
		sc := aiRunScenario(t, f, l, dry)

		if sc.got.err != nil {
			t.Fatalf("flow failed: %v", sc.got.err)
		}
		before := aiEntriesAt(sc.records, sc.conflicting)
		if l.plannedAmong && len(before) == 0 {
			t.Fatal("the colliding file at the planned path had no manifest record before the run; nothing to compare")
		}
		after := waAgentEntries(t, sc.ws)
		if got := aiEntriesAt(after, sc.conflicting); !reflect.DeepEqual(got, before) {
			t.Errorf("manifest records of the colliding files = %+v, want them kept as they were %+v", got, before)
		}
		if planned := waAgentRel(t, hClaude); !l.plannedAmong {
			if got := aiEntriesAt(after, []string{planned}); len(got) != 0 {
				t.Errorf("manifest records %+v at the planned path %s; the agent must not be recorded there", got, planned)
			}
		}
	})
}

// aiEntriesAt returns the entries whose target path is one of rels (forward-slash paths).
func aiEntriesAt(entries []domain.ManifestEntry, rels []string) []domain.ManifestEntry {
	var out []domain.ManifestEntry
	for _, e := range entries {
		for _, rel := range rels {
			if filepath.ToSlash(e.TargetPath) == rel {
				out = append(out, e)
				break
			}
		}
	}
	return out
}
