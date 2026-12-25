package e2e

// A suite whose process is killed in the middle of a test, and then continued.

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"mosaic-agent-test/internal/cli"
	"mosaic-agent-test/internal/harness/fake"
	"mosaic-agent-test/internal/savedsuite"
)

func effecterTurn() fake.SubjectTurn {
	return fake.SubjectTurn{Invoke: scriptedAgent("effecter")}
}

// runAndKill starts `args` as a process of its own, waits until ready, kills it
// and then the subjects it left hanging.
func runAndKill(t *testing.T, w *lasting, launchDir string, args []string, ready func(hung []int) bool) {
	t.Helper()
	world, err := json.Marshal(w)
	if err != nil {
		t.Fatalf("encoding the world: %v", err)
	}
	argv, err := json.Marshal(args)
	if err != nil {
		t.Fatalf("encoding the arguments: %v", err)
	}
	output, err := os.Create(filepath.Join(t.TempDir(), "cli-output.txt"))
	if err != nil {
		t.Fatalf("creating the output file: %v", err)
	}
	defer output.Close()

	process := exec.Command(os.Args[0])
	process.Env = append(os.Environ(), cliHelperEnv+"=1", cliWorldEnv+"="+string(world), cliArgsEnv+"="+string(argv))
	process.Stdout, process.Stderr = output, output
	if err := process.Start(); err != nil {
		t.Fatalf("starting the command line: %v", err)
	}
	exited := make(chan struct{})
	go func() {
		_ = process.Wait()
		close(exited)
	}()

	stop := func() {
		_ = process.Process.Kill()
		<-exited
		for _, pid := range hungSubjects(launchDir) {
			if p, err := os.FindProcess(pid); err == nil {
				_ = p.Kill()
				_, _ = p.Wait()
			}
		}
	}
	defer stop()

	deadline := time.After(scenarioTimeout)
	for !ready(hungSubjects(launchDir)) {
		select {
		case <-exited:
			said, _ := os.ReadFile(output.Name())
			t.Fatalf("the command line ended by itself:\n%s", said)
		case <-deadline:
			said, _ := os.ReadFile(output.Name())
			t.Fatalf("the suite did not reach the point to be killed; launches %+v\n%s",
				readLaunches(t, launchDir), said)
		case <-time.After(20 * time.Millisecond):
		}
	}
}

func hungSubjects(launchDir string) []int {
	markers, _ := filepath.Glob(filepath.Join(launchDir, hangPrefix+"*"))
	var pids []int
	for _, marker := range markers {
		if pid, err := strconv.Atoi(filepath.Base(marker)[len(hangPrefix):]); err == nil {
			pids = append(pids, pid)
		}
	}
	return pids
}

// savedDone counts the saved repetitions, zero while there is nothing to read.
func savedDone(w *lasting) int {
	list, err := savedsuite.NewStore(w.Store).List()
	if err != nil || len(list) != 1 {
		return 0
	}
	return list[0].Done
}

func TestKilledSuite_ContinuesWithOnlyWhatIsMissing(t *testing.T) {
	// Six repetitions, three at a time: two finish, the next three hang.
	w := newTestLastingWorld(t, "continuable", continuableSuite, effecterTurn())
	before := w.plan(t, launchPlan{HangFrom: 3})
	runAndKill(t, w, before, w.runArgs("--tests", "first", "--repetitions", "6", "--max-concurrent-runs", "3"),
		func(hung []int) bool { return len(hung) == 3 && savedDone(w) == 2 })
	kept := w.savedRuns(t)
	if len(kept) != 2 {
		t.Fatalf("saved repetitions after the kill = %v, want two", kept)
	}
	id := w.saved(t).Header.ID

	after := w.plan(t, launchPlan{Hold: 400 * time.Millisecond})
	out := w.exec(t, "continue", id, "--format", "json", "--no-report")

	doc := requireAllPassed(t, out, map[string]int{"first": 6})
	if doc.SavedSuiteID != id {
		t.Errorf("report is of saved suite %q, want %q", doc.SavedSuiteID, id)
	}
	reported := map[string]bool{}
	for _, runID := range doc.runIDs(t)["first"] {
		reported[runID] = true
	}
	for repetition, runID := range kept {
		if !reported[runID] {
			t.Errorf("finished repetition %s (run %s) is not in the report", repetition, runID)
		}
	}
	launches := readLaunches(t, after)
	if len(launches) != 4 {
		t.Fatalf("launches after continuing = %+v, want the four missing repetitions", launches)
	}
	for _, repetition := range repetitionsOf(launches) {
		if _, done := kept[repetition]; done {
			t.Errorf("finished repetition %s ran again", repetition)
		}
	}
	// One warm-up run alone, then the rest side by side.
	requireAlone(t, launches, 0)
	requireSomeOverlap(t, launches, 1)

	saved := w.saved(t)
	planned := map[int]bool{}
	for _, r := range saved.Repetitions {
		planned[r.Number] = true
	}
	if len(saved.Repetitions) != 6 || len(planned) != 6 {
		t.Errorf("saved repetitions = %v, want each of the six once", w.savedRuns(t))
	}
	if again := w.exec(t, "continue", id); again.ExitCode != cli.ExitSuccess {
		t.Errorf("continuing a finished suite: exit %d\n%s", again.ExitCode, again.Stderr)
	}
	if launches := readLaunches(t, after); len(launches) != 4 {
		t.Errorf("continuing a finished suite launched again: %+v", launches)
	}
}
