package savedsuite_test

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"mosaic-agent-test/internal/domain"
)

func TestFailedSaveKeepsEarlierDataIntact(t *testing.T) {
	store, root := newTestStore(t)
	handle, id := newTestSuite(t, store, newTestHeader(newTestPlan("alpha", 3)))
	first, second := newTestRepetition("alpha", 1), newTestRepetition("alpha", 2)
	saveRepetitions(t, handle, first, second)
	// A file where the output folder belongs makes saving output impossible.
	blocker := filepath.Join(root, id, "output")
	if err := os.RemoveAll(blocker); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(blocker, []byte("in the way"), 0o600); err != nil {
		t.Fatal(err)
	}

	err := handle.SaveOutput(newTestOutput("alpha", 3, "run-a", domain.OutputTimeout))

	if err == nil {
		t.Fatal("SaveOutput succeeded, want an error")
	}
	want := []domain.RepetitionResult{first, second}
	if got := loadSuite(t, store, id).Repetitions; !reflect.DeepEqual(got, want) {
		t.Errorf("after the failed save: %+v, want %+v", got, want)
	}
	third := newTestRepetition("alpha", 3)
	saveRepetitions(t, handle, third)
	if got := loadSuite(t, store, id).Repetitions; !reflect.DeepEqual(got, append(want, third)) {
		t.Errorf("after saving again: %v", repetitionNames(got))
	}
}
