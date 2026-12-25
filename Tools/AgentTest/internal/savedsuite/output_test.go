package savedsuite_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"mosaic-agent-test/internal/domain"
)

func newTestOutput(testID string, number int, runID string, kind domain.RunOutputKind) domain.RunOutput {
	return domain.RunOutput{
		Key:      domain.RunKey{RunID: runID, TestName: testID, RunNumber: number},
		Kind:     kind,
		ExitCode: 3,
		Stdout:   "out of " + runID + "\r\nsecond line\n",
		Stderr:   "err of " + runID,
		Message:  "could not launch " + runID,
		EndedAt:  baseTime.Add(time.Duration(len(runID)) * time.Second),
	}
}

func TestOutputsAreKeptForEveryFailedLaunchAndTimeout(t *testing.T) {
	store, _ := newTestStore(t)
	handle, id := newTestSuite(t, store, newTestHeader(newTestPlan("alpha", 2)))
	long := strings.Repeat("0123456789", 200_000)
	want := []domain.RunOutput{
		newTestOutput("alpha", 1, "launch-1", domain.OutputFailedLaunch),
		newTestOutput("alpha", 1, "launch-2", domain.OutputFailedLaunch),
		newTestOutput("alpha", 2, "timeout-1", domain.OutputTimeout),
	}
	want[0].EndedAt = baseTime.Add(3 * time.Second)
	want[1].EndedAt = baseTime.Add(time.Second)
	want[2].EndedAt = baseTime.Add(2 * time.Second)
	want[0].Stdout, want[0].Stderr = "raw \xff\xfe bytes\r\n", "\x80 broken \xc3"
	want[1].Stdout = long
	want[2].Message = ""
	saved := want
	// Oldest first: neither the order of saving nor that of the folder names.
	want = []domain.RunOutput{saved[1], saved[2], saved[0]}
	for _, o := range saved {
		if err := handle.SaveOutput(o); err != nil {
			t.Fatalf("SaveOutput(%s): %v", o.Key.RunID, err)
		}
	}
	closeHandle(t, handle)

	got, err := store.Outputs(id)

	if err != nil {
		t.Fatalf("Outputs: %v", err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Outputs differ: got %d entries %v", len(got), runIDs(got))
	}
	if done := loadSuite(t, store, id).Repetitions; len(done) != 0 {
		t.Errorf("kept output counts as a repetition: %v", repetitionNames(done))
	}
}

func runIDs(outputs []domain.RunOutput) []string {
	ids := []string{}
	for _, o := range outputs {
		ids = append(ids, o.Key.RunID)
	}
	return ids
}

func TestOutputFilesCanBeInspectedByTestRepetitionAndRun(t *testing.T) {
	store, root := newTestStore(t)
	handle, id := newTestSuite(t, store, newTestHeader(newTestPlan("alpha", 2)))
	o := newTestOutput("alpha", 2, "run-x", domain.OutputFailedLaunch)
	o.Stdout = "raw \xff\xfe bytes\r\n"
	if err := handle.SaveOutput(o); err != nil {
		t.Fatalf("SaveOutput: %v", err)
	}

	dirs, err := filepath.Glob(filepath.Join(root, id, "output", "*", "rep-2", "run-x"))

	if err != nil || len(dirs) != 1 {
		t.Fatalf("output folders = %v, %v; want exactly one", dirs, err)
	}
	files := snapshotTree(t, dirs[0])
	if files["stdout.txt"] != o.Stdout || files["stderr.txt"] != o.Stderr {
		t.Errorf("stdout/stderr = %q / %q", files["stdout.txt"], files["stderr.txt"])
	}
	var meta map[string]any
	data, err := os.ReadFile(filepath.Join(dirs[0], "run.json"))
	if err != nil {
		t.Fatalf("run.json: %v", err)
	}
	if err := json.Unmarshal(data, &meta); err != nil {
		t.Fatalf("run.json is not JSON: %v", err)
	}
	// Field names are not part of the contract; the values are.
	for _, value := range []string{"alpha", "run-x", string(domain.OutputFailedLaunch), o.Message} {
		if !strings.Contains(string(data), value) {
			t.Errorf("run.json lacks %q: %s", value, data)
		}
	}
}

func TestOutputsOfTestsWithSimilarIDsStayApart(t *testing.T) {
	store, root := newTestStore(t)
	tests := []string{"a/b", "a\\b", "a:b", "a_b", "Login", "login", "..", "con"}
	header := newTestHeader()
	for _, id := range tests {
		header.Tests = append(header.Tests, newTestPlan(id, 1))
	}
	handle, id := newTestSuite(t, store, header)

	for _, test := range tests {
		if err := handle.SaveOutput(newTestOutput(test, 1, "same-run", domain.OutputTimeout)); err != nil {
			t.Fatalf("SaveOutput(%q): %v", test, err)
		}
	}

	outputDir := filepath.Join(root, id, "output")
	dirs, err := filepath.Glob(filepath.Join(outputDir, "*", "rep-1", "same-run", "stdout.txt"))
	if err != nil || len(dirs) != len(tests) {
		t.Errorf("found %d output folders, want %d: %v", len(dirs), len(tests), dirs)
	}
	got, err := store.Outputs(id)
	if err != nil {
		t.Fatalf("Outputs: %v", err)
	}
	names := []string{}
	for _, o := range got {
		names = append(names, o.Key.TestName)
	}
	sort.Strings(names)
	want := append([]string{}, tests...)
	sort.Strings(want)
	if !reflect.DeepEqual(names, want) {
		t.Errorf("tests in Outputs = %q, want %q", names, want)
	}
}

func TestOutputsSavedAtTheSameTimeAreAllKept(t *testing.T) {
	store, _ := newTestStore(t)
	handle, id := newTestSuite(t, store, newTestHeader(newTestPlan("alpha", 1)))

	var wg sync.WaitGroup
	start := make(chan struct{})
	for n := range 20 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			if err := handle.SaveOutput(newTestOutput("alpha", 1, "run-"+itoa(n), domain.OutputFailedLaunch)); err != nil {
				t.Errorf("SaveOutput: %v", err)
			}
		}()
	}
	close(start)
	wg.Wait()

	got, err := store.Outputs(id)
	if err != nil || len(got) != 20 {
		t.Errorf("Outputs = %d entries, %v; want 20", len(got), err)
	}
}
