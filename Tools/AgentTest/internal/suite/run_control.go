package suite

import "sync"

// RunControl carries the user's requests to a running session. It may be used
// from several goroutines and stays in effect for all suites of a queue.
type RunControl struct {
	finish, stop         chan struct{} // closed once requested
	finishOnce, stopOnce sync.Once

	mu    sync.Mutex
	tries int           // try-at-once requests so far
	asked chan struct{} // closed and replaced by each request
}

// NewRunControl returns a RunControl with no request made.
func NewRunControl() *RunControl {
	return &RunControl{finish: make(chan struct{}), stop: make(chan struct{}), asked: make(chan struct{})}
}

// FinishRunning asks to start no further run and let running ones finish.
func (c *RunControl) FinishRunning() {
	c.finishOnce.Do(func() { close(c.finish) })
}

// StopNow asks to cancel running runs. It may follow FinishRunning.
func (c *RunControl) StopNow() {
	c.FinishRunning()
	c.stopOnce.Do(func() { close(c.stop) })
}

// TryNow starts the next single try of a block without waiting. Outside a
// block, while a try runs and while paused it has no effect.
func (c *RunControl) TryNow() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.tries++
	close(c.asked)
	c.asked = make(chan struct{})
}

// tryRequests returns the number of try-at-once requests so far and a channel
// that is closed by the next one.
func (c *RunControl) tryRequests() (int, <-chan struct{}) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.tries, c.asked
}

func isClosed(ch <-chan struct{}) bool {
	select {
	case <-ch:
		return true
	default:
		return false
	}
}
