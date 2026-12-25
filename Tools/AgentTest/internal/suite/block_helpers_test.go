package suite_test

// Virtual time and fixtures for the block handling tests. No test waits for
// real minutes: the clock moves only through these helpers.

import (
	"context"
	"errors"
	"runtime"
	"slices"
	"sync"
	"testing"
	"time"

	"mosaic-agent-test/internal/domain"
	"mosaic-agent-test/internal/suite"
)

// sleeper is one Wait call that has not returned yet.
type sleeper struct {
	due  time.Time
	wake chan struct{}
}

// virtualTime is a clock together with the Wait that goes with it. In auto mode
// Wait moves the clock and returns at once; otherwise it returns when the test
// has moved the clock to its due time.
type virtualTime struct {
	clock *fakeClock
	auto  bool
	quit  chan struct{}

	mu       sync.Mutex
	sleepers []*sleeper
}

// newInstantTime returns a time in which every wait is over at once.
func newInstantTime() *virtualTime {
	return &virtualTime{clock: newFakeClock(), auto: true, quit: make(chan struct{})}
}

// newManualTime returns a time that only the test moves.
func newManualTime(t *testing.T) *virtualTime {
	v := &virtualTime{clock: newFakeClock(), quit: make(chan struct{})}
	t.Cleanup(func() { close(v.quit) })
	return v
}

func (v *virtualTime) Wait(ctx context.Context, d time.Duration) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if d <= 0 {
		return nil
	}
	if v.auto {
		v.clock.Advance(d)
		runtime.Gosched()
		return nil
	}
	s := &sleeper{due: v.clock.Now().Add(d), wake: make(chan struct{})}
	v.mu.Lock()
	v.sleepers = append(v.sleepers, s)
	v.mu.Unlock()
	defer v.remove(s)
	select {
	case <-s.wake:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	case <-v.quit:
		return errors.New("the test is over")
	}
}

func (v *virtualTime) remove(s *sleeper) {
	v.mu.Lock()
	defer v.mu.Unlock()
	v.sleepers = slices.DeleteFunc(v.sleepers, func(o *sleeper) bool { return o == s })
}

// earliest returns the sleeper that is due first, or nil.
func (v *virtualTime) earliest() *sleeper {
	v.mu.Lock()
	defer v.mu.Unlock()
	var first *sleeper
	for _, s := range v.sleepers {
		if first == nil || s.due.Before(first.due) {
			first = s
		}
	}
	return first
}

// awaitSleeper waits until the suite is waiting.
func (v *virtualTime) awaitSleeper(t *testing.T) *sleeper {
	t.Helper()
	deadline := time.Now().Add(startTimeout)
	for {
		if s := v.earliest(); s != nil {
			return s
		}
		if time.Now().After(deadline) {
			t.Fatalf("the suite did not wait within %v", startTimeout)
		}
		time.Sleep(time.Millisecond)
	}
}

func (v *virtualTime) wake(s *sleeper) {
	v.remove(s)
	close(s.wake)
}

// advance moves the clock by d, ending on the way every wait that falls due.
func (v *virtualTime) advance(t *testing.T, d time.Duration) {
	t.Helper()
	target := v.clock.Now().Add(d)
	for v.clock.Now().Before(target) {
		s := v.awaitSleeper(t)
		if s.due.After(target) {
			break
		}
		v.clock.Advance(max(0, s.due.Sub(v.clock.Now())))
		v.wake(s)
	}
	v.clock.Advance(max(0, target.Sub(v.clock.Now())))
}

// jump moves the clock by d in one step, as after the computer slept, and ends
// the waits that are due by then.
func (v *virtualTime) jump(d time.Duration) {
	v.clock.Advance(d)
	for {
		s := v.earliest()
		if s == nil || s.due.After(v.clock.Now()) {
			return
		}
		v.wake(s)
	}
}

// blockFixture is a suite with gated runs and manual time.
type blockFixture struct {
	time     *virtualTime
	runner   *gateRunner
	sink     *recordingSink
	recorder *mockRecorder
	control  *suite.RunControl
	pause    *suite.PauseControl
	suite    *suite.Suite
}

func newBlockFixture(t *testing.T, bound int, configure ...func(*suite.Options)) *blockFixture {
	f := &blockFixture{
		time:     newManualTime(t),
		runner:   newGateRunner(t),
		sink:     &recordingSink{},
		recorder: &mockRecorder{},
		control:  suite.NewRunControl(),
		pause:    suite.NewPauseControl(),
	}
	options := suite.Options{
		Runner:            f.runner,
		Progress:          f.sink,
		Recorder:          f.recorder,
		Control:           f.control,
		Pause:             f.pause,
		Clock:             f.time.clock,
		Wait:              f.time.Wait,
		MaxConcurrentRuns: bound,
	}
	for _, c := range configure {
		c(&options)
	}
	f.suite = newScheduled(options)
	return f
}

func (f *blockFixture) start(t *testing.T, ctx context.Context, repetitions int) runningSuite {
	return startSuite(t, f.suite, ctx, buildPlan(resolvedTest("test-a", repetitions, 1.0)))
}

// enterBlock fails five single launches and waits until the suite is waiting
// for the first try.
func (f *blockFixture) enterBlock(t *testing.T) {
	t.Helper()
	for range launchLimit {
		f.runner.next(t).end(launchFails())
	}
	f.time.awaitSleeper(t)
}

// failTries lets one try fail after each of the given waits and returns when
// the suite is waiting for the next one.
func (f *blockFixture) failTries(t *testing.T, waits ...time.Duration) {
	t.Helper()
	for _, wait := range waits {
		f.time.advance(t, wait)
		f.runner.next(t).end(launchFails())
		f.time.awaitSleeper(t)
	}
}

// enterLongWait enters a block and fails two tries, so that the suite is in its
// first 15 minute wait.
func (f *blockFixture) enterLongWait(t *testing.T) {
	t.Helper()
	f.enterBlock(t)
	f.failTries(t, time.Minute, 5*time.Minute)
}

// drainNothing waits for the suite to return without another run starting.
func (f *blockFixture) drainNothing(t *testing.T, run runningSuite) suiteReturn {
	t.Helper()
	sr := run.wait(t)
	select {
	case h := <-f.runner.started:
		t.Errorf("run of %s repetition %d started, want none", h.key.TestName, h.key.RunNumber)
	default:
	}
	return sr
}

// drain lets every further run pass until the suite returns.
func (f *blockFixture) drain(t *testing.T, run runningSuite) suiteReturn {
	t.Helper()
	for {
		select {
		case h := <-f.runner.started:
			h.end(passes())
		case sr := <-run.done:
			return sr
		case <-time.After(endTimeout):
			t.Fatalf("Suite.Run did not return within %v", endTimeout)
		}
	}
}

// latestBlock is the block of the latest event that says something about it.
func latestBlock(sink *recordingSink) *domain.BlockStatus {
	events := sink.all()
	for i := len(events) - 1; i >= 0; i-- {
		if events[i].Kind != domain.ProgressInvocation {
			return events[i].Block
		}
	}
	return nil
}

// waitBlock waits until the latest block status satisfies ok.
func waitBlock(t *testing.T, sink *recordingSink, what string, ok func(domain.BlockStatus) bool) domain.BlockStatus {
	t.Helper()
	deadline := time.Now().Add(startTimeout)
	for {
		if b := latestBlock(sink); b != nil && ok(*b) {
			return *b
		}
		if time.Now().After(deadline) {
			t.Fatalf("no block status %s within %v, latest is %+v", what, startTimeout, latestBlock(sink))
		}
		time.Sleep(time.Millisecond)
	}
}

// launchFailsWith is a failed launch with the harness's own message.
func launchFailsWith(message string) scriptedOutcome {
	ev := spawnFailedEvidence()
	ev.SubjectResult.HarnessError = message
	return scriptedOutcome{evidence: ev}
}

// timedRun is a suite whose runs answer at once, with instant waits, recording
// the virtual time of every launch.
type timedRun struct {
	time   *virtualTime
	runner *ruleRunner

	mu     sync.Mutex
	starts []time.Time
}

// newTimedRun builds the run; fails decides whether the nth launch (from 1)
// at virtual time since the start fails.
func newTimedRun(fails func(nth int, since time.Duration) bool) *timedRun {
	r := &timedRun{time: newInstantTime()}
	begin := r.time.clock.Now()
	r.runner = newRuleRunner(func(domain.RunKey, int) scriptedOutcome {
		r.mu.Lock()
		defer r.mu.Unlock()
		now := r.time.clock.Now()
		r.starts = append(r.starts, now)
		if fails(len(r.starts), now.Sub(begin)) {
			return launchFails()
		}
		return passes()
	})
	return r
}

func (r *timedRun) suite(block domain.BlockSettings, recorder suite.Recorder) *suite.Suite {
	return newScheduled(suite.Options{
		Runner:            r.runner,
		Recorder:          recorder,
		Clock:             r.time.clock,
		Wait:              r.time.Wait,
		Block:             block,
		MaxConcurrentRuns: 1,
	})
}

// gaps are the virtual times between successive launches.
func (r *timedRun) gaps() []time.Duration {
	r.mu.Lock()
	defer r.mu.Unlock()
	var out []time.Duration
	for i := 1; i < len(r.starts); i++ {
		out = append(out, r.starts[i].Sub(r.starts[i-1]))
	}
	return out
}

func alwaysFails(int, time.Duration) bool { return true }

// minutes turns a list of minute counts into durations.
func minutes(values ...int) []time.Duration {
	out := make([]time.Duration, len(values))
	for i, v := range values {
		out[i] = time.Duration(v) * time.Minute
	}
	return out
}
