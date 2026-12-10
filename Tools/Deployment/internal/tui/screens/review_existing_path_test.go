package screens_test

// review_existing_path_test.go verifies that the plan review names the file on disk for an item
// whose existing file sits under another name than its target path.
//
// Verified behaviours:
//   - The item line keeps the target path and adds the existing file.
//   - An item at its target path has no existing-file suffix.

import (
	"strings"
	"testing"

	"mosaic-deploy/internal/domain"
	"mosaic-deploy/internal/tui/screens"
)

// itemLine returns the rendered line that shows the agent key, or "" when there is none.
func itemLine(view, key string) string {
	for _, l := range strings.Split(view, "\n") {
		if strings.Contains(l, "agent:"+key) {
			return l
		}
	}
	return ""
}

func TestReviewScreen_ItemWithExistingPath_LineNamesFileOnDisk(t *testing.T) {
	p := planWithItems(domain.ModeUpdateWorkspace, []domain.PlanItem{{
		Ref: agentRef("worker"), TargetPath: "Agents/worker.agent.md",
		ExistingPath: "Agents/my-worker.agent.md", Action: domain.ActionConflict,
	}})

	line := itemLine(screens.NewReviewScreen(p, 160, 80, plainStyles()).View(), "worker")

	if line == "" {
		t.Fatal("no item line for worker in the review")
	}
	if !strings.Contains(line, "Agents/worker.agent.md") {
		t.Errorf("line %q lacks the target path", line)
	}
	if !strings.HasSuffix(strings.TrimRight(line, " "), "(existing file: Agents/my-worker.agent.md)") {
		t.Errorf("line %q does not end with the existing file", line)
	}
}

func TestReviewScreen_ItemWithoutExistingPath_LineHasNoExistingFileSuffix(t *testing.T) {
	p := planWithItems(domain.ModeUpdateWorkspace, []domain.PlanItem{{
		Ref: agentRef("worker"), TargetPath: "Agents/worker.agent.md", Action: domain.ActionConflict,
	}})

	line := itemLine(screens.NewReviewScreen(p, 160, 80, plainStyles()).View(), "worker")

	if line == "" {
		t.Fatal("no item line for worker in the review")
	}
	if strings.Contains(line, "existing file") {
		t.Errorf("line %q names an existing file for an item at its target path", line)
	}
}
