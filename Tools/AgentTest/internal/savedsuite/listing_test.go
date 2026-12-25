package savedsuite_test

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"mosaic-agent-test/internal/savedsuite"
)

func listSuites(t *testing.T, store *savedsuite.Store) []savedsuite.Summary {
	t.Helper()
	list, err := store.List()
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	return list
}

// newTestClosedSuite creates a suite of two planned tests (2 + 1 repetitions),
// started the given time after baseTime, with done of them finished.
func newTestClosedSuite(t *testing.T, store *savedsuite.Store, suiteID string, after time.Duration, done int) string {
	t.Helper()
	header := newTestHeader(newTestPlan("alpha", 2), newTestPlan("beta", 1))
	header.SuiteID = suiteID
	header.StartedAt = baseTime.Add(after)
	handle, id := newTestSuite(t, store, header)
	all := []struct {
		test string
		n    int
	}{{"alpha", 1}, {"alpha", 2}, {"beta", 1}}
	for _, r := range all[:done] {
		saveRepetitions(t, handle, newTestRepetition(r.test, r.n))
	}
	closeHandle(t, handle)
	return id
}

func wantSummary(id, suiteID string, after time.Duration, done int) savedsuite.Summary {
	return savedsuite.Summary{
		ID: id, SuiteID: suiteID, HarnessID: "harness-a", Model: "model-a",
		SuitePath: "/suites/example.yaml", StartedAt: baseTime.Add(after), Done: done, Planned: 3,
	}
}

func TestListShowsProgressNewestFirst(t *testing.T) {
	store, _ := newTestStore(t)
	partly := newTestClosedSuite(t, store, "partly", 2*time.Hour, 2)
	notStarted := newTestClosedSuite(t, store, "not-started", time.Hour, 0)
	finished := newTestClosedSuite(t, store, "finished", 3*time.Hour, 3)

	got := listSuites(t, store)

	want := []savedsuite.Summary{
		wantSummary(finished, "finished", 3*time.Hour, 3),
		wantSummary(partly, "partly", 2*time.Hour, 2),
		wantSummary(notStarted, "not-started", time.Hour, 0),
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("List\n got: %+v\nwant: %+v", got, want)
	}
}

func TestListMarksSuitesInUse(t *testing.T) {
	store, _ := newTestStore(t)
	newTestSuite(t, store, newTestHeader(newTestPlan("alpha", 1)))

	got := listSuites(t, store)

	if len(got) != 1 || !got[0].InUse {
		t.Errorf("List = %+v, want one suite in use", got)
	}
}

func TestStoreWithoutSavedSuitesListsNothingAndCreatesNothing(t *testing.T) {
	store, root := newTestStore(t)

	got := listSuites(t, store)

	if len(got) != 0 {
		t.Errorf("List = %+v, want empty", got)
	}
	if _, err := os.Stat(root); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("root exists before the first Create: %v", err)
	}
}

func damageSuite(t *testing.T, root, id string) {
	t.Helper()
	dir := filepath.Join(root, id)
	files := snapshotTree(t, dir)
	if len(files) == 0 {
		t.Fatalf("no files below %s", dir)
	}
	for name := range files {
		path := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.WriteFile(path, []byte("\x00\x01 not saved data {{{\n"), 0o600); err != nil {
			t.Fatalf("damage %s: %v", name, err)
		}
	}
}

func TestDamagedSuiteDoesNotHideTheOthers(t *testing.T) {
	store, root := newTestStore(t)
	older := newTestClosedSuite(t, store, "older", time.Hour, 1)
	damaged := newTestClosedSuite(t, store, "damaged", 2*time.Hour, 1)
	newer := newTestClosedSuite(t, store, "newer", 3*time.Hour, 3)
	damageSuite(t, root, damaged)

	got := listSuites(t, store)

	byID := map[string]savedsuite.Summary{}
	for _, s := range got {
		byID[s.ID] = s
	}
	if len(got) != 3 {
		t.Fatalf("List has %d entries, want 3: %+v", len(got), got)
	}
	if byID[damaged].Problem == "" {
		t.Errorf("damaged suite has no problem: %+v", byID[damaged])
	}
	if want := wantSummary(older, "older", time.Hour, 1); !reflect.DeepEqual(byID[older], want) {
		t.Errorf("older = %+v, want %+v", byID[older], want)
	}
	if want := wantSummary(newer, "newer", 3*time.Hour, 3); !reflect.DeepEqual(byID[newer], want) {
		t.Errorf("newer = %+v, want %+v", byID[newer], want)
	}
}

func TestDamagedSuiteCannotBeReadButCanBeDeleted(t *testing.T) {
	store, root := newTestStore(t)
	id := newTestClosedSuite(t, store, "damaged", time.Hour, 1)
	damageSuite(t, root, id)

	if _, err := store.Load(id); !errors.Is(err, savedsuite.ErrDamaged) {
		t.Errorf("Load error = %v, want ErrDamaged", err)
	}
	if h, err := store.Open(id); !errors.Is(err, savedsuite.ErrDamaged) {
		t.Errorf("Open error = %v, want ErrDamaged", err)
		if err == nil {
			_ = h.Close()
		}
	}
	if err := store.Delete(id); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if got := listSuites(t, store); len(got) != 0 {
		t.Errorf("List after Delete = %+v", got)
	}
}
