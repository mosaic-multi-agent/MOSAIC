package e2e

// What changed between two sessions: the orchestrator ends the saved suite's
// life, one changed test only starts that test over.

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"mosaic-agent-test/internal/cli"
)

// unfinishedSuite runs the continuable suite until three of its four
// repetitions are done and launches stop working.
func unfinishedSuite(t *testing.T) (*lasting, string) {
	t.Helper()
	w := newTestLastingWorld(t, "continuable", continuableSuite, effecterTurn())
	w.plan(t, launchPlan{FailAllFrom: 4})
	out := w.exec(t, w.runArgs(append(blockFlags("1", "1"), "--max-concurrent-runs", "1")...)...)
	if out.ExitCode != cli.ExitUnfinished || len(w.savedRuns(t)) != 3 {
		t.Fatalf("exit %d, saved %v, want an unfinished suite with three done\n%s",
			out.ExitCode, w.savedRuns(t), out.Stderr)
	}
	return w, w.saved(t).Header.ID
}

func TestChangedOrchestrator_ContinuingIsRefused(t *testing.T) {
	w, id := unfinishedSuite(t)
	kept := w.savedRuns(t)
	writeText(t, filepath.Join(w.Catalog, "standin-subject.md"), "A different orchestrator.\n")
	launches := w.plan(t, launchPlan{})

	out := w.exec(t, "continue", id, "--yes", "--format", "json", "--no-report")

	if out.ExitCode != cli.ExitFailure || !strings.Contains(string(out.Stderr), "subject agent \"standin-subject\" changed") {
		t.Errorf("exit %d, want a refusal naming the changed subject agent\n%s", out.ExitCode, out.Stderr)
	}
	if got := readLaunches(t, launches); len(got) != 0 {
		t.Errorf("a refused suite launched %+v", got)
	}
	if now := w.savedRuns(t); len(now) != len(kept) {
		t.Errorf("saved repetitions = %v, want %v unchanged", now, kept)
	}
}

func TestChangedTest_DropsNothingWithoutAgreement(t *testing.T) {
	w, id := unfinishedSuite(t)
	w.edit(t, "first.test.yaml", "Writes one file.", "Writes exactly one file.")
	launches := w.plan(t, launchPlan{})

	out := w.exec(t, "continue", id)

	if out.ExitCode != cli.ExitFailure || !strings.Contains(string(out.Stderr), "--yes") {
		t.Errorf("exit %d, want a cancelled continue naming --yes\n%s", out.ExitCode, out.Stderr)
	}
	if got := readLaunches(t, launches); len(got) != 0 || len(w.savedRuns(t)) != 3 {
		t.Errorf("launches %+v, saved %v, want nothing run and nothing dropped", got, w.savedRuns(t))
	}
}

func TestChangedTest_StartsOnlyThatTestOver(t *testing.T) {
	cases := []struct {
		name       string
		finished   bool
		changed    string
		kept       string
		relaunched []string
	}{
		{
			name: "unfinished suite", changed: "first", kept: "second",
			relaunched: []string{"first/1", "first/2", "second/2"},
		},
		{
			name: "finished suite", finished: true, changed: "second", kept: "first",
			relaunched: []string{"second/1", "second/2"},
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			w, id := unfinishedSuite(t)
			if c.finished {
				w.plan(t, launchPlan{})
				if out := w.exec(t, "continue", id, "--no-report"); out.ExitCode != cli.ExitSuccess {
					t.Fatalf("finishing the suite: exit %d\n%s", out.ExitCode, out.Stderr)
				}
			}
			before := w.savedRuns(t)
			w.edit(t, c.changed+".test.yaml", "Writes one file.", "Writes exactly one file.")
			launches := w.plan(t, launchPlan{})

			out := w.exec(t, "continue", id, "--yes", "--format", "json", "--no-report")

			doc := requireAllPassed(t, out, map[string]int{"first": 2, "second": 2})
			if got := repetitionsOf(readLaunches(t, launches)); !slices.Equal(got, c.relaunched) {
				t.Errorf("repetitions run = %v, want %v", got, c.relaunched)
			}
			reported := doc.runIDs(t)
			for repetition, runID := range before {
				test, _, _ := strings.Cut(repetition, "/")
				if present := slices.Contains(reported[test], runID); present != (test == c.kept) {
					t.Errorf("earlier run of %s in the report = %v, want %v", repetition, present, test == c.kept)
				}
			}
		})
	}
}
