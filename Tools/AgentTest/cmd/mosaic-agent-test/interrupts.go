package main

// The interrupt key and termination requests, carried to the CLI.

import (
	"os"
	"os/signal"
	"syscall"
)

// signalBuffer holds the signals that arrive before the CLI takes them.
const signalBuffer = 8

// listenForInterrupts registers for the interrupt key and termination
// requests, which from then on no longer end the process by themselves. Only
// commands that act on them may call it.
func listenForInterrupts() <-chan os.Signal {
	signals := make(chan os.Signal, signalBuffer)
	signal.Notify(signals, os.Interrupt, syscall.SIGTERM)
	return signals
}

// actsOnInterrupts reports whether the command line names a command that runs a
// suite. Every other command keeps being ended by the interrupt key.
func actsOnInterrupts(args []string) bool {
	return len(args) > 0 && (args[0] == "run" || args[0] == "continue")
}

// forwardInterrupts delivers one interrupt request per signal. A nil channel of
// signals yields a nil channel of requests.
func forwardInterrupts(signals <-chan os.Signal) <-chan struct{} {
	if signals == nil {
		return nil
	}
	interrupts := make(chan struct{})
	go func() {
		for range signals {
			interrupts <- struct{}{}
		}
	}()
	return interrupts
}
