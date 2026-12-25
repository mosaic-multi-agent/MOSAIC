package savedsuite_test

import (
	"reflect"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestRepetitionsSavedAtTheSameTimeAreAllKeptOnce(t *testing.T) {
	const count = 50
	store, _ := newTestStore(t)
	handle, id := newTestSuite(t, store, newTestHeader(newTestPlan("alpha", count), newTestPlan("beta", count)))

	var wg sync.WaitGroup
	start := make(chan struct{})
	errs := make(chan error, 2*count)
	want := []string{}
	for _, test := range []string{"alpha", "beta"} {
		for n := 1; n <= count; n++ {
			want = append(want, test+"#"+itoa(n))
			wg.Add(1)
			go func() {
				defer wg.Done()
				<-start
				errs <- handle.SaveRepetition(newTestRepetition(test, n))
			}()
		}
	}
	close(start)
	wg.Wait()
	close(errs)

	for err := range errs {
		if err != nil {
			t.Fatalf("SaveRepetition: %v", err)
		}
	}
	if got := repetitionNames(loadSuite(t, store, id).Repetitions); !reflect.DeepEqual(got, want) {
		t.Errorf("loaded %v, want %v", got, want)
	}
}

func TestSameRepetitionSavedAtTheSameTimeIsAcceptedOnce(t *testing.T) {
	store, _ := newTestStore(t)
	handle, id := newTestSuite(t, store, newTestHeader(newTestPlan("alpha", 1)))

	var wg sync.WaitGroup
	var accepted atomic.Int32
	start := make(chan struct{})
	for range 10 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			if handle.SaveRepetition(newTestRepetition("alpha", 1)) == nil {
				accepted.Add(1)
			}
		}()
	}
	close(start)
	wg.Wait()

	if accepted.Load() != 1 {
		t.Errorf("%d saves succeeded, want 1", accepted.Load())
	}
	if got := repetitionNames(loadSuite(t, store, id).Repetitions); !reflect.DeepEqual(got, []string{"alpha#1"}) {
		t.Errorf("loaded %v, want alpha#1 once", got)
	}
}

func TestSavingDoesNotGetNoticeablySlowerWithAThousandRepetitions(t *testing.T) {
	if testing.Short() {
		t.Skip("speed measurement")
	}
	const total, batch = 1000, 100
	// A realistic amount of output, so that cost growing with the saved data shows.
	payload := strings.Repeat("0123456789abcdef", 2048)
	store, _ := newTestStore(t)
	handle, _ := newTestSuite(t, store, newTestHeader(newTestPlan("alpha", total)))

	saveBatch := func(from int) time.Duration {
		begin := time.Now()
		for n := from; n < from+batch; n++ {
			r := newTestRepetition("alpha", n)
			r.Attempts[0].SubjectResult.RawOutput = payload
			saveRepetitions(t, handle, r)
		}
		return time.Since(begin)
	}
	first := saveBatch(1)
	for from := 1 + batch; from < total-batch+1; from += batch {
		saveBatch(from)
	}
	last := saveBatch(total - batch + 1)

	// Generous bound: it only catches cost that grows with the saved amount.
	if limit := 4*first + time.Second; last > limit {
		t.Errorf("last %d saves took %v, first took %v (limit %v)", batch, last, first, limit)
	}
}
