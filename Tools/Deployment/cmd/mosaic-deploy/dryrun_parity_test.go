package main

// dryrun_parity_test.go specifies that a dry run previews the real run's console warnings: for
// the same workspace and options, deploy, update and workflows print the same set of "warning: "
// lines with --dry-run as without it, including the kept-workflow, undelivered-orchestrator and
// role-forbidden-region warnings. A conflict file follows the conflict decision: overwritten, it
// gets its content warnings in both runs; skipped, in neither. The dry run writes nothing.

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

// paritySubcommand is one write subcommand with the arguments that select the fixture workflow.
type paritySubcommand struct {
	name     string
	args     []string
	warnKept bool // whether the run keeps the dropped workflow and warns about it
	// writesAgents is whether the run rewrites the subagent, so the conflict decision applies to
	// it; a workflow update leaves deployed subagents as they are.
	writesAgents bool
}

func paritySubcommands() []paritySubcommand {
	return []paritySubcommand{
		{"deploy", []string{"deploy", "--workflows", parityWorkflow}, false, true},
		{"update", []string{"update"}, true, true},
		{"workflows", []string{"workflows", "--workflows", parityWorkflow + "," + parityGoneWorkflow}, true, false},
	}
}

// parityRun runs the subcommand with the conflict decision on a fresh copy of the fixture and
// returns the run and its workspace.
func parityRun(t *testing.T, mosaicRoot string, c paritySubcommand, conflict string, dry bool) (binaryRun, string) {
	t.Helper()
	ws := newParityWorkspace(t, mosaicRoot)
	args := append(append([]string{}, c.args...), "--auto-confirm", "--conflict", conflict)
	if dry {
		args = append(args, "--dry-run")
	}
	return runInWorkspace(t, mosaicRoot, ws, args...), ws
}

// snapshotFiles returns every file below root with its content.
func snapshotFiles(t *testing.T, root string) map[string]string {
	t.Helper()
	files := map[string]string{}
	err := filepath.WalkDir(root, func(p string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		b, err := os.ReadFile(p)
		files[p] = string(b)
		return err
	})
	if err != nil {
		t.Fatalf("snapshot %s: %v", root, err)
	}
	return files
}

// assertRealRunWarnings guards the fixture: the real run prints the warnings the parity is about.
func assertRealRunWarnings(t *testing.T, c paritySubcommand, conflict string, set []string) {
	t.Helper()
	if n := countWarningsContaining(set, migOrchestrator, "HarnessInjectionsOrchestrator.md"); n == 0 {
		t.Errorf("fixture: real run printed no undelivered-orchestrator warning: %q", set)
	}
	forbidden := countWarningsContaining(set, parityForbidden, "role-forbidden-region")
	if c.writesAgents && conflict == "overwrite" && forbidden == 0 {
		t.Errorf("fixture: overwritten conflict file got no role-forbidden-region warning in the real run: %q", set)
	}
	if (conflict == "skip" || !c.writesAgents) && forbidden != 0 {
		t.Errorf("subagent left unwritten got a role-forbidden-region warning in the real run: %q", set)
	}
	if kept := countWarningsContaining(set, parityGoneWorkflow, "kept as deployed"); c.warnKept && kept != 1 {
		t.Errorf("fixture: real run printed %d kept-workflow warnings, want 1: %q", kept, set)
	}
}

func TestBinary_DryRun_PrintsSameWarningSetAsRealRun(t *testing.T) {
	for _, c := range paritySubcommands() {
		for _, conflict := range []string{"overwrite", "skip"} {
			t.Run(c.name+"/"+conflict, func(t *testing.T) {
				mosaicRoot := newStackMosaicRoot(t)
				realRun, realWS := parityRun(t, mosaicRoot, c, conflict, false)
				dryRun, dryWS := parityRun(t, mosaicRoot, c, conflict, true)

				realSet := parityWarningSet(realRun, realWS)
				drySet := parityWarningSet(dryRun, dryWS)

				assertRealRunWarnings(t, c, conflict, realSet)
				if !reflect.DeepEqual(drySet, realSet) {
					t.Errorf("dry-run warnings differ from the real run's.\ndry run:  %q\nreal run: %q\ndry stdout:\n%s\nreal stdout:\n%s",
						drySet, realSet, dryRun.Stdout, realRun.Stdout)
				}
			})
		}
	}
}

func TestBinary_DryRun_WithConflictOverwrite_WritesNothing(t *testing.T) {
	for _, c := range paritySubcommands() {
		t.Run(c.name, func(t *testing.T) {
			mosaicRoot := newStackMosaicRoot(t)
			ws := newParityWorkspace(t, mosaicRoot)
			before := snapshotFiles(t, ws)
			args := append(append([]string{}, c.args...), "--auto-confirm", "--conflict", "overwrite", "--dry-run")

			run := runInWorkspace(t, mosaicRoot, ws, args...)

			if run.ExitCode == 3 {
				t.Fatalf("usage error\nstdout: %s\nstderr: %s", run.Stdout, run.Stderr)
			}
			if after := snapshotFiles(t, ws); !reflect.DeepEqual(after, before) {
				t.Errorf("dry run changed the workspace: %d files before, %d after", len(before), len(after))
			}
		})
	}
}
