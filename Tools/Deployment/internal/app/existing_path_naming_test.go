package app_test

// existing_path_naming_test.go verifies that conflict prompts and plan items name the file that
// really exists when an agent's deployed file sits under another name than its target path.
//
// Verified behaviours:
//   - The conflict prompt of an item with an on-disk path is about that file (subject and title
//     name it, the title also names the target) and the flow still completes: decisions stay
//     keyed by the target path.
//   - The prompt of an item without an on-disk path is unchanged.
//   - Through the real planner, a stamped renamed agent file yields an item carrying the file on
//     disk whose reasons name it and never the planned path where no file exists.

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	"mosaic-common/agentfields"
	"mosaic-deploy/internal/app"
	"mosaic-deploy/internal/app/interactiontest"
	"mosaic-deploy/internal/domain"
)

// questionCapturingInteraction records every choice question it is asked.
type questionCapturingInteraction struct {
	*interactiontest.Stub
	choices []domain.ChoiceQuestion
}

func (q *questionCapturingInteraction) SelectOne(ctx context.Context, cq domain.ChoiceQuestion) (domain.ChoiceAnswer, error) {
	q.choices = append(q.choices, cq)
	return q.Stub.SelectOne(ctx, cq)
}

// localModificationQuestion returns the one conflict question asked, failing when it was not asked once.
func (q *questionCapturingInteraction) localModificationQuestion(t *testing.T) domain.ChoiceQuestion {
	t.Helper()
	var found []domain.ChoiceQuestion
	for _, c := range q.choices {
		if c.ID == domain.QLocalModification {
			found = append(found, c)
		}
	}
	if len(found) != 1 {
		t.Fatalf("conflict question asked %d times, want once", len(found))
	}
	return found[0]
}

const (
	promptTarget = ".mosaic/test-runner.md"
	promptOnDisk = ".mosaic/my-runner.md"
)

// conflictItem returns a conflict item for the flow agent with the given on-disk path.
func conflictItem(existing string) domain.PlanItem {
	return domain.PlanItem{
		Ref:          domain.ArtifactRef{Kind: domain.ArtifactAgent, Key: flowAgentKey},
		TargetPath:   promptTarget,
		ExistingPath: existing,
		Action:       domain.ActionConflict,
		Conflict:     &domain.LocalModification{RecordedHash: "sha256:old", CurrentHash: "sha256:new"},
	}
}

// promptFlow is one flow that asks the conflict question for the items of a stub planner.
type promptFlow struct {
	name string
	mode domain.RunMode
	run  func(svc app.Service, ws string) error
}

func promptFlows() []promptFlow {
	return []promptFlow{
		{"deploy", domain.ModeDeployWorkspace, func(svc app.Service, ws string) error {
			_, err := svc.DeployNew(context.Background(), newDeployRequest(ws, "stub-harness", []string{"quick-fix"}))
			return err
		}},
		{"deploy-agents", domain.ModeDeployAgents, func(svc app.Service, ws string) error {
			_, err := svc.DeployAgents(context.Background(), app.DeployAgentsRequest{
				HarnessID: "stub-harness", WorkspacePath: ws, Scope: domain.ScopeProject,
				SubagentIDs:     []string{flowAgentKey},
				SkipAll:         map[domain.QuestionID]bool{domain.QTierModel: true, domain.QAgentModel: true},
				AutoConfirmPlan: true,
			})
			return err
		}},
	}
}

// askPromptQuestion runs the flow over a stub planner returning item and returns the conflict
// question that was asked, with the flow error.
func askPromptQuestion(t *testing.T, f promptFlow, item domain.PlanItem) (domain.ChoiceQuestion, error) {
	t.Helper()
	answerSubject := item.TargetPath
	if item.ExistingPath != "" {
		answerSubject = item.ExistingPath
	}
	capture := &questionCapturingInteraction{Stub: interactiontest.NewBuilder().
		AnswerSelectOne(domain.QLocalModification, answerSubject, string(domain.DecisionOverwrite)).
		AnswerReview(true).Build()}
	deps, ws := newBaseDeps(t, capture.Stub)
	deps.Interaction = capture
	deps.Planner = &stubPlanner{plan: domain.Plan{
		Mode: f.mode, Harness: minimalHarness, WorkspacePath: ws, Scope: domain.ScopeProject,
		Items: []domain.PlanItem{item}, Workflows: []string{"quick-fix"},
	}}
	err := f.run(app.New(deps), ws)
	return capture.localModificationQuestion(t), err
}

func TestConflictPrompt_ItemWithOnDiskPath_NamesFileOnDisk(t *testing.T) {
	for _, f := range promptFlows() {
		t.Run(f.name, func(t *testing.T) {
			q, err := askPromptQuestion(t, f, conflictItem(promptOnDisk))

			if err != nil {
				t.Fatalf("flow failed: %v; decisions must stay keyed by the target path", err)
			}
			if q.Subject != promptOnDisk {
				t.Errorf("Subject = %q, want the file on disk %q", q.Subject, promptOnDisk)
			}
			if !strings.Contains(q.Title, promptOnDisk) {
				t.Errorf("Title = %q, want it to name the file on disk %q", q.Title, promptOnDisk)
			}
			if !strings.Contains(q.Title, promptTarget) {
				t.Errorf("Title = %q, want it to also name the target %q", q.Title, promptTarget)
			}
		})
	}
}

func TestConflictPrompt_ItemWithoutOnDiskPath_NamesTargetPathAsBefore(t *testing.T) {
	for _, f := range promptFlows() {
		t.Run(f.name, func(t *testing.T) {
			q, err := askPromptQuestion(t, f, conflictItem(""))

			if err != nil {
				t.Fatalf("flow failed: %v", err)
			}
			if q.Subject != promptTarget {
				t.Errorf("Subject = %q, want %q", q.Subject, promptTarget)
			}
			if q.Title != "Locally modified file: "+promptTarget {
				t.Errorf("Title = %q, want the unchanged title", q.Title)
			}
		})
	}
}

func TestFlows_StampedRenamedAgent_ItemAndReasonsNameFileOnDisk(t *testing.T) {
	forEachFlow(t, func(t *testing.T, f flowRun, dry bool) {
		if f.name == "workflow-update" {
			t.Skip("workflow update admits only newly required agents")
		}
		onDisk := filepath.Join(flowAgentsSubdir, "renamed.md")
		p, _, err := runFlow(t, f, dry, flowSetup{files: func(t *testing.T, dir string) {
			flowIDFile(t, dir, "renamed.md", agentfields.VersionStampKeys()[0])
		}})

		if err != nil {
			t.Fatalf("flow failed: %v", err)
		}
		item, ok := findPlanItem(p.Items, flowAgentKey)
		if !ok {
			t.Fatalf("plan has no item for %s", flowAgentKey)
		}
		if item.ExistingPath != onDisk {
			t.Errorf("ExistingPath = %q, want the file on disk %q", item.ExistingPath, onDisk)
		}
		if item.TargetPath != sameNameTarget() {
			t.Errorf("TargetPath = %q, want the planned path %q", item.TargetPath, sameNameTarget())
		}
		if len(item.Reasons) == 0 || !strings.Contains(item.Reasons[0], onDisk) {
			t.Errorf("Reasons = %q, want the first to name the file on disk %q", item.Reasons, onDisk)
		}
		for _, r := range item.Reasons {
			if strings.Contains(r, sameNameTarget()) {
				t.Errorf("reason %q names %q where no file exists", r, sameNameTarget())
			}
		}
	})
}
