package cli

// What the user can ask of a running suite: trying at once during a block, and
// stopping, either letting runs in progress finish or at once. Requests come as
// typed lines and as interrupts.

import (
	"context"
	"fmt"
	"io"
	"strings"

	"mosaic-agent-test/internal/suite"
	"mosaic-agent-test/internal/suitesession"
)

const stopQuestion = "stop the suite? f = let running runs finish, n = stop at once, anything else = go on (then Enter)"

// runNext runs the queue's next suite while taking the user's requests.
func runNext(ctx context.Context, o Options, queue suitesession.Queue, progress io.Writer) (suitesession.Outcome, bool) {
	control, end := startRunActions(o)
	defer end()
	return queue.Next(ctx, suitesession.RunOptions{
		Progress: newRunSink(progress, userPresent(o)),
		Control:  control,
	})
}

// userPresent reports whether a user can type requests.
func userPresent(o Options) bool { return o.Interactive && o.Input != nil }

// runActions is the state of the dialogue with the user. It is owned by the
// goroutine that serves it.
type runActions struct {
	control *suite.RunControl
	out     io.Writer

	present   bool // false without a user and once the input has ended
	asking    bool // the stop question is open
	finishing bool // runs in progress are being left to finish
	stopped   bool // stopping at once was asked for
}

// startRunActions serves the user's requests until end is called.
func startRunActions(o Options) (control *suite.RunControl, end func()) {
	a := &runActions{control: suite.NewRunControl(), out: o.Stderr, present: userPresent(o)}

	done := make(chan struct{})
	var lines <-chan string
	if a.present {
		lines = readLines(o.Input, done)
	}

	served := make(chan struct{})
	go func() {
		defer close(served)
		a.serve(lines, o.Interrupts, done)
	}()
	return a.control, func() {
		close(done)
		<-served
	}
}

func (a *runActions) serve(lines <-chan string, interrupts <-chan struct{}, done <-chan struct{}) {
	for {
		select {
		case line, ok := <-lines:
			if !ok {
				// The end of the input is never a request to stop.
				lines, a.present, a.asking = nil, false, false
				continue
			}
			a.typed(strings.ToLower(strings.TrimSpace(line)))
		case _, ok := <-interrupts:
			if !ok {
				interrupts = nil
				continue
			}
			a.interrupted()
		case <-done:
			return
		}
	}
}

func (a *runActions) typed(line string) {
	switch {
	case a.stopped:
	case a.asking:
		a.answered(line)
	case line == "s":
		a.ask()
	case line == "t":
		a.control.TryNow()
	}
}

func (a *runActions) answered(answer string) {
	a.asking = false
	switch answer {
	case "f":
		a.finishing = true
		a.control.FinishRunning()
		fmt.Fprintln(a.out, "letting running runs finish; interrupt to stop at once")
	case "n":
		a.stopNow()
	default:
		if a.finishing {
			fmt.Fprintln(a.out, "still letting running runs finish")
			return
		}
		fmt.Fprintln(a.out, "going on with the suite")
	}
}

// interrupted asks a present user first; a further interrupt stops at once.
func (a *runActions) interrupted() {
	switch {
	case a.stopped:
	case !a.present || a.asking || a.finishing:
		a.stopNow()
	default:
		a.ask()
	}
}

func (a *runActions) ask() {
	a.asking = true
	fmt.Fprintln(a.out, stopQuestion)
}

func (a *runActions) stopNow() {
	a.asking, a.stopped = false, true
	fmt.Fprintln(a.out, "stopping at once")
	a.control.StopNow()
}
