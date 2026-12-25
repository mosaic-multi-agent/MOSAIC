package suite

// Riding out a period in which launches fail: when a block starts, the waits
// between single tries, the try itself, giving up, and what the frontends are
// told meanwhile.

import (
	"context"
	"time"

	"mosaic-agent-test/internal/domain"
)

// statusInterval is the longest time between two block status events while a
// try is being waited for, also when it is overdue but may not start yet, so that a lost event corrects itself.
const statusInterval = time.Minute

// waitSteps are the waits before the first tries of a block. Later tries wait
// the longest wait, which no step exceeds.
var waitSteps = []time.Duration{time.Minute, 5 * time.Minute, 15 * time.Minute}

// block is the state of one block, from the failed launch that starts it to
// the try that ends it.
type block struct {
	message   string // of the latest failed launch
	nextTry   time.Time
	triesUsed int // tries that have started
	trying    bool
	// seenRequests is the number of try-at-once requests that no longer count.
	seenRequests int
}

// blockSettings applies the defaults to the zero fields of s.
func blockSettings(s domain.BlockSettings) domain.BlockSettings {
	d := domain.DefaultBlockSettings()
	if s.FailedLaunches <= 0 {
		s.FailedLaunches = d.FailedLaunches
	}
	if s.LongestWait <= 0 {
		s.LongestWait = d.LongestWait
	}
	if s.Tries <= 0 {
		s.Tries = d.Tries
	}
	return s
}

// startBlock is called for the failed launch that reaches the limit.
func (sch *scheduler) startBlock(message string) {
	sch.warm = false
	sch.block = &block{message: message}
	sch.scheduleTry()
}

// scheduleTry starts the wait for the next try. Requests made before it have
// no effect.
func (sch *scheduler) scheduleTry() {
	b := sch.block
	wait := sch.settings.LongestWait
	if b.triesUsed < len(waitSteps) {
		wait = min(wait, waitSteps[b.triesUsed])
	}
	b.trying = false
	// Without the monotonic reading the due time is compared by wall clock,
	// which also counts the time the computer slept.
	b.nextTry = sch.opts.Clock.Now().Add(wait).Round(0)
	b.seenRequests, _ = sch.tryRequests()
}

// failedTry counts a single try that was a failed launch and gives up after
// the last one.
func (sch *scheduler) failedTry() {
	if sch.block.triesUsed >= sch.settings.Tries {
		sch.block.trying = false
		sch.gaveUp = true
		return
	}
	sch.scheduleTry()
}

func (sch *scheduler) tryRequests() (int, <-chan struct{}) {
	if sch.opts.Control == nil {
		return 0, nil
	}
	return sch.opts.Control.tryRequests()
}

// pauseState reports whether the suite is paused and, if so, returns a channel
// that is closed when it resumes.
func (sch *scheduler) pauseState() (bool, <-chan struct{}) {
	if sch.opts.Pause == nil {
		return false, nil
	}
	return sch.opts.Pause.hold()
}

// tryMayStart reports whether the next single try may start now: nothing else
// is running, the suite is not paused, and the try is due or asked for.
func (sch *scheduler) tryMayStart() bool {
	requests, _ := sch.tryRequests()
	if paused, _ := sch.pauseState(); paused {
		sch.block.seenRequests = requests
		return false
	}
	if sch.running > 0 {
		return false
	}
	return sch.tryDue() || requests != sch.block.seenRequests
}

func (sch *scheduler) tryDue() bool {
	return !sch.opts.Clock.Now().Before(sch.block.nextTry)
}

// startTry starts the next repetition of t as a single try, when one may start.
// It reports whether another step may be possible right away.
func (sch *scheduler) startTry(t *testRun) bool {
	if !sch.tryMayStart() {
		return false
	}
	if sch.opts.CheckSubject != nil {
		sch.checkSubject()
		// A stop or a pause may have arrived during the check.
		if paused, _ := sch.pauseState(); paused || sch.halted() {
			return true
		}
	}

	b := sch.block
	b.triesUsed++
	b.trying = true
	b.nextTry = sch.opts.Clock.Now()
	sch.emitBlockStatus()

	r := t.pending[0]
	t.pending = t.pending[1:]
	sch.start(t, r, true)
	return true
}

// waitForTry blocks until the next try is due or asked for, a run ends, or
// something else changes what may start.
func (sch *scheduler) waitForTry() {
	_, asked := sch.tryRequests()
	if sch.tryMayStart() {
		return
	}
	paused, resumed := sch.pauseState()
	if !paused {
		resumed = nil
		// The suite may have resumed since the check above.
		if sch.running == 0 && sch.tryDue() {
			return
		}
	}
	var finish <-chan struct{}
	if c := sch.opts.Control; c != nil {
		finish = c.finish
	}

	ctx, cancel := context.WithCancel(sch.ctx)
	defer cancel()
	elapsed := sch.startWaiting(ctx)

	var ended *finishedRun
	statusDue, waiting := false, true
	select {
	case run := <-sch.results:
		ended = &run
	case err := <-elapsed:
		statusDue, waiting = err == nil, false
	case <-resumed:
	case <-asked:
	case <-finish:
	case <-sch.ctx.Done():
	}

	// The wait is over before anything else happens.
	cancel()
	if waiting {
		<-elapsed
	}
	if ended != nil {
		sch.handle(*ended)
	}
	if statusDue {
		sch.emitBlockStatus()
	}
}

// startWaiting waits towards the next try, at most until the next status is to
// be sent. A try that is already due is held back by something else, so only
// the status is timed.
func (sch *scheduler) startWaiting(ctx context.Context) <-chan error {
	d := statusInterval
	if remaining := sch.block.nextTry.Sub(sch.opts.Clock.Now()); remaining > 0 {
		d = min(remaining, statusInterval)
	}
	wait := sch.opts.Wait
	if wait == nil {
		wait = waitRealTime
	}
	elapsed := make(chan error, 1)
	go func() { elapsed <- wait(ctx, d) }()
	return elapsed
}

// waitRealTime waits for d or until ctx ends.
func waitRealTime(ctx context.Context, d time.Duration) error {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-timer.C:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// blockStatus is a snapshot of the current block, nil when there is none.
func (sch *scheduler) blockStatus() *domain.BlockStatus {
	b := sch.block
	if b == nil {
		return nil
	}
	return &domain.BlockStatus{
		Message:   b.message,
		NextTry:   b.nextTry,
		TriesLeft: sch.settings.Tries - b.triesUsed,
		Trying:    b.trying,
	}
}

func (sch *scheduler) emitBlockStatus() {
	emitSafe(sch.opts.Progress, domain.ProgressEvent{
		Kind:  domain.ProgressBlockStatus,
		At:    sch.opts.Clock.Now(),
		Block: sch.blockStatus(),
	})
}
