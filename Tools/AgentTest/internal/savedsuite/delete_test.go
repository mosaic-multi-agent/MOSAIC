package savedsuite_test

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"mosaic-agent-test/internal/domain"
	"mosaic-agent-test/internal/savedsuite"
	"mosaic-agent-test/internal/suitecheck"
)

// restartAlpha saves alpha#1, alpha#2 and beta#1 with one kept output of alpha,
// then restarts alpha with a new plan and subject.
func restartAlpha(t *testing.T, store *savedsuite.Store) (*savedsuite.Handle, string, savedsuite.TestPlan, suitecheck.Subject) {
	t.Helper()
	handle, id := newTestSuite(t, store, newTestHeader(newTestPlan("alpha", 2), newTestPlan("beta", 1)))
	saveRepetitions(t, handle,
		newTestRepetition("alpha", 1), newTestRepetition("alpha", 2), newTestRepetition("beta", 1))
	if err := handle.SaveOutput(newTestOutput("alpha", 1, "run-timeout", domain.OutputTimeout)); err != nil {
		t.Fatalf("SaveOutput: %v", err)
	}
	plan := newTestPlan("alpha", 2)
	plan.Version, plan.Fingerprint = 3, "fp-changed"
	subject := suitecheck.Subject{Agents: map[string]string{"other": "other-fp"}, Model: "model-a", HarnessID: "harness-a"}
	if err := handle.RestartTests([]savedsuite.TestPlan{plan}, subject); err != nil {
		t.Fatalf("RestartTests: %v", err)
	}
	return handle, id, plan, subject
}

func TestRestartingATestDropsOnlyItsResults(t *testing.T) {
	store, _ := newTestStore(t)
	handle, id, plan, subject := restartAlpha(t, store)

	for name, got := range map[string]savedsuite.Suite{"handle": handle.Suite(), "load": loadSuite(t, store, id)} {
		if names := repetitionNames(got.Repetitions); !reflect.DeepEqual(names, []string{"beta#1"}) {
			t.Errorf("%s: repetitions = %v, want beta#1", name, names)
		}
		want := []savedsuite.TestPlan{plan, newTestPlan("beta", 1)}
		if !reflect.DeepEqual(got.Header.Tests, want) {
			t.Errorf("%s: plans = %+v, want %+v", name, got.Header.Tests, want)
		}
		if !reflect.DeepEqual(got.Header.Subject, subject) {
			t.Errorf("%s: subject = %+v, want %+v", name, got.Header.Subject, subject)
		}
		if got.Header.ID != id || !got.Header.StartedAt.Equal(baseTime) {
			t.Errorf("%s: ID or start time changed: %+v", name, got.Header)
		}
	}
}

func TestRestartedTestCountsAsNotDoneAndCanBeSavedAgain(t *testing.T) {
	store, _ := newTestStore(t)
	handle, id, _, _ := restartAlpha(t, store)

	list := listSuites(t, store)
	if len(list) != 1 || list[0].Done != 1 || list[0].Planned != 3 {
		t.Errorf("List = %+v, want 1 of 3 done", list)
	}
	saveRepetitions(t, handle, newTestRepetition("alpha", 1))
	closeHandle(t, handle)

	got := repetitionNames(loadSuite(t, store, id).Repetitions)
	if want := []string{"alpha#1", "beta#1"}; !reflect.DeepEqual(got, want) {
		t.Errorf("repetitions = %v, want %v", got, want)
	}
}

func TestRestartingATestWithAnotherRepetitionCountPlansTheNewCount(t *testing.T) {
	store, _ := newTestStore(t)
	handle, id := newTestSuite(t, store, newTestHeader(newTestPlan("alpha", 2), newTestPlan("beta", 1)))
	saveRepetitions(t, handle, newTestRepetition("alpha", 1))
	plan := newTestPlan("alpha", 3)
	plan.Version, plan.Fingerprint = 3, "fp-changed"

	if err := handle.RestartTests([]savedsuite.TestPlan{plan}, newTestHeader().Subject); err != nil {
		t.Fatalf("RestartTests: %v", err)
	}

	list := listSuites(t, store)
	if len(list) != 1 || list[0].Done != 0 || list[0].Planned != 4 {
		t.Errorf("List = %+v, want 0 of 4 done", list)
	}
	saveRepetitions(t, handle,
		newTestRepetition("alpha", 1), newTestRepetition("alpha", 2), newTestRepetition("alpha", 3))
	if err := handle.SaveRepetition(newTestRepetition("alpha", 4)); err == nil {
		t.Error("SaveRepetition above the new count succeeded, want an error")
	}
	got := repetitionNames(loadSuite(t, store, id).Repetitions)
	if want := []string{"alpha#1", "alpha#2", "alpha#3"}; !reflect.DeepEqual(got, want) {
		t.Errorf("repetitions = %v, want %v", got, want)
	}
}

func TestRestartingATestKeepsItsOutput(t *testing.T) {
	store, _ := newTestStore(t)
	_, id, _, _ := restartAlpha(t, store)

	got, err := store.Outputs(id)

	want := []domain.RunOutput{newTestOutput("alpha", 1, "run-timeout", domain.OutputTimeout)}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("Outputs = %+v, %v; want %+v", got, err, want)
	}
}

func TestDeleteRemovesAllFilesOfOneSuiteAndNothingElse(t *testing.T) {
	store, root := newTestStore(t)
	handle, id := newTestSuite(t, store, newTestHeader(newTestPlan("alpha", 1)))
	saveRepetitions(t, handle, newTestRepetition("alpha", 1))
	if err := handle.SaveOutput(newTestOutput("alpha", 1, "run-a", domain.OutputTimeout)); err != nil {
		t.Fatalf("SaveOutput: %v", err)
	}
	closeHandle(t, handle)
	kept := newTestClosedSuite(t, store, "kept", 0, 2)
	if err := os.WriteFile(filepath.Join(root, "unrelated.txt"), []byte("mine"), 0o600); err != nil {
		t.Fatal(err)
	}
	before := snapshotTree(t, root)

	if err := store.Delete(id); err != nil {
		t.Fatalf("Delete: %v", err)
	}

	if _, err := os.Stat(filepath.Join(root, id)); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("folder of the deleted suite still exists: %v", err)
	}
	for name := range before {
		if strings.HasPrefix(name, id+"/") {
			delete(before, name)
		}
	}
	after := snapshotTree(t, root)
	for name, content := range before {
		if got, ok := after[name]; !ok || got != content {
			t.Errorf("%s was removed or changed", name)
		}
	}
	if list := listSuites(t, store); len(list) != 1 || list[0].ID != kept {
		t.Errorf("List = %+v, want only %s", list, kept)
	}
	if _, err := store.Load(id); !errors.Is(err, savedsuite.ErrNotFound) {
		t.Errorf("Load after Delete = %v, want ErrNotFound", err)
	}
}

func TestUnknownIDIsReportedAsNotFound(t *testing.T) {
	store, _ := newTestStore(t)
	newTestClosedSuite(t, store, "existing", 0, 0)

	_, loadErr := store.Load("no-such-suite")
	_, openErr := store.Open("no-such-suite")
	_, outputsErr := store.Outputs("no-such-suite")
	deleteErr := store.Delete("no-such-suite")

	for name, err := range map[string]error{"Load": loadErr, "Open": openErr, "Outputs": outputsErr, "Delete": deleteErr} {
		if !errors.Is(err, savedsuite.ErrNotFound) {
			t.Errorf("%s error = %v, want ErrNotFound", name, err)
		}
	}
}

func TestDeleteRejectsAnythingThatIsNotASavedSuiteID(t *testing.T) {
	store, root := newTestStore(t)
	handle, existing := newTestSuite(t, store, newTestHeader(newTestPlan("alpha", 1)))
	if err := handle.SaveOutput(newTestOutput("alpha", 1, "run-a", domain.OutputTimeout)); err != nil {
		t.Fatalf("SaveOutput: %v", err)
	}
	closeHandle(t, handle)
	foreign := filepath.Join(root, "not-a-suite")
	if err := os.MkdirAll(foreign, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(foreign, "notes.txt"), []byte("mine"), 0o600); err != nil {
		t.Fatal(err)
	}
	outside := filepath.Join(filepath.Dir(root), "outside")
	if err := os.MkdirAll(outside, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(outside, "victim.txt"), []byte("mine"), 0o600); err != nil {
		t.Fatal(err)
	}
	before := snapshotTree(t, filepath.Dir(root))

	ids := []string{
		"", ".", "..", "../outside", `..\outside`, outside,
		"not-a-suite", existing + "/output", existing + `\output`,
	}
	for _, id := range ids {
		if err := store.Delete(id); err == nil {
			t.Errorf("Delete(%q) succeeded, want an error", id)
		}
	}

	if after := snapshotTree(t, filepath.Dir(root)); !reflect.DeepEqual(after, before) {
		t.Errorf("files changed: %v, want %v", after, before)
	}
}
