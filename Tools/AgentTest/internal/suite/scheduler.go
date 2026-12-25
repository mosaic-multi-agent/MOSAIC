package suite

// What runs when: tests in plan order, one warm-up run before parallel runs,
// and the reasons to start no further run.

import (
	"context"
	"fmt"
	"slices"

	"mosaic-agent-test/internal/domain"
	"mosaic-agent-test/internal/preflight"
)

// repetition is one repetition that is not done yet.
type repetition struct {
	number   int
	attempts []domain.TestResult
	runs     int // runs started in this session
	// announced is set while a ProgressTestStarted covers this repetition.
	announced bool
	// repeatPending is set between a faulted run and the start of its repeat,
	// with faultKey naming the faulted run.
	repeatPending bool
	faultKey      domain.RunKey
}

// testRun is the state of one test of the plan.
type testRun struct {
	rt      preflight.ResolvedTest
	planned int
	pending []*repetition // not done and not running, by number
}

func (t *testRun) requeue(r *repetition) {
	at, _ := slices.BinarySearchFunc(t.pending, r.number, func(p *repetition, n int) int { return p.number - n })
	t.pending = slices.Insert(t.pending, at, r)
}

// scheduler holds the state of one Run. All of it is owned by the goroutine
// that called Run; the runs report back over results.
type scheduler struct {
	opts  Options
	ctx   context.Context // cancelled when the suite is stopped at once
	bound int

	tests    []*testRun
	earlier  []domain.RepetitionResult // done in earlier sessions
	finished []domain.RepetitionResult // done now

	results chan finishedRun
	running int

	warm      bool // a warm-up run has allowed parallel runs
	needCheck bool // the subject must be checked before the next run

	settings    domain.BlockSettings
	failStreak  int // failed launches in a row, in the order runs end
	lastFailure string
	block       *block // nil when there is none
	gaveUp      bool   // the last try of a block failed
	saveErr     error
	subjectErr  error
}

func newScheduler(o Options, ctx context.Context, p preflight.Plan) *scheduler {
	bound := o.MaxConcurrentRuns
	if bound <= 0 {
		bound = DefaultMaxConcurrentRuns
	}
	sch := &scheduler{
		opts:      o,
		ctx:       ctx,
		bound:     bound,
		results:   make(chan finishedRun),
		needCheck: true,
		settings:  blockSettings(o.Block),
	}
	for _, rt := range p.Tests {
		sch.tests = append(sch.tests, sch.newTestRun(rt))
	}
	return sch
}

// newTestRun lists the repetitions of rt that no earlier session finished.
func (sch *scheduler) newTestRun(rt preflight.ResolvedTest) *testRun {
	t := &testRun{rt: rt, planned: policyOf(rt).Repetitions}
	done := map[int]bool{}
	for _, r := range sch.opts.Done {
		if r.TestID == rt.Definition.Name && r.Number >= 1 && r.Number <= t.planned && !done[r.Number] {
			done[r.Number] = true
			sch.earlier = append(sch.earlier, r)
		}
	}
	for n := 1; n <= t.planned; n++ {
		if !done[n] {
			t.pending = append(t.pending, &repetition{number: n})
		}
	}
	return t
}

func (sch *scheduler) doneEarlier() int { return len(sch.earlier) }

func (sch *scheduler) repetitionsDone() []domain.RepetitionResult {
	return append(slices.Clone(sch.earlier), sch.finished...)
}

func (sch *scheduler) runAll() {
	for _, t := range sch.tests {
		sch.runTest(t)
	}
	// A repeat that never started leaves its repetition not done.
	for _, t := range sch.tests {
		for _, r := range t.pending {
			if r.repeatPending {
				sch.drop(t, r, r.faultKey, "")
			}
		}
	}
}

// runTest runs t until none of its repetitions is left to do, or until no
// further run may start and the running ones have finished.
func (sch *scheduler) runTest(t *testRun) {
	sch.warm = false
	for {
		for sch.startNext(t) {
		}
		if sch.running == 0 && (len(t.pending) == 0 || sch.halted()) {
			return
		}
		sch.wait(t)
	}
}

// startNext takes one step towards starting a run and reports whether another
// step may be possible right away.
func (sch *scheduler) startNext(t *testRun) bool {
	if len(t.pending) == 0 || sch.halted() {
		return false
	}
	if sch.block != nil {
		return sch.startTry(t)
	}
	limit := 1
	if sch.warm {
		limit = sch.bound
	}
	if sch.running >= limit {
		return false
	}
	if p := sch.opts.Pause; p != nil {
		if paused, _ := p.hold(); paused {
			// The pause held back a run: warm up again once it ends.
			sch.warm = false
			sch.needCheck = true
			return false
		}
	}
	if sch.needCheck && sch.opts.CheckSubject != nil {
		sch.checkSubject()
		// A stop or a pause may have arrived during the check.
		return true
	}

	r := t.pending[0]
	t.pending = t.pending[1:]
	sch.start(t, r, !sch.warm)
	return true
}

func (sch *scheduler) checkSubject() {
	sch.needCheck = false
	err := sch.opts.CheckSubject(sch.ctx)
	// An error caused by stopping says nothing about the subject.
	if err != nil && !sch.stopRequested() {
		sch.subjectErr = fmt.Errorf("checking the subject: %w", err)
	}
}

// wait blocks until a run ends, or until something changes what may start.
func (sch *scheduler) wait(t *testRun) {
	var resumed, finish, cancelled <-chan struct{}
	halted := sch.halted()
	if halted && sch.running == 0 {
		return // stopped since the caller looked
	}
	if !halted && len(t.pending) > 0 && sch.block != nil && !sch.block.trying {
		sch.waitForTry()
		return
	}
	if !halted && len(t.pending) > 0 {
		if p := sch.opts.Pause; p != nil {
			paused, ch := p.hold()
			if paused {
				resumed = ch
			}
		}
		if resumed == nil && sch.running == 0 {
			return // resumed since the last start attempt
		}
		if c := sch.opts.Control; c != nil {
			finish = c.finish
		}
		cancelled = sch.ctx.Done()
	}
	select {
	case run := <-sch.results:
		sch.handle(run)
	case <-resumed:
	case <-finish:
	case <-cancelled:
	}
}

// stopRequested reports whether the user asked to stop, in either way.
func (sch *scheduler) stopRequested() bool {
	if sch.ctx.Err() != nil {
		return true
	}
	c := sch.opts.Control
	return c != nil && (isClosed(c.finish) || isClosed(c.stop))
}

// halted reports whether no further run may start.
func (sch *scheduler) halted() bool {
	return sch.gaveUp || sch.saveErr != nil || sch.subjectErr != nil || sch.stopRequested()
}

func (sch *scheduler) ending() End {
	left := slices.ContainsFunc(sch.tests, func(t *testRun) bool { return len(t.pending) > 0 })
	switch {
	case sch.saveErr != nil:
		return End{Reason: EndSaveFailed, Err: sch.saveErr}
	case sch.subjectErr != nil:
		return End{Reason: EndSubjectChanged, Err: sch.subjectErr}
	case !left:
		return End{Reason: EndComplete}
	case sch.gaveUp && !sch.stopRequested():
		return End{Reason: EndBlocked, Message: sch.lastFailure}
	default:
		return End{Reason: EndStopped}
	}
}
