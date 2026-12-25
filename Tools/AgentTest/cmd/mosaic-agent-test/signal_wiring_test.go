package main

// The interrupt key and a termination request reach the CLI.

import (
	"io"
	"os"
	"syscall"
	"testing"
	"time"
)

func TestCLIOptions_DeliversOneInterruptPerSignal(t *testing.T) {
	signals := make(chan os.Signal, 2)
	interrupts := cliOptions(Deps{Signals: signals}, io.Discard, io.Discard).Interrupts

	// Both arrive before the first is taken: a second request must not get lost.
	signals <- os.Interrupt
	signals <- syscall.SIGTERM

	for n := 1; n <= 2; n++ {
		select {
		case <-interrupts:
		case <-time.After(2 * time.Second):
			t.Fatalf("interrupt %d of 2 was not delivered to the CLI", n)
		}
	}
}
