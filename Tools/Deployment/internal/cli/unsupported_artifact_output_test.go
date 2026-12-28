package cli_test

// unsupported_artifact_output_test.go specifies that the text summary and the dry-run report
// of the write commands show one line per skipped unsupported artifact.

import (
	"strings"
	"testing"

	"mosaic-deploy/internal/domain"
)

const (
	skippedAgentLine = "agent alpha skipped: the harness does not support it (no agents here)"
	skippedSkillLine = "skill notes skipped: the harness does not support it"
)

func unsupportedEntries() []domain.UnsupportedArtifact {
	return []domain.UnsupportedArtifact{
		{Ref: domain.ArtifactRef{Kind: domain.ArtifactAgent, Key: "alpha"}, Reason: "no agents here"},
		{Ref: domain.ArtifactRef{Kind: domain.ArtifactSkill, Key: "notes"}},
	}
}

// commandSummary is the summary of a real or dry run of c with the given skipped entries.
func commandSummary(c dryRunCommand, dryRun bool, entries []domain.UnsupportedArtifact) domain.RunSummary {
	const ws = "/ws/unsupported"
	var reviewed *domain.Plan
	if dryRun {
		reviewed = dryRunPlan(ws, c.mode, false)
		reviewed.UnsupportedArtifacts = entries
	}
	s := dryRunSummary(ws, c.mode, reviewed)
	s.UnsupportedArtifacts = entries
	return s
}

// runCommand runs c as a real run (confirmed) or a dry run and returns its output.
func runCommand(t *testing.T, c dryRunCommand, dryRun bool, summary domain.RunSummary, extra ...string) string {
	t.Helper()
	if !dryRun {
		confirm := "--auto-confirm"
		if c.name == "agents" || c.name == "hooks" {
			confirm = "--yes"
		}
		c.args = append(c.args[:len(c.args)-1:len(c.args)-1], confirm)
	}
	out, errOut, code, _ := runDryRun(t, c, summary, extra...)
	if code != 0 || errOut != "" {
		t.Fatalf("exit code = %d, stderr = %q", code, errOut)
	}
	return out
}

func TestCommandsWithUnsupportedArtifacts_PrintOneLineEach(t *testing.T) {
	for _, c := range dryRunCommands("/ws/unsupported") {
		for name, dryRun := range map[string]bool{"real run": false, "dry run": true} {
			t.Run(c.name+" "+name, func(t *testing.T) {
				out := runCommand(t, c, dryRun, commandSummary(c, dryRun, unsupportedEntries()))

				for _, line := range []string{skippedAgentLine, skippedSkillLine} {
					if n := strings.Count(out, line); n != 1 {
						t.Errorf("line %q appears %d times, want once:\n%s", line, n, out)
					}
				}
			})
		}
	}
}

func TestCommandsWithoutUnsupportedArtifacts_PrintNothingAboutThem(t *testing.T) {
	for _, c := range dryRunCommands("/ws/unsupported") {
		for name, dryRun := range map[string]bool{"real run": false, "dry run": true} {
			t.Run(c.name+" "+name, func(t *testing.T) {
				out := runCommand(t, c, dryRun, commandSummary(c, dryRun, nil))

				if strings.Contains(out, "does not support") {
					t.Errorf("output mentions unsupported artifacts:\n%s", out)
				}
			})
		}
	}
}

func TestCommandsJSON_CarryUnsupportedArtifactsOnlyWhenThereAreSome(t *testing.T) {
	c := dryRunCommands("/ws/unsupported")[0]

	with := runCommand(t, c, false, commandSummary(c, false, unsupportedEntries()), "--output", "json")
	without := runCommand(t, c, false, commandSummary(c, false, nil), "--output", "json")

	if !strings.Contains(with, `"UnsupportedArtifacts"`) || !strings.Contains(with, "no agents here") {
		t.Errorf("JSON lacks the entries: %s", with)
	}
	if strings.Contains(without, "UnsupportedArtifacts") {
		t.Errorf("JSON of a run without entries changed: %s", without)
	}
}
