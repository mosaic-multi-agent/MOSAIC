package savedsuite_test

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"mosaic-agent-test/internal/domain"
)

// cutLastWrite simulates a write that did not finish: every file that is new
// since before, or that grew by appending, keeps only part of what was added.
func cutLastWrite(t *testing.T, root string, before map[string]string, keep func(added int) int) {
	t.Helper()
	cut := 0
	for name, content := range snapshotTree(t, root) {
		old, existed := before[name]
		if existed && (content == old || !strings.HasPrefix(content, old)) {
			continue // unchanged, or replaced as a whole and so never half written
		}
		added := len(content) - len(old)
		if added == 0 {
			continue
		}
		path := filepath.Join(root, filepath.FromSlash(name))
		if err := os.Truncate(path, int64(len(old)+keep(added))); err != nil {
			t.Fatalf("truncate %s: %v", name, err)
		}
		cut++
	}
	if cut == 0 {
		t.Fatal("saving a repetition neither added a file nor appended to one")
	}
}

func TestIncompleteLastWriteLosesOnlyThatRepetition(t *testing.T) {
	cases := map[string]struct {
		keep    func(added int) int
		mayKeep bool // the cut can leave the repetition complete
	}{
		"only the first byte written": {keep: func(int) int { return 1 }},
		"half written":                {keep: func(added int) int { return added / 2 }},
		"last byte missing":           {keep: func(added int) int { return added - 1 }, mayKeep: true},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			store, root := newTestStore(t)
			handle, id := newTestSuite(t, store, newTestHeader(newTestPlan("alpha", 3)))
			first, second := newTestRepetition("alpha", 1), newTestRepetition("alpha", 2)
			saveRepetitions(t, handle, first)
			before := snapshotTree(t, root)
			saveRepetitions(t, handle, second)
			closeHandle(t, handle)
			cutLastWrite(t, root, before, tc.keep)

			loaded := loadSuite(t, store, id)

			want := []domain.RepetitionResult{first}
			missing := []domain.RepetitionResult{second, newTestRepetition("alpha", 3)}
			if tc.mayKeep && len(loaded.Repetitions) == 2 {
				want, missing = append(want, second), missing[1:]
			}
			if !reflect.DeepEqual(loaded.Repetitions, want) {
				t.Fatalf("loaded %+v, want %+v", loaded.Repetitions, want)
			}

			reopened, err := store.Open(id)
			if err != nil {
				t.Fatalf("Open after interrupted write: %v", err)
			}
			t.Cleanup(func() { _ = reopened.Close() })
			saveRepetitions(t, reopened, missing...)
			closeHandle(t, reopened)

			got := repetitionNames(loadSuite(t, store, id).Repetitions)
			if all := []string{"alpha#1", "alpha#2", "alpha#3"}; !reflect.DeepEqual(got, all) {
				t.Errorf("after extending: %v, want %v", got, all)
			}
		})
	}
}
