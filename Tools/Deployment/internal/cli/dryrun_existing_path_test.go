package cli_test

// dryrun_existing_path_test.go specifies how the dry-run report names an existing file that
// sits under another name than the item's target path (a renamed MOSAIC deployment).
//
// Verified behaviours:
//   - An item with an on-disk path prints its action line with the target path followed by the
//     existing file, so the report names the file that really exists.
//   - An item without an on-disk path keeps the plain action line.

import (
	"fmt"
	"strings"
	"testing"

	"mosaic-deploy/internal/cli"
	"mosaic-deploy/internal/domain"
)

func existingPathPlan(ws string, mode domain.RunMode, existing string) *domain.Plan {
	return &domain.Plan{
		Mode:          mode,
		WorkspacePath: ws,
		Items: []domain.PlanItem{
			{Ref: domain.ArtifactRef{Kind: domain.ArtifactAgent, Key: "alpha"}, TargetPath: ".github/agents/alpha.agent.md",
				ExistingPath: existing, Action: domain.ActionConflict, Reasons: []string{"locally modified"}},
		},
	}
}

func TestDryRunCommands_ItemWithExistingPath_LineNamesFileOnDisk(t *testing.T) {
	ws := "/ws/dry-run"
	for _, c := range dryRunCommands(ws) {
		t.Run(c.name, func(t *testing.T) {
			plan := existingPathPlan(ws, c.mode, ".github/agents/my-alpha.agent.md")

			out, _, code, _ := runDryRun(t, c, dryRunSummary(ws, c.mode, plan))

			if code != cli.ExitSuccess {
				t.Fatalf("exit code = %d, want success", code)
			}
			want := fmt.Sprintf("  %s .github/agents/alpha.agent.md (existing file: .github/agents/my-alpha.agent.md)\n", domain.ActionConflict)
			if !strings.Contains(out, want) {
				t.Errorf("report lacks the line %q:\n%s", want, out)
			}
			if !strings.Contains(out, "    - locally modified\n") {
				t.Errorf("reason lines changed:\n%s", out)
			}
		})
	}
}

func TestDryRunCommands_ItemWithoutExistingPath_LineStaysPlain(t *testing.T) {
	ws := "/ws/dry-run"
	for _, c := range dryRunCommands(ws) {
		t.Run(c.name, func(t *testing.T) {
			plan := existingPathPlan(ws, c.mode, "")

			out, _, _, _ := runDryRun(t, c, dryRunSummary(ws, c.mode, plan))

			want := fmt.Sprintf("  %s .github/agents/alpha.agent.md\n", domain.ActionConflict)
			if !strings.Contains(out, want) {
				t.Errorf("report lacks the plain line %q:\n%s", want, out)
			}
			if strings.Contains(out, "existing file") {
				t.Errorf("report mentions an existing file for an item at its target path:\n%s", out)
			}
		})
	}
}
